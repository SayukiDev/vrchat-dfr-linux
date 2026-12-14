// Package qvfrconfig is the control file the experimental quad-view build of
// DXVK re-reads while a game runs: key=value lines.
//
// DXVK reads the file every quarter second on its own, and takes it whole or
// not at all: a key it does not know, or a value out of range, has it keep
// what it had. A key the file does not name goes back to DXVK's own default,
// so every key the manager owns is written every time.
package qvfrconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultPath is where DXVK looks unless DXVK_QVFR_CONTROL_FILE says
// otherwise (as the Wine path Z:\dev\shm\vrchat_qvfr_control).
const DefaultPath = "/dev/shm/vrchat_qvfr_control"

// Format is the VkFormat of the image VRChat draws the eyes to,
// R16G16B16A16_SFLOAT: the only one the quad views were made for.
const Format = 97

// Settings are the values DXVK follows while it runs.
type Settings struct {
	// Enabled draws in quad views. Off, the game draws as it would alone,
	// without a restart.
	Enabled bool `json:"enabled"`
	// Scale is the resolution of the whole eye image, per side, as a
	// fraction of what the game asked for.
	Scale float64 `json:"scale"`
	// Focus is how much of the eye image, per side, the sharp view around
	// the gaze covers, and FocusScale the resolution it is drawn at.
	Focus      float64 `json:"focus"`
	FocusScale float64 `json:"focus_scale"`
	// Fade is the width in pixels the two views are blended over at the
	// edge of the sharp one, 0 for a hard edge.
	Fade int `json:"fade"`
	// Outline draws the edge of the sharp view.
	Outline bool `json:"outline"`
	// EyeWidth and EyeHeight are the size of one eye's image and Samples
	// its multisampling, as the game draws it. Quad views are only used
	// for draws to an image of exactly this shape.
	EyeWidth  int `json:"eye_width"`
	EyeHeight int `json:"eye_height"`
	Samples   int `json:"samples"`
	// FixedGaze keeps the sharp view in the middle instead of following
	// the gaze file.
	FixedGaze bool `json:"fixed_gaze"`
}

// The least the views may be scaled to: below, nothing can be made out.
const (
	ScaleMin = 0.1
	FocusMin = 0.05
	FadeMax  = 256
	// DXVK takes sizes up to 16384 a side, and the two eyes side by side.
	EyeWidthMax  = 8192
	EyeHeightMax = 16384
)

// New returns the settings the build was tried with in VRChat.
func New() Settings {
	return Settings{Enabled: true, Scale: 0.5, Focus: 0.25, FocusScale: 1,
		EyeWidth: 2592, EyeHeight: 2592, Samples: 2}
}

// Normalize brings the settings into what DXVK takes. One value out of range
// would have it refuse the whole file.
func (s *Settings) Normalize() {
	d := New()
	fraction := func(v *float64, lo, def float64) {
		if !(*v > 0) {
			*v = def
		}
		*v = min(max(*v, lo), 1)
	}
	fraction(&s.Scale, ScaleMin, d.Scale)
	fraction(&s.Focus, FocusMin, d.Focus)
	fraction(&s.FocusScale, ScaleMin, d.FocusScale)
	s.Fade = min(max(s.Fade, 0), FadeMax)
	if s.EyeWidth < 1 || s.EyeWidth > EyeWidthMax {
		s.EyeWidth = d.EyeWidth
	}
	if s.EyeHeight < 1 || s.EyeHeight > EyeHeightMax {
		s.EyeHeight = d.EyeHeight
	}
	switch s.Samples {
	case 1, 2, 4, 8, 16:
	default:
		s.Samples = d.Samples
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Lines are the settings as DXVK reads them, one key each, with the gaze
// file at gazeFile as the game sees it.
func (s Settings) Lines(gazeFile string) []string {
	gaze := "shared"
	if s.FixedGaze {
		gaze = "fixed"
	}
	return []string{
		"enabled=" + onOff(s.Enabled),
		"scale=" + num(s.Scale),
		"focus=" + num(s.Focus),
		"focus_scale=" + num(s.FocusScale),
		"color_fade_pixels=" + strconv.Itoa(s.Fade),
		"outline=" + onOff(s.Outline),
		// The image holds the two eyes side by side.
		fmt.Sprintf("size=%dx%d", 2*s.EyeWidth, s.EyeHeight),
		"samples=" + strconv.Itoa(s.Samples),
		"format=" + strconv.Itoa(Format),
		"gaze=" + gaze,
		"gaze_file=" + gazeFile,
	}
}

// Text is the whole file.
func (s Settings) Text(gazeFile string) string {
	return "# Written by DFR Manager. DXVK re-reads this file while the game runs.\n" +
		strings.Join(s.Lines(gazeFile), "\n") + "\n"
}

// MaxSize is the most DXVK reads of the file, and MaxPath the longest gaze
// file path it takes; past either it refuses the file.
const (
	MaxSize = 4096
	MaxPath = 1024
)

// Write puts the settings in the file at path, whole at once: DXVK reads it
// at any moment and must never see half of it. gazePath is the shared gaze
// file as the host sees it.
func Write(path string, s Settings, gazePath string) error {
	s.Normalize()
	// '#' starts a comment and a line ends the value, wherever they are.
	if strings.ContainsAny(gazePath, "#\n\r") {
		return fmt.Errorf("視線ファイルの場所に使えない文字があります: %s", gazePath)
	}
	gazeFile := WinePath(gazePath)
	text := s.Text(gazeFile)
	if len(gazeFile) > MaxPath || len(text) > MaxSize {
		return fmt.Errorf("視線ファイルの場所が長すぎます: %s", gazePath)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".dfr-qvfr-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(text); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// WinePath is path as the game sees it: Proton maps the root to drive Z.
func WinePath(path string) string {
	return `Z:` + strings.ReplaceAll(path, "/", `\`)
}

// Env is what turns the quad views on in the game's launch options, with the
// control file at path. Everything else is read from that file.
func Env(path string) []string {
	parts := []string{"DXVK_QVFR=1"}
	if path != DefaultPath {
		parts = append(parts, fmt.Sprintf("DXVK_QVFR_CONTROL_FILE='%s'", WinePath(path)))
	}
	return parts
}
