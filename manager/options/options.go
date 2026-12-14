// Package options is the manager's settings, kept as JSON.
package options

import (
	"encoding/json"
	"os"
	"sync"

	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/gazeshm"
	"dfrmanager/pkg/proton"
	"dfrmanager/pkg/qvfrconfig"
)

const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// Appearance is how the window looks.
type Appearance struct {
	// DynamicColor grows the colors from the desktop's accent color.
	DynamicColor bool   `json:"dynamic_color"`
	Theme        string `json:"theme"`
}

// Overlay configures the panel in SteamVR's dashboard.
type Overlay struct {
	// Enabled connects to SteamVR and adds the panel to its dashboard.
	Enabled bool `json:"enabled"`
	// Width is how wide the panel is in the dashboard, in meters.
	Width float64 `json:"width"`
}

// The panel's width in the dashboard, in meters. Left alone, SteamVR makes
// an overlay one meter wide, which is small at the dashboard's distance.
const (
	OverlayWidthMin     = 1.0
	OverlayWidthMax     = 5.0
	OverlayWidthDefault = 2.5
)

func NewOverlay() Overlay {
	return Overlay{Enabled: true, Width: OverlayWidthDefault}
}

// Bridge is how openxr-gaze-bridge is run.
type Bridge struct {
	Path string `json:"path"`
	// AutoStart runs it as the manager starts.
	AutoStart bool `json:"auto_start"`
	// Verbose passes --verbose, so its output says why gaze is invalid.
	Verbose bool `json:"verbose"`
	// Distance is the fixation distance in meters passed as --distance,
	// 0 for infinity.
	Distance float64 `json:"distance"`
}

// Where gaze comes from.
const (
	// SourceBridge: openxr-gaze-bridge reads it from the OpenXR runtime.
	SourceBridge = "bridge"
	// SourceSteamVR: the manager reads it from SteamVR over OpenVR.
	SourceSteamVR = "steamvr"
)

type Config struct {
	Appearance Appearance `json:"appearance"`
	// Variant is the way the game is to draw, which is also the build of
	// the patched DXVK it needs and what the launch options are made for:
	// proton.VariantVRS or VariantQVFR.
	Variant string `json:"variant"`
	// DLLSource is the folder or .zip of patched DLLs last chosen by hand,
	// where choosing another starts.
	DLLSource string `json:"dll_source"`
	// ConfigPath is the live settings file and GazePath the shared gaze
	// file, as the host sees them.
	ConfigPath string `json:"config_path"`
	GazePath   string `json:"gaze_path"`
	// GazeSource is which program writes the gaze file.
	GazeSource string             `json:"gaze_source"`
	Bridge     Bridge             `json:"bridge"`
	DFR        dfrconfig.Settings `json:"dfr"`
	Overlay    Overlay            `json:"overlay"`
	// QVFR is what the quad-view build follows, and QVFRPath its control
	// file as the host sees it.
	QVFR     qvfrconfig.Settings `json:"qvfr"`
	QVFRPath string              `json:"qvfr_path"`
	// QVFRAutoSize takes the size of the game's image for the quad views
	// from SteamVR while it is up, in place of the one typed.
	QVFRAutoSize bool `json:"qvfr_auto_size"`
}

// TakeEyeSize makes the size SteamVR gave for one eye that of the quad
// views, where it is taken from SteamVR and is one they can have, and says
// whether that changed anything.
func (c *Config) TakeEyeSize(width, height int) bool {
	if !c.QVFRAutoSize || width < 1 || height < 1 ||
		width > qvfrconfig.EyeWidthMax || height > qvfrconfig.EyeHeightMax {
		return false
	}
	if c.QVFR.EyeWidth == width && c.QVFR.EyeHeight == height {
		return false
	}
	c.QVFR.EyeWidth, c.QVFR.EyeHeight = width, height
	return true
}

// QuadView says the game is to draw in quad views.
func (c *Config) QuadView() bool { return c.Variant == proton.VariantQVFR }

