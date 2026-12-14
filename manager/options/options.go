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
	// PatchSource is where the patched DLLs come from: PatchEmbedded for
	// those built into the manager, PatchManual for DLLSource.
	PatchSource string `json:"patch_source"`
	// Patch is the id of the built-in patch chosen (see pkg/dxvkembed).
	// Empty, or one this manager does not hold, means its first.
	Patch string `json:"patch"`
	// DLLSource is the folder or .zip holding the patched d3d11.dll and
	// dxgi.dll, chosen by hand.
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
}

// Where the patched DLLs come from.
const (
	PatchEmbedded = "embedded"
	PatchManual   = "manual"
)

// QuadView says the game is to draw in quad views.
func (c *Config) QuadView() bool { return c.Variant == proton.VariantQVFR }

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
			Appearance:  Appearance{DynamicColor: true, Theme: ThemeDark},
			Variant:     proton.VariantVRS,
			PatchSource: PatchEmbedded,
			QVFR:        qvfrconfig.New(),
			QVFRPath:    qvfrconfig.DefaultPath,
			ConfigPath:  dfrconfig.DefaultPath,
			GazePath:    gazeshm.DefaultPath,
			GazeSource:  SourceBridge,
			Bridge:      Bridge{Verbose: true},
			DFR:         dfrconfig.New(),
			Overlay:     NewOverlay(),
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
	// Settings from before the DLLs were built in name no source: a folder
	// chosen then is still the one used.
	o.PatchSource = ""
	if err := json.Unmarshal(data, o.Config); err != nil {
		return err
	}
	if o.PatchSource == "" && o.DLLSource != "" {
		o.PatchSource = PatchManual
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
	if o.PatchSource != PatchEmbedded && o.PatchSource != PatchManual {
		o.PatchSource = PatchEmbedded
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
