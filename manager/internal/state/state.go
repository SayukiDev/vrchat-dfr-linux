// Package state holds what is going on right now, as opposed to how the app
// is configured: the window and the SteamVR overlay read it, and the
// services write it.
package state

import "sync"

// VRStatus is where the SteamVR connection is.
type VRStatus int

const (
	VRDisabled VRStatus = iota
	VRSearching
	VRConnected
	VRError
)

// GazeStatus is what the shared gaze file says.
type GazeStatus int

const (
	// GazeMissing: no bridge has written the file.
	GazeMissing GazeStatus = iota
	// GazeStale: the file is there but nothing writes it any more.
	GazeStale
	// GazeInvalid: a bridge is alive and has no gaze to give (no headset,
	// tracking lost, session not focused).
	GazeInvalid
	// GazeTracking: gaze is arriving.
	GazeTracking
)

// DirectStatus is how reading gaze from SteamVR itself goes.
type DirectStatus int

const (
	// DirectOff: not asked for, or no session with SteamVR.
	DirectOff DirectStatus = iota
	// DirectNoData: SteamVR has no gaze to give (no eye tracking, or its
	// sharing is off).
	DirectNoData
	// DirectTracking: gaze is read and written.
	DirectTracking
	// DirectError: the gaze file cannot be written.
	DirectError
	// DirectShut: the eyes are shut, so no gaze is written and the game
	// goes to its idle rate.
	DirectShut
)

// Snapshot is the whole runtime state at one moment.
type Snapshot struct {
	VR    VRStatus
	VRErr string
	Gaze  GazeStatus
	// GazeU and GazeV are the gaze of each eye while tracking, rounded so
	// that a still eye does not redraw the window.
	GazeU, GazeV [2]float32

	// Bridge is whether the bridge started here runs, and BridgeErr why it
	// last ended.
	Bridge    bool
	BridgeErr string

	// Direct is how reading gaze from SteamVR goes, and DirectErr why the
	// gaze file could not be written.
	Direct    DirectStatus
	DirectErr string

	// EyeWidth and EyeHeight are the size SteamVR recommends for the image
	// of one eye, zero while there is no session with it.
	EyeWidth, EyeHeight int

	// ConfigErr is why the live settings file could not be written, and
	// QVFRErr the same for the quad-view build's control file.
	ConfigErr string
	QVFRErr   string
}

// Store is the shared runtime state. It is safe for concurrent use.
type Store struct {
	mu   sync.Mutex
	s    Snapshot
	subs []func()
}

func New() *Store {
	return &Store{}
}

// Get returns the state as it is now.
func (st *Store) Get() Snapshot {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

// Update changes the state and tells the subscribers when it did change.
func (st *Store) Update(fn func(s *Snapshot)) {
	st.mu.Lock()
	before := st.s
	fn(&st.s)
	changed := before != st.s
	subs := st.subs
	st.mu.Unlock()
	if !changed {
		return
	}
	for _, f := range subs {
		f()
	}
}

// Subscribe has fn called after every change, from the goroutine that made
// it. fn must not block.
func (st *Store) Subscribe(fn func()) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.subs = append(st.subs[:len(st.subs):len(st.subs)], fn)
}
