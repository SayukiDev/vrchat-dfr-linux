package overlay

import (
	"log/slog"
	"math"
	"time"

	"dfrmanager/internal/state"
	"dfrmanager/pkg/gazeshm"
	"dfrmanager/pkg/openvr"
)

const (
	// gazeInterval is how often gaze is asked of SteamVR and written, the
	// rate of the OpenXR bridge. DXVK takes the newest packet each frame.
	gazeInterval = 4 * time.Millisecond
	// gazeRetry is the wait before trying a file that could not be opened
	// again: the bridge may still hold it.
	gazeRetry = 2 * time.Second
	// eyePoll is how often the eyelids are asked of SteamVR: they tell
	// sleep from waking, which needs no more.
	eyePoll = 100 * time.Millisecond
	// eyeShut is how far open an eye is taken for shut, of 1 for wide open.
	eyeShut = 0.2
	// shutHold is how long the eyes are shut before gaze is withheld: a
	// blink is over by then, and is not to cost the game its areas.
	shutHold = 500 * time.Millisecond
)

// eyesShut reports whether a sample shows both eyes shut. It is false for
// a headset that does not tell how far its wearer's eyes are open.
func eyesShut(e openvr.EyeSample) bool {
	return e.Active && e.OpenValid && max(e.Open[0], e.Open[1]) < eyeShut
}

// shutWatch follows how long the eyes have been shut.
type shutWatch struct {
	shut  bool
	since time.Time
}

func (w *shutWatch) step(now time.Time, shut bool) {
	if shut != w.shut {
		w.shut, w.since = shut, now
	}
}

// asleep reports whether the eyes have been shut for longer than a blink.
func (w *shutWatch) asleep(now time.Time) bool {
	return w.shut && now.Sub(w.since) >= shutHold
}

// foveaUV turns a foveation center in normalized device coordinates (-1 to
// 1, x to the right and y up) into where it is in an eye's image (0 to 1
// from the top left), as the gaze file has it. A gaze past the edge of the
// image is held at the edge.
func foveaUV(ndc [2]float32) (u, v float32, ok bool) {
	x, y := float64(ndc[0]), float64(ndc[1])
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return 0.5, 0.5, false
	}
	clamp := func(f float64) float32 { return float32(math.Min(1, math.Max(0, f))) }
	return clamp((x + 1) / 2), clamp((1 - y) / 2), true
}

// gazeFeed writes the gaze SteamVR has to the shared gaze file, in place of
// the OpenXR bridge. It belongs to the session's goroutine.
type gazeFeed struct {
	st     *state.Store
	w      *gazeshm.Writer
	path   string
	retry  time.Time
	status state.DirectStatus
	err    string
	// eyes is what the eyelids last said, asked at eyeAt.
	eyes  shutWatch
	eyeAt time.Time
}

func (f *gazeFeed) set(status state.DirectStatus, err string) {
	if status == f.status && err == f.err {
		return
	}
	f.status, f.err = status, err
	f.st.Update(func(s *state.Snapshot) { s.Direct, s.DirectErr = status, err })
}

// turn writes one packet, if the feed is on. With idle, the game shades the
// whole image at its outer rate while there is no gaze, so shut eyes are
// written as no gaze: the tracker may go on giving one for them.
func (f *gazeFeed) turn(vr *openvr.Session, on bool, path string, idle bool, now time.Time) {
	if !on || path != f.path {
		f.close()
	}
	if !on {
		f.set(state.DirectOff, "")
		return
	}
	if f.w == nil {
		if now.Before(f.retry) {
			return
		}
		w, err := gazeshm.Create(path)
		if err != nil {
			if f.err != err.Error() {
				slog.Warn("視線ファイルを開けません", "path", path, "err", err)
			}
			f.retry = now.Add(gazeRetry)
			f.set(state.DirectError, err.Error())
			return
		}
		f.w, f.path = w, path
	}

	left, right, ok := vr.FoveationCenter()
	var u, v [2]float32
	for e, ndc := range [2][2]float32{left, right} {
		var fine bool
		u[e], v[e], fine = foveaUV(ndc)
		ok = ok && fine
	}
	if now.Sub(f.eyeAt) >= eyePoll {
		f.eyeAt = now
		vr.UpdateInput()
		f.eyes.step(now, eyesShut(vr.Eyes()))
	}
	// Only with idle: without it no gaze means full rate everywhere, more
	// work for eyes that see nothing.
	asleep := idle && f.eyes.asleep(now)
	// Without gaze the packet still goes out: DXVK sees a writer alive
	// with nothing to give, and draws everything at full rate.
	f.w.Publish(ok && !asleep, u, v)
	switch {
	case asleep:
		f.set(state.DirectShut, "")
	case ok:
		f.set(state.DirectTracking, "")
	default:
		f.set(state.DirectNoData, "")
	}
}

// close lets the file go, leaving its gaze invalid.
func (f *gazeFeed) close() {
	if f.w != nil {
		f.w.Close()
		f.w, f.path = nil, ""
	}
	f.retry = time.Time{}
	f.eyes, f.eyeAt = shutWatch{}, time.Time{}
}
