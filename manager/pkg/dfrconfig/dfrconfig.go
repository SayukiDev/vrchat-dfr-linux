// Package dfrconfig is the live settings file the patched DXVK re-reads while
// a game runs: NAME=value lines named like its environment variables.
package dfrconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultPath is where DXVK looks unless DXVK_GAZE_CONFIG says otherwise
// (as the Wine path Z:\dev\shm\vrchat_dfr_config).
const DefaultPath = "/dev/shm/vrchat_dfr_config"

// Shading rate codes of the outer zone: (log2(w) << 2) | log2(h).
const (
	CoarseAuto = "auto"
	Coarse2x2  = "5"
	Coarse2x4  = "6"
	Coarse4x2  = "9"
	Coarse4x4  = "10"
)

// Settings are the values DXVK follows while it runs.
type Settings struct {
	// FullArea and MidArea are percents of one eye's image: full rate
	// inside the first, at most 2x2 inside the second.
	FullArea float64 `json:"full_area"`
	MidArea  float64 `json:"mid_area"`
	// Coarse is CoarseAuto or a rate code, for what lies past MidArea.
	Coarse string `json:"coarse"`
	// Frame is the thickness in pixels of the outline of the areas, 0 off.
	Frame int `json:"frame"`
	// Dot draws the gaze points, DotRadius pixels in half-size.
	Dot       bool `json:"dot"`
	DotRadius int  `json:"dot_radius"`
	FlipY     bool `json:"flip_y"`
	SwapEyes  bool `json:"swap_eyes"`
	// GainY scales the vertical gaze offset around the center.
	GainY float64 `json:"gain_y"`
	// Idle shades the whole image at the outer rate while a live gaze
	// writer has had no gaze for IdleDelay seconds: the headset is off.
	Idle      bool    `json:"idle"`
	IdleDelay float64 `json:"idle_delay"`
}

// The wait before the idle rate: long enough for a blink to pass.
const (
	IdleDelayDefault = 2.0
	IdleDelayMax     = 30.0
)

// New returns the settings tested with VRChat.
func New() Settings {
	return Settings{FullArea: 45, MidArea: 65, Coarse: CoarseAuto, DotRadius: 24, FlipY: true, GainY: 1,
		IdleDelay: IdleDelayDefault}
}

// Normalize brings the settings into what DXVK takes: the areas in order
// and in range, a coarse rate it knows.
func (s *Settings) Normalize() {
	s.FullArea = min(max(s.FullArea, 1), 100)
	s.MidArea = min(max(s.MidArea, s.FullArea), 100)
	if s.Coarse != CoarseAuto {
		if n, err := strconv.Atoi(s.Coarse); err != nil || n < 0 || n > 10 {
			s.Coarse = CoarseAuto
		}
	}
	s.Frame = min(max(s.Frame, 0), 64)
	s.DotRadius = min(max(s.DotRadius, 2), 200)
	if s.GainY <= 0 {
		s.GainY = 1
	}
	s.GainY = min(max(s.GainY, 0.2), 3)
	// Settings from before there was a delay have none.
	if s.IdleDelay <= 0 {
		s.IdleDelay = IdleDelayDefault
	}
	s.IdleDelay = min(s.IdleDelay, IdleDelayMax)
}

func flag(on bool) string {
	if on {
		return "1"
	}
	return "0"
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Lines are the settings as DXVK reads them, one variable each.
func (s Settings) Lines() []string {
	// FRAME=1 means the default thickness to DXVK, so one pixel cannot be
	// asked for: it is written as two.
	frame := s.Frame
	if frame == 1 {
		frame = 2
	}
	return []string{
		"DXVK_GAZE_FULL_AREA=" + num(s.FullArea),
		"DXVK_GAZE_MID_AREA=" + num(s.MidArea),
		"DXVK_GAZE_COARSE=" + s.Coarse,
		"DXVK_GAZE_FRAME=" + strconv.Itoa(frame),
		"DXVK_GAZE_DOT=" + flag(s.Dot),
		"DXVK_GAZE_DOT_RADIUS=" + strconv.Itoa(s.DotRadius),
		"DXVK_GAZE_FLIP_Y=" + flag(s.FlipY),
		"DXVK_GAZE_SWAP_EYES=" + flag(s.SwapEyes),
		"DXVK_GAZE_GAIN_Y=" + num(s.GainY),
		"DXVK_GAZE_IDLE=" + flag(s.Idle),
		"DXVK_GAZE_IDLE_DELAY=" + num(s.IdleDelay),
	}
}

// Text is the whole file.
func (s Settings) Text() string {
	return "# Written by DFR Manager. DXVK re-reads this file while the game runs.\n" +
		strings.Join(s.Lines(), "\n") + "\n"
}

// Parse reads the settings from a file's text over base: what the text does
// not name keeps its value.
func Parse(base Settings, text string) Settings {
	s := base
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || value == "" || strings.HasPrefix(key, "#") {
			continue
		}
		f, _ := strconv.ParseFloat(value, 64)
		switch strings.TrimPrefix(key, "DXVK_GAZE_") {
		case "FULL_AREA":
			s.FullArea = f
		case "MID_AREA":
			s.MidArea = f
		case "COARSE", "MAXRATE":
			s.Coarse = value
		case "FRAME":
			s.Frame = int(f)
			if f == 1 {
				s.Frame = 3
			}
		case "DOT":
			s.Dot = value == "1"
		case "DOT_RADIUS":
			s.DotRadius = int(f)
		case "FLIP_Y":
			s.FlipY = value == "1"
		case "SWAP_EYES":
			s.SwapEyes = value == "1"
		case "GAIN_Y":
			s.GainY = f
		case "IDLE":
			s.Idle = value == "1"
		case "IDLE_DELAY":
			s.IdleDelay = f
		}
	}
	s.Normalize()
	return s
}

// Write puts the settings in the file at path, whole at once: DXVK reads it
// when told to and must never see half of it.
func Write(path string, s Settings) error {
	s.Normalize()
	tmp, err := os.CreateTemp(filepath.Dir(path), ".dfr-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(s.Text()); err != nil {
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

// LaunchOptions is what goes in Steam's launch options for the game, with
// the files at configPath and gazePath: the settings that are read once as
// the game starts, and the starting values of the live ones.
func LaunchOptions(s Settings, configPath, gazePath, defaultGaze string) string {
	s.Normalize()
	parts := []string{"DXVK_GAZE_VRS=1", "DXVK_GAZE_FMT=97"}
	parts = append(parts, s.Lines()...)
	if configPath != DefaultPath {
		parts = append(parts, fmt.Sprintf("DXVK_GAZE_CONFIG='%s'", WinePath(configPath)))
	}
	if gazePath != defaultGaze {
		parts = append(parts, fmt.Sprintf("DXVK_GAZE_FILE='%s'", WinePath(gazePath)))
	}
	return strings.Join(parts, " ") + " %command%"
}
