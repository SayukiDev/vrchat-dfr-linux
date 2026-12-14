// Package app puts the manager together: the settings, the services that
// watch gaze and run the bridge, the window, the panel in SteamVR's
// dashboard and the icon in the notification area.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"dfrmanager/internal/gui"
	"dfrmanager/internal/overlay"
	"dfrmanager/internal/state"
	"dfrmanager/options"
	"dfrmanager/pkg/bridge"
	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/gazeshm"
	"dfrmanager/pkg/qvfrconfig"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Name names the app's folder under the user's config folder. The single
// instance lock and the windows' places go by it too.
const Name = "DFR-Manager"

// Config is what the command line and the executable give the app.
type Config struct {
	// OverlayPreview shows the SteamVR panel in a desktop window too, to
	// try it without a headset. What it changes is applied like the real one.
	OverlayPreview bool
	// Quit ends the instance already running, as its window's close button
	// only hides it.
	Quit bool
	// Icon is the PNG in the notification area and SteamVR's dashboard.
	Icon []byte
}

// App is the running app.
type App struct {
	cfg Config
	opt *options.Options
	st  *state.Store
	ui  *gui.App
	// bridge runs openxr-gaze-bridge.
	bridge *bridge.Runner
	host   *overlay.Host

	ctx    context.Context
	cancel context.CancelFunc

	// These are the main thread's.
	win      *mygo.Window // nil while the window is closed
	quitting bool
	tray     bool
}

// dataDir is the app's folder under base, made if it is not there. Without
// one, it is the working folder.
func dataDir(base string, err error) string {
	if err != nil {
		return "."
	}
	dir := filepath.Join(base, Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "."
	}
	return dir
}

// Run runs the app until it quits. A second instance returns at once, after
// showing the first one's window, or ending it with cfg.Quit.
func Run(cfg Config) {
	// The name comes first: the lock and the windows' places go by it.
	mygo.App.SetName(Name)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	if cfg.Quit {
		return
	}

	a := &App{cfg: cfg, st: state.New(), bridge: &bridge.Runner{}}
	a.opt = options.NewOptions(filepath.Join(dataDir(os.UserConfigDir()), "settings.json"))
	if err := a.opt.Load(); err != nil {
		slog.Error("設定を読み込めません", "err", err)
		return
	}
	a.guessPaths()
	a.ctx, a.cancel = context.WithCancel(context.Background())

	a.ui = gui.New(a.opt, a.st)
	a.ui.Bridge = a.bridge
	a.ui.CacheDir = filepath.Join(dataDir(os.UserCacheDir()), "dxvk")
	a.ui.SystemDark = mygo.Theme.IsDark
	a.ui.ThemeChanged = a.themeChosen
	a.ui.WindowButtons = frameless
	a.ui.StartBridge = a.startBridge
	a.ui.StopBridge = a.bridge.Stop
	a.ui.Copy = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

	mygo.App.WhenReady(a.ready)
	mygo.App.OnQuit(a.shutdown)
	if err := mygo.App.Run(); err != nil {
		slog.Error("DFR Manager が異常終了しました", "err", err)
	}
}

// guessPaths fills the places not set yet with what a checkout of the
// project has: the manager is usually run from it.
func (a *App) guessPaths() {
	var roots []string
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, wd)
	}
	find := func(rel string) string {
		for _, root := range roots {
			for dir, i := root, 0; i < 4; dir, i = filepath.Dir(dir), i+1 {
				if _, err := os.Stat(filepath.Join(dir, rel)); err == nil {
					return filepath.Join(dir, rel)
				}
			}
		}
		return ""
	}
	changed := false
	if a.opt.DLLSource == "" {
		if p := find("dist/dxvk/d3d11.dll"); p != "" {
			a.opt.DLLSource, changed = filepath.Dir(p), true
		}
	}
	if a.opt.Bridge.Path == "" {
		if p := find("dist/gaze/openxr-gaze-bridge"); p != "" {
			a.opt.Bridge.Path, changed = p, true
		}
	}
	if changed {
		_ = a.opt.Save()
	}
}

// ready opens the window and starts what runs behind it, once the app can
// make windows. It runs on the main thread.
func (a *App) ready() {
	a.themeChosen(a.opt.Appearance.Theme)
	a.chooseSeed()
	// The accent color or the appearance of the desktop changed.
	mygo.Theme.OnUpdated(func() {
		overlay.SetDark(isDark(a.opt.Appearance.Theme))
		a.chooseSeed()
		a.ui.Invalidate()
	})
	a.opt.AddHook(func(*options.Options) error {
		// Hooks run where the settings were changed: the main thread.
		a.chooseSeed()
		return nil
	})

	a.followConfig()
	a.followQVFR()
	a.followEyeSize()
	a.bridge.Changed = a.bridgeChanged
	go a.watchGaze()

	a.host = overlay.NewHost(a.opt, a.st)
	a.host.Icon = a.cfg.Icon
	a.host.InputDir = filepath.Join(dataDir(os.UserCacheDir()), "input")
	a.host.Change = a.changedInVR
	a.host.ChangeQuad = a.changedQuadInVR
	a.host.ChangeMode = a.changedModeInVR
	go a.host.Run(a.ctx)

	a.openMain()
	a.keepInTray()
	if a.opt.Bridge.AutoStart && a.opt.GazeSource == options.SourceBridge {
		if err := a.startBridge(); err != nil {
			slog.Warn("ブリッジを起動できません", "err", err)
			a.st.Update(func(s *state.Snapshot) { s.BridgeErr = err.Error() })
		}
	}
	if a.cfg.OverlayPreview {
		a.openPreview()
	}
}

