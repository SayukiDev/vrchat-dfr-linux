package overlay

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"dfrmanager/internal/state"
	"dfrmanager/options"
	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/openvr"
	"dfrmanager/pkg/qvfrconfig"

	"github.com/egoist/mygo/ui"
)

const (
	overlayKey  = "sayukidev.dfrmanager.panel"
	overlayName = "DFR Manager"

	frameInterval  = 11 * time.Millisecond
	hiddenInterval = 100 * time.Millisecond
	// sizeInterval is how often the size of an eye's image is asked of
	// SteamVR.
	sizeInterval  = time.Second
	retryInterval = 3 * time.Second
	// A session that lasted this long was a working one: a failure after
	// it starts the waits between tries over.
	settledAfter = time.Minute
	// keyBuzz is how long the controller buzzes as its laser presses a key.
	keyBuzz = 35 * time.Millisecond
)

// Host is the manager's session with SteamVR: it shows the panel in the
// dashboard and, when gaze is to come from SteamVR, writes the gaze file.
// It connects when SteamVR is up, keeps trying while it is not, and follows
// the settings as they change.
type Host struct {
	st *state.Store

	// Change, if set, is called with the DFR settings as the panel changed
	// them, from the overlay's goroutine, and ChangeQuad likewise with
	// those of the quad views, and ChangeMode with whether the quad views
	// are the way to draw, as the panel chose.
	Change     func(dfrconfig.Settings)
	ChangeQuad func(qvfrconfig.Settings)
	ChangeMode func(quad bool)
	// Icon, if set before Run, is the PNG shown for the panel in the
	// dashboard's bar.
	Icon []byte
	// InputDir, if set before Run, is where the action manifest SteamVR
	// reads the eyelids by is kept. Without it they are not read.
	InputDir string

	mu      sync.Mutex
	enabled bool
	// gaze is whether to write the gaze SteamVR has to gazePath.
	gaze     bool
	gazePath string
	// size is whether the size of an eye's image is wanted of SteamVR,
	// for the quad views.
	size bool
	// quad is the settings of the quad views, and quadOn whether those are
	// the way the game draws: the panel then shows them.
	quad   qvfrconfig.Settings
	quadOn bool
	// width is the panel's width in the dashboard, in meters.
	width float32
	dfr   dfrconfig.Settings
	// dirty says something the panel shows changed.
	dirty atomic.Bool
}

func NewHost(opt *options.Options, st *state.Store) *Host {
	h := &Host{st: st, enabled: opt.Overlay.Enabled, dfr: opt.DFR,
		gaze: opt.GazeSource == options.SourceSteamVR, gazePath: opt.GazePath,
		size: opt.QuadView() && opt.QVFRAutoSize,
		quad: opt.QVFR, quadOn: opt.QuadView(),
		width: float32(opt.Overlay.Width)}
	opt.AddHook(func(o *options.Options) error {
		h.mu.Lock()
		redraw := h.dfr != o.DFR || h.quad != o.QVFR || h.quadOn != o.QuadView()
		h.quad, h.quadOn = o.QVFR, o.QuadView()
		h.enabled, h.dfr = o.Overlay.Enabled, o.DFR
		h.gaze, h.gazePath = o.GazeSource == options.SourceSteamVR, o.GazePath
		h.size = o.QuadView() && o.QVFRAutoSize
		h.width = float32(o.Overlay.Width)
		h.mu.Unlock()
		if redraw {
			h.dirty.Store(true)
		}
		return nil
	})
	st.Subscribe(func() { h.dirty.Store(true) })
	return h
}

// want is what the session is for: the panel, the gaze, and where the
// gaze goes.
// idle reports whether the game goes to its idle rate without gaze.
func (h *Host) idle() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.dfr.Idle
}

func (h *Host) want() (panel, gaze bool, gazePath string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.enabled, h.gaze, h.gazePath
}

func (h *Host) panelWidth() float32 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.width
}

// wantSize reports whether the size of an eye's image is wanted.
func (h *Host) wantSize() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.size
}

func (h *Host) on() bool {
	panel, gaze, _ := h.want()
	return panel || gaze || h.wantSize()
}

// NewPanel makes the panel on the host's settings: the one shown in VR, or
// another to preview on the desktop.
func (h *Host) NewPanel() *Panel {
	return &Panel{
		St: h.st,
		Get: func() dfrconfig.Settings {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.dfr
		},
		Set: func(s dfrconfig.Settings) {
			// The panel shows the new values at once; the app saves them and
			// writes the file DXVK reads.
			h.mu.Lock()
			h.dfr = s
			h.mu.Unlock()
			h.dirty.Store(true)
			if h.Change != nil {
				h.Change(s)
			}
		},
		GetQuad: func() (qvfrconfig.Settings, bool) {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.quad, h.quadOn
		},
		SetQuad: func(s qvfrconfig.Settings) {
			h.mu.Lock()
			h.quad = s
			h.mu.Unlock()
			h.dirty.Store(true)
			if h.ChangeQuad != nil {
				h.ChangeQuad(s)
			}
		},
		SetMode: func(quad bool) {
			h.mu.Lock()
			h.quadOn = quad
			h.mu.Unlock()
			h.dirty.Store(true)
			if h.ChangeMode != nil {
				h.ChangeMode(quad)
			}
		},
	}
}

