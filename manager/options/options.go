// Package options is the manager's settings, kept as JSON.
package options

import (
	"encoding/json"
	"os"
	"sync"

	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/gazeshm"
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
}

func NewOverlay() Overlay {
	return Overlay{Enabled: true}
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

type Config struct {
	Appearance Appearance `json:"appearance"`
	// DLLSource is the folder or .zip holding the patched d3d11.dll and
	// dxgi.dll.
	DLLSource string `json:"dll_source"`
	// ConfigPath is the live settings file and GazePath the shared gaze
	// file, as the host sees them.
	ConfigPath string             `json:"config_path"`
	GazePath   string             `json:"gaze_path"`
	Bridge     Bridge             `json:"bridge"`
	DFR        dfrconfig.Settings `json:"dfr"`
	Overlay    Overlay            `json:"overlay"`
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
			ConfigPath: dfrconfig.DefaultPath,
			GazePath:   gazeshm.DefaultPath,
			Bridge:     Bridge{Verbose: true},
			DFR:        dfrconfig.New(),
			Overlay:    NewOverlay(),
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