// shutdown stops what runs behind the window, as the app quits. The bridge
// goes with the manager that started it: it marks its gaze invalid, and the
// game draws everything at full rate.
func (a *App) shutdown() {
	a.cancel()
	a.bridge.Stop()
}

// chooseSeed sets the color the window and the panel grow their themes
// from: the desktop's accent with dynamic color on, the app's own blue
// otherwise. It is the main thread's.
func (a *App) chooseSeed() {
	seed := overlay.DefaultSeed
	if a.opt.Appearance.DynamicColor {
		if accent := mygo.Theme.Preferences().Accent; accent.A != 0 {
			seed = ui.RGB(accent.R, accent.G, accent.B)
		}
	}
	overlay.SetSeed(seed)
}

// themeChosen has the window's frame and the panel follow the theme chosen.
func (a *App) themeChosen(theme string) {
	switch theme {
	case options.ThemeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case options.ThemeSystem:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	default:
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
	overlay.SetDark(isDark(theme))
}

// isDark reports whether theme shows dark now.
func isDark(theme string) bool {
	switch theme {
	case options.ThemeLight:
		return false
	case options.ThemeSystem:
		return mygo.Theme.IsDark()
	}
	return true
}

// followConfig writes the live settings file as the manager starts and as
// the settings change, and tells DXVK to reload it. /dev/shm is emptied by a reboot, so the file is
// written anew each time: the manager's own settings are what lasts.
func (a *App) followConfig() {
	var (
		wrote dfrconfig.Settings
		path  string
		gaze  string
	)
	write := func(o *options.Options) error {
		// With quad views chosen, VRS is told to leave the image alone.
		live := o.LiveDFR()
		if o.ConfigPath == path && o.GazePath == gaze && live == wrote {
			return nil
		}
		err := dfrconfig.Write(o.ConfigPath, live)
		if err == nil {
			// DXVK does not watch the settings file: it reloads it when
			// the settings revision in the gaze file moves.
			if err = gazeshm.Touch(o.GazePath); err != nil {
				err = fmt.Errorf("設定の変更をゲームに通知できません: %w", err)
			}
		}
		msg := ""
		if err != nil {
			msg = err.Error()
		} else {
			wrote, path, gaze = live, o.ConfigPath, o.GazePath
		}
		a.st.Update(func(s *state.Snapshot) { s.ConfigErr = msg })
		return err
	}
	if err := write(a.opt); err != nil {
		slog.Warn("設定ファイルを書き込めません", "path", a.opt.ConfigPath, "err", err)
	}
	a.opt.AddHook(write)
}

// followEyeSize takes the size of the game's image for the quad views from
// SteamVR, as it connects and as the resolution is changed there, where the
// settings say to. The window may be shut, so this is not the window's to do.
func (a *App) followEyeSize() {
	var seen atomic.Int64
	a.st.Subscribe(func() {
		// Called for every change of the state, gaze included, from the
		// goroutine that made it: only a new size goes further.
		s := a.st.Get()
		size := int64(s.EyeWidth)<<32 | int64(s.EyeHeight)
		if seen.Swap(size) == size || size == 0 {
			return
		}
		mygo.RunOnMain(func() {
			if !a.opt.TakeEyeSize(s.EyeWidth, s.EyeHeight) {
				return
			}
			slog.Info("SteamVR から描画先の大きさを取り込みました", "width", s.EyeWidth, "height", s.EyeHeight)
			if err := a.opt.Apply(); err != nil {
				slog.Warn("設定を適用できません", "err", err)
			}
			a.ui.Invalidate()
		})
	})
}

// followQVFR writes the quad-view build's control file as the manager starts
// and as the settings change. With VRS chosen it says the quad views are
// off, so that a game started with both ways on follows the choice. DXVK
// reads the file again every quarter second, so nothing has to tell it.
func (a *App) followQVFR() {
	var (
		wrote qvfrconfig.Settings
		path  string
		gaze  string
	)
	write := func(o *options.Options) error {
		live := o.LiveQVFR()
		if o.QVFRPath == path && o.GazePath == gaze && live == wrote {
			return nil
		}
		err := qvfrconfig.Write(o.QVFRPath, live, o.GazePath)
		msg := ""
		if err != nil {
			msg = err.Error()
		} else {
			wrote, path, gaze = live, o.QVFRPath, o.GazePath
		}
		a.st.Update(func(s *state.Snapshot) { s.QVFRErr = msg })
		return err
	}
	if err := write(a.opt); err != nil {
		slog.Warn("Quad View の設定ファイルを書き込めません", "path", a.opt.QVFRPath, "err", err)
	}
	a.opt.AddHook(write)
}

// changedInVR applies the settings the panel in SteamVR changed. It is
// called off the main thread.
func (a *App) changedInVR(s dfrconfig.Settings) {
	mygo.RunOnMain(func() {
		a.opt.DFR = s
		if err := a.opt.Apply(); err != nil {
			slog.Warn("設定を適用できません", "err", err)
		}
		a.ui.Invalidate()
	})
}

// changedQuadInVR takes the quad views' settings as the panel changed them.
// What the panel does not show is the window's: the size of the game's image
// may have been taken from SteamVR since the panel last read the settings.
func (a *App) changedQuadInVR(s qvfrconfig.Settings) {
	mygo.RunOnMain(func() {
		q := &a.opt.QVFR
		q.Enabled, q.Scale, q.Focus, q.FocusScale = s.Enabled, s.Scale, s.Focus, s.FocusScale
		q.Fade, q.Outline, q.FixedGaze = s.Fade, s.Outline, s.FixedGaze
		if err := a.opt.Apply(); err != nil {
			slog.Warn("設定を適用できません", "err", err)
		}
		a.ui.Invalidate()
	})
}

// changedModeInVR takes the way of drawing as the panel chose it. The files
// the game reads follow, so a game started with both ways on changes over
// as it runs.
func (a *App) changedModeInVR(quad bool) {
	mygo.RunOnMain(func() {
		if a.opt.QuadView() == quad {
			return
		}
		a.opt.SetQuadView(quad)
		if err := a.opt.Apply(); err != nil {
			slog.Warn("設定を適用できません", "err", err)
		}
		a.ui.ModeChanged()
		a.ui.Invalidate()
	})
}

// startBridge runs the bridge as the settings say.
func (a *App) startBridge() error {
	if a.opt.GazeSource != options.SourceBridge {
		// The gaze file has one writer.
		return errors.New("視線の取得元が SteamVR になっています")
	}
	b := a.opt.Bridge
	var args []string
	if a.opt.GazePath != gazeshm.DefaultPath {
		args = append(args, "--file", a.opt.GazePath)
	}
	if b.Distance > 0 {
		args = append(args, "--distance", strconv.FormatFloat(b.Distance, 'f', 2, 64))
	}
	if b.Verbose {
		args = append(args, "--verbose")
	}
	a.st.Update(func(s *state.Snapshot) { s.BridgeErr = "" })
	return a.bridge.Start(b.Path, args)
}

// bridgeChanged follows the bridge as it starts, stops and writes. It is
// called from any goroutine.
func (a *App) bridgeChanged() {
	running, msg := a.bridge.Running(), a.bridge.Err()
	a.st.Update(func(s *state.Snapshot) { s.Bridge, s.BridgeErr = running, msg })
	// Its output shows on a page, and changes without the state changing.
	a.ui.Invalidate()
}

const (
	gazePoll = 200 * time.Millisecond
	// gazeStale is how long the file's sequence may rest before its writer
	// counts as gone. DXVK gives up after 100 ms; this only shows.
	gazeStale = time.Second
)

// watchGaze follows the shared gaze file, to show whether gaze arrives.
func (a *App) watchGaze() {
	var (
		seq     uint32
		changed time.Time
		seen    bool
	)
	round := func(v float32) float32 { return float32(int(v*100+0.5)) / 100 }
	for {
		// The path is read where it may be changing: a string of a struct
		// replaced whole is safe enough to look at, and a stale one only
		// shows the old file a moment longer.
		p := gazeshm.Read(a.opt.GazePath)
		now := time.Now()
		status := state.GazeMissing
		if p.Found {
			if !seen || p.Seq != seq {
				// A file left by a bridge long gone must not count as alive
				// the first time it is looked at.
				if seen {
					changed = now
				}
				seq, seen = p.Seq, true
			}
			switch {
			case now.Sub(changed) > gazeStale:
				status = state.GazeStale
			case p.Valid:
				status = state.GazeTracking
			default:
				status = state.GazeInvalid
			}
		} else {
			seen = false
		}
		a.st.Update(func(s *state.Snapshot) {
			s.Gaze = status
			s.GazeU, s.GazeV = [2]float32{}, [2]float32{}
			if status == state.GazeTracking {
				for e := 0; e < 2; e++ {
					s.GazeU[e], s.GazeV[e] = round(p.U[e]), round(p.V[e])
				}
			}
		})
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(gazePoll):
		}
	}
}

// openPreview shows the SteamVR panel in a desktop window.
func (a *App) openPreview() {
	panel := a.host.NewPanel()
	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{
		Title:  "DFR Manager Panel (preview)",
		Width:  overlay.Width,
		Height: overlay.Height,
		// The panel is drawn at this size: the title bar and the frame go
		// around it, not over it.
		UseContentSize: true,
		DisableResize:  true,
		Content:        ui.View(panel.View),
	})
	// What the window changes shows in it as the state does.
	a.st.Subscribe(func() {
		if !win.IsDestroyed() {
			win.Invalidate()
		}
	})
}