func (h *Host) setVR(status state.VRStatus, err error) {
	h.st.Update(func(s *state.Snapshot) {
		s.VR = status
		s.VRErr = ""
		if err != nil {
			s.VRErr = err.Error()
		}
	})
}

func sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// Run shows the panel until ctx is done. It needs a goroutine of its own.
func (h *Host) Run(ctx context.Context) {
	// fails counts the sessions that failed in a row.
	fails := 0
	for ctx.Err() == nil {
		if !h.on() {
			h.setVR(state.VRDisabled, nil)
			if !sleep(ctx, 500*time.Millisecond) {
				return
			}
			continue
		}

		began := time.Now()
		// A session lives on a goroutine locked to its thread, which ends
		// with it: openvr.Init locks, and the thread is not reused.
		done := make(chan error, 1)
		go func() { done <- h.session(ctx) }()
		err := <-done
		switch {
		case err == nil:
			// Left on purpose: disabled, the panel turned on or off, SteamVR
			// quit, or ctx done.
			fails = 0
		case errors.Is(err, openvr.ErrNotRunning):
			h.setVR(state.VRSearching, nil)
			fails = 0
		default:
			slog.Warn("SteamVR のセッションが失敗しました", "err", err)
			h.setVR(state.VRError, err)
			if time.Since(began) >= settledAfter {
				fails = 0
			}
			fails++
		}
		if !sleep(ctx, retryDelay(fails)) {
			return
		}
	}
}

// retryDelay is the wait before the next try after fails failures in a row.
// Waiting for SteamVR to start asks only whether it is up, which is safe to
// do often. A session that failed has just disconnected, and connecting as
// an overlay application starts a compositor that died over again, which
// SteamVR may not survive while it is still coming up or going down. So
// each failure waits longer than the last.
func retryDelay(fails int) time.Duration {
	switch {
	case fails <= 0:
		return retryInterval
	case fails == 1:
		return 10 * time.Second
	default:
		return 30 * time.Second
	}
}

// iconPixels decodes the PNG of the dashboard icon to RGBA.
func iconPixels(data []byte) (pix []byte, w, h int, ok bool) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, false
	}
	b := img.Bounds()
	rgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return rgba.Pix, b.Dx(), b.Dy(), true
}

