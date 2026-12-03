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
)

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
}

func (f *gazeFeed) set(status state.DirectStatus, err string) {
	if status == f.status && err == f.err {
		return
	}
	f.status, f.err = status, err
	f.st.Update(func(s *state.Snapshot) { s.Direct, s.DirectErr = status, err })
}

// turn writes one packet, if the feed is on.
func (f *gazeFeed) turn(vr *openvr.Session, on bool, path string, now time.Time) {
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
	// Without gaze the packet still goes out: DXVK sees a writer alive
	// with nothing to give, and draws everything at full rate.
	f.w.Publish(ok, u, v)
	if ok {
		f.set(state.DirectTracking, "")
	} else {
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
}
