package qvfrconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestText(t *testing.T) {
	s := New()
	s.Scale, s.Focus, s.FocusScale, s.Fade, s.Outline, s.Samples = 0.25, 0.125, 0.75, 24, true, 4
	got := s.Text(`Z:\dev\shm\vrchat_dfr_gaze`)
	want := `# Written by DFR Manager. DXVK re-reads this file while the game runs.
enabled=on
scale=0.25
focus=0.125
focus_scale=0.75
color_fade_pixels=24
outline=on
size=5184x2592
samples=4
format=97
gaze=shared
gaze_file=Z:\dev\shm\vrchat_dfr_gaze
`
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	// DXVK refuses a file with a key twice.
	seen := map[string]bool{}
	for _, line := range s.Lines("x") {
		key, _, _ := strings.Cut(line, "=")
		if seen[key] {
			t.Fatalf("key written twice: %s", key)
		}
		seen[key] = true
	}
}

func TestNormalize(t *testing.T) {
	s := Settings{Scale: 7, Focus: -1, FocusScale: 0.01, Fade: 9000, EyeWidth: 100000, EyeHeight: 0, Samples: 3}
	s.Normalize()
	want := Settings{Scale: 1, Focus: 0.25, FocusScale: ScaleMin, Fade: FadeMax, EyeWidth: 2592, EyeHeight: 2592, Samples: 2}
	if s != want {
		t.Fatalf("got %+v\nwant %+v", s, want)
	}
	// What DXVK takes stays as it is.
	ok := Settings{Enabled: true, Scale: 0.3, Focus: 0.2, FocusScale: 0.9, Fade: 8, EyeWidth: 2016, EyeHeight: 2240, Samples: 4, FixedGaze: true}
	n := ok
	n.Normalize()
	if n != ok {
		t.Fatalf("changed: %+v", n)
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "control")
	s := New()
	s.Scale, s.FixedGaze = 99, true
	if err := Write(path, s, "/dev/shm/vrchat_dfr_gaze"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	for _, line := range []string{"scale=1\n", "gaze=fixed\n", `gaze_file=Z:\dev\shm\vrchat_dfr_gaze` + "\n"} {
		if !strings.Contains(text, line) {
			t.Fatalf("missing %q in:\n%s", line, text)
		}
	}
	// Nothing is left beside the file.
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("left behind: %v", entries)
	}
	// A path that would end the value early is not written.
	if err := Write(path, s, "/tmp/a#b"); err == nil {
		t.Fatal("comment character accepted")
	}
	if err := Write(path, s, "/"+strings.Repeat("x", MaxSize)); err == nil {
		t.Fatal("oversized file written")
	}
}

func TestEnv(t *testing.T) {
	if got := strings.Join(Env(DefaultPath), " "); got != "DXVK_QVFR=1" {
		t.Fatal(got)
	}
	got := strings.Join(Env("/home/u/qvfr"), " ")
	if got != `DXVK_QVFR=1 DXVK_QVFR_CONTROL_FILE='Z:\home\u\qvfr'` {
		t.Fatal(got)
	}
}