// SetQuadView chooses the way the game is to draw.
func (c *Config) SetQuadView(on bool) {
	c.Variant = proton.VariantVRS
	if on {
		c.Variant = proton.VariantQVFR
	}
}

// LiveDFR is what the VRS of the game is to follow now. A game started with
// both ways on follows the one chosen: with quad views chosen, the areas
// take in the whole image, which leaves every shading rate full, and nothing
// is drawn over it.
func (c *Config) LiveDFR() dfrconfig.Settings {
	s := c.DFR
	if c.QuadView() {
		s.FullArea, s.MidArea = 100, 100
		s.Frame, s.Dot, s.Idle = 0, false, false
	}
	return s
}

// LiveQVFR is what the quad views of the game are to follow now: off while
// VRS is the way chosen.
func (c *Config) LiveQVFR() qvfrconfig.Settings {
	s := c.QVFR
	if !c.QuadView() {
		s.Enabled = false
	}
	return s
}

type HookFunc func(o *Options) error

type Options struct {
	path  string
	lock  sync.Mutex
	hooks []HookFunc
	*Config
}

func NewOptions(path string) *Options {
	return &Options{
		path: path,
		Config: &Config{
			Appearance: Appearance{DynamicColor: true, Theme: ThemeDark},
			Variant:    proton.VariantVRS,
			QVFR:       qvfrconfig.New(),
			QVFRPath:   qvfrconfig.DefaultPath,
			// SteamVR knows the size better than a number typed once.
			QVFRAutoSize: true,
			ConfigPath:   dfrconfig.DefaultPath,
			GazePath:     gazeshm.DefaultPath,
			GazeSource:   SourceBridge,
			Bridge:       Bridge{Verbose: true},
			DFR:          dfrconfig.New(),
			Overlay:      NewOverlay(),
		},
	}
}

// Load reads the settings, writing the defaults where there are none yet.
func (o *Options) Load() error {
	data, err := os.ReadFile(o.path)
	if os.IsNotExist(err) {
		return o.Save()
	}
	if err != nil {
		return err
	}
	o.lock.Lock()
	defer o.lock.Unlock()
	if err := json.Unmarshal(data, o.Config); err != nil {
		return err
	}
	o.DFR.Normalize()
	if o.ConfigPath == "" {
		o.ConfigPath = dfrconfig.DefaultPath
	}
	if o.GazePath == "" {
		o.GazePath = gazeshm.DefaultPath
	}
	// Settings from before the width could be set have none.
	if o.Overlay.Width < OverlayWidthMin || o.Overlay.Width > OverlayWidthMax {
		o.Overlay.Width = OverlayWidthDefault
	}
	if o.GazeSource != SourceSteamVR {
		o.GazeSource = SourceBridge
	}
	if o.Variant != proton.VariantQVFR {
		o.Variant = proton.VariantVRS
	}
	o.QVFR.Normalize()
	if o.QVFRPath == "" {
		o.QVFRPath = qvfrconfig.DefaultPath
	}
	return nil
}

func (o *Options) Save() error {
	o.lock.Lock()
	defer o.lock.Unlock()
	data, err := json.MarshalIndent(o.Config, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(o.path, data, 0o644)
}

func (o *Options) AddHook(f HookFunc) {
	o.lock.Lock()
	defer o.lock.Unlock()
	o.hooks = append(o.hooks, f)
}

// Updated runs the hooks, so everything follows the settings as they are
// now. Every hook runs even if an earlier one failed; the first error is
// returned.
func (o *Options) Updated() error {
	o.lock.Lock()
	hooks := append([]HookFunc(nil), o.hooks...)
	o.lock.Unlock()
	var first error
	for _, hook := range hooks {
		if err := hook(o); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Apply saves the settings and has everything follow them.
func (o *Options) Apply() error {
	if err := o.Save(); err != nil {
		return err
	}
	return o.Updated()
}