func (h *Host) session(ctx context.Context) error {
	vr, err := openvr.Init()
	if err != nil {
		return err
	}
	defer vr.Close()

	// The panel is there for the whole session or not at all: turned on
	// or off, the session starts over.
	withPanel, _, _ := h.want()
	var ov *openvr.Overlay
	if withPanel {
		// A tab of the dashboard: SteamVR places it, shows it with the
		// dashboard and points its own laser at it, so the game keeps the
		// controllers whenever the dashboard is closed.
		var icon *openvr.Overlay
		ov, icon, err = vr.CreateDashboard(overlayKey, overlayName)
		if err != nil {
			return err
		}
		defer ov.Destroy()

		// Neither is worth the session: leaving right after connecting is
		// what SteamVR takes badly, and an overlay that is really gone
		// fails at its image, which ends the session anyway.
		if err := ov.SetMouseInput(Width, Height); err != nil {
			slog.Warn("オーバーレイの入力方法を設定できません", "err", err)
		}
		if pix, w, hh, ok := iconPixels(h.Icon); ok {
			if err := icon.SetRaw(pix, w, hh); err != nil {
				slog.Warn("ダッシュボードのアイコンを設定できません", "err", err)
			}
		}
	}

	// Without the action the eyelids are not read: gaze goes on as it is.
	if h.InputDir != "" {
		if err := vr.InitInput(h.InputDir); err != nil {
			slog.Warn("まぶたの開きを読む設定ができません", "err", err)
		}
	}

	feed := &gazeFeed{st: h.st}
	defer func() {
		feed.close()
		feed.set(state.DirectOff, "")
	}()

	panel := h.NewPanel()
	tt := ui.NewTesterWith(panel.View, Width, Height, ui.TesterOptions{Dark: Dark()})
	tt.SetScale(Scale)

	h.setVR(state.VRConnected, nil)
	defer h.setVR(state.VRSearching, nil)
	// Without a session nothing is known of the size.
	defer h.st.Update(func(s *state.Snapshot) { s.EyeWidth, s.EyeHeight = 0, 0 })
	slog.Info("SteamVR に接続しました", "panel", withPanel)

	var (
		redraw    = true
		seedColor = Seed()
		dark      = Dark()
		pressed   bool
		last      []byte
		frame     []byte
		lastFrame = time.Now()
		// The texture the panel shows, or rawOnly when it cannot have one.
		tex     *openvr.Texture
		rawOnly bool
		// nextPanel is when the panel is next looked at: gaze is written
		// more often than the panel is drawn.
		nextPanel = time.Now()
		// width is the panel's width as SteamVR was last told.
		width float32
		// nextSize is when the size of an eye's image is next asked for:
		// it changes with the resolution set in SteamVR, and seldom.
		nextSize = time.Now()
	)
	defer func() {
		if tex != nil {
			tex.Release()
		}
	}()

	for {
		turn := time.Now()
		panel, gaze, gazePath := h.want()
		if !panel && !gaze && !h.wantSize() {
			h.setVR(state.VRDisabled, nil)
			return nil
		}
		if panel != withPanel {
			return nil
		}

		for {
			ev, ok := vr.PollEvent()
			if !ok {
				break
			}
			if ev.Type == openvr.EventQuit {
				return nil
			}
		}

		feed.turn(vr, gaze, gazePath, h.idle(), turn)

		if !turn.Before(nextSize) {
			nextSize = turn.Add(sizeInterval)
			w, hh := vr.RenderSize()
			h.st.Update(func(s *state.Snapshot) { s.EyeWidth, s.EyeHeight = w, hh })
		}

		next := turn.Add(hiddenInterval)
		if gaze {
			next = turn.Add(gazeInterval)
		}
		if ov == nil || turn.Before(nextPanel) {
			if ov != nil && nextPanel.Before(next) {
				next = nextPanel
			}
			if !sleep(ctx, time.Until(next)) {
				return nil
			}
			continue
		}

		if w := h.panelWidth(); w != width {
			width = w
			if err := ov.SetWidthInMeters(w); err != nil {
				slog.Warn("オーバーレイの大きさを設定できません", "err", err)
			}
		}
		if h.dirty.Swap(false) {
			redraw = true
		}
		// The theme follows the window's, whose color can change as it runs.
		if s := Seed(); s != seedColor {
			seedColor = s
			redraw = true
		}
		if d := Dark(); d != dark {
			dark = d
			tt.SetDark(d)
			redraw = true
		}

		// SteamVR's laser, as the mouse of the view. Its positions are in
		// GL space, from the bottom: the view's are from the top.
		for {
			ev, ok := ov.PollEvent()
			if !ok {
				break
			}
			x, y := ev.X, Height-ev.Y
			switch ev.Type {
			case openvr.EventMouseMove:
				tt.Move(x, y)
				redraw = true
			case openvr.EventMouseButtonDown:
				tt.Move(x, y)
				tt.Press(x, y)
				pressed, redraw = true, true
				ov.Buzz(keyBuzz)
			case openvr.EventMouseButtonUp:
				if pressed {
					tt.Release(x, y)
					pressed, redraw = false, true
				}
			case openvr.EventFocusLeave:
				if pressed {
					tt.CancelPress()
					pressed = false
				}
				tt.Move(-1, -1)
				redraw = true
			}
		}

		at := time.Now()
		visible := ov.Visible()
		if visible {
			// The view's clock follows the wall clock, so its transitions
			// run at their speed.
			tt.Advance(at.Sub(lastFrame))
			if redraw || tt.FramePending() {
				tt.Frame()
				redraw = false
			}
			img := tt.Image()
			b := img.Bounds()
			frame = append(frame[:0], img.Pix...)
			roundCorners(frame, img.Stride, b.Dx(), b.Dy(), cardRadius*Scale)
			if !bytes.Equal(frame, last) {
				if err := upload(ov, &tex, &rawOnly, frame, img.Stride, b.Dx(), b.Dy()); err != nil {
					return err
				}
				last = append(last[:0], frame...)
			}
		}
		lastFrame = at

		wait := frameInterval
		if !visible {
			wait = hiddenInterval
		}
		// A turn is that long from its start, whatever its drawing took.
		nextPanel = turn.Add(wait)
		if nextPanel.Before(next) {
			next = nextPanel
		}
		if !sleep(ctx, time.Until(next)) {
			return nil
		}
	}
}

// upload gives the overlay its image: through a texture, which SteamVR
// shows without a blink as it changes, or as raw pixels where a texture
// cannot be had.
func upload(ov *openvr.Overlay, tex **openvr.Texture, rawOnly *bool, pix []byte, stride, width, height int) error {
	if !*rawOnly {
		if t := *tex; t != nil {
			if w, h := t.Size(); w != width || h != height {
				t.Release()
				*tex = nil
			}
		}
		if *tex == nil {
			t, err := openvr.NewTexture(width, height)
			if err != nil {
				// Where there is no texture to share, raw pixels are the way.
				if !errors.Is(err, openvr.ErrNoTexture) {
					slog.Warn("オーバーレイのテクスチャを作成できません。画像を直接送信します", "err", err)
				}
				*rawOnly = true
			} else {
				*tex = t
			}
		}
	}
	if t := *tex; t != nil && !*rawOnly {
		err := t.Update(pix, stride)
		if err == nil {
			err = ov.SetTexture(t)
		}
		if err == nil {
			return nil
		}
		slog.Warn("オーバーレイのテクスチャを使用できません。画像を直接送信します", "err", err)
		t.Release()
		*tex, *rawOnly = nil, true
	}
	return ov.SetRaw(pix, width, height)
}
