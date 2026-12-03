package dfrconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	s := New()
	s.FullArea, s.MidArea, s.Coarse, s.Frame, s.Dot, s.SwapEyes, s.GainY = 30, 55, Coarse4x4, 4, true, true, 1.25
	s.Idle, s.IdleDelay = true, 3.5
	if got := Parse(Settings{}, s.Text()); got != s {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, s)
	}
	path := filepath.Join(t.TempDir(), "config")
	if err := Write(path, s); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if got := Parse(New(), string(data)); got != s {
		t.Fatalf("file: %+v", got)
	}
}

func TestNormalize(t *testing.T) {
	s := Settings{FullArea: 80, MidArea: 20, Coarse: "bogus", Frame: 900, GainY: 0}
	s.Normalize()
	if s.MidArea != 80 || s.Coarse != CoarseAuto || s.Frame != 64 || s.GainY != 1 || s.DotRadius != 2 {
		t.Fatalf("%+v", s)
	}
	// One pixel reads as "default thickness" to DXVK.
	s.Frame = 1
	if !strings.Contains(s.Text(), "DXVK_GAZE_FRAME=2\n") {
		t.Fatal(s.Text())
	}
	if got := Parse(New(), "export DXVK_GAZE_FRAME = 1\n# DXVK_GAZE_DOT=1\nDXVK_GAZE_FMT=97\n"); got.Frame != 3 || got.Dot {
		t.Fatalf("%+v", got)
	}
}

func TestLaunchOptions(t *testing.T) {
	got := LaunchOptions(New(), DefaultPath, "/dev/shm/vrchat_dfr_gaze", "/dev/shm/vrchat_dfr_gaze")
	if !strings.HasPrefix(got, "DXVK_GAZE_VRS=1 DXVK_GAZE_FMT=97 ") || !strings.HasSuffix(got, " %command%") ||
		strings.Contains(got, "DXVK_GAZE_CONFIG") {
		t.Fatal(got)
	}
	got = LaunchOptions(New(), "/home/u/.cache/dfr/config", "/home/u/gaze", "/dev/shm/vrchat_dfr_gaze")
	if !strings.Contains(got, `DXVK_GAZE_CONFIG='Z:\home\u\.cache\dfr\config'`) || !strings.Contains(got, `DXVK_GAZE_FILE='Z:\home\u\gaze'`) {
		t.Fatal(got)
	}
}
