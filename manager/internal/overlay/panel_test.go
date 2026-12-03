package overlay

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dfrmanager/internal/state"
	"dfrmanager/pkg/dfrconfig"

	"github.com/egoist/mygo/ui"
)

func TestPanel(t *testing.T) {
	s := dfrconfig.New()
	st := state.New()
	p := &Panel{St: st, Get: func() dfrconfig.Settings { return s }, Set: func(n dfrconfig.Settings) { s = n }}
	tt := ui.NewTesterWith(p.View, Width, Height, ui.TesterOptions{Dark: true})
	tt.SetScale(Scale)
	tt.Frame()
	click := func(x, y float32) {
		tt.ClickAt(x, y)
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	at := func(label string, nth int) (float32, float32) {
		t.Helper()
		// Keys share their labels (−, ＋): they are found by their order.
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q in %v", label, tt.Texts())
		}
		_ = nth
		return r.X + r.W/2, r.Y + r.H/2
	}

	x, y := at("4×4", 0)
	click(x, y)
	if s.Coarse != dfrconfig.Coarse4x4 {
		t.Fatalf("coarse = %q", s.Coarse)
	}
	x, y = at("境界フレーム", 0)
	click(x, y)
	if s.Frame != 3 {
		t.Fatalf("frame = %d", s.Frame)
	}
	click(x, y)
	if s.Frame != 0 {
		t.Fatalf("frame = %d", s.Frame)
	}
	x, y = at("視線ドット", 0)
	click(x, y)
	if !s.Dot {
		t.Fatal("dot stayed off")
	}
	// The first − is the full area's.
	x, y = at("−", 0)
	click(x, y)
	if s.FullArea != 40 || s.MidArea != 65 {
		t.Fatalf("areas = %v %v", s.FullArea, s.MidArea)
	}
	// Growing the full area past the middle one takes it along.
	x, y = at("＋", 0)
	for i := 0; i < 8; i++ {
		click(x, y)
	}
	if s.FullArea != 80 || s.MidArea != 80 {
		t.Fatalf("areas = %v %v", s.FullArea, s.MidArea)
	}

	st.Update(func(s *state.Snapshot) { s.Gaze = state.GazeTracking })
	tt.Frame()
	if !tt.HasText("視線 取得中") {
		t.Fatalf("texts: %v", tt.Texts())
	}
	if dir := os.Getenv("GUI_SNAPSHOT_DIR"); dir != "" {
		tt.Move(x, y)
		tt.Advance(time.Second)
		tt.Frame()
		img := tt.Image()
		pix := append([]byte(nil), img.Pix...)
		roundCorners(pix, img.Stride, img.Bounds().Dx(), img.Bounds().Dy(), cardRadius*Scale)
		copy(img.Pix, pix)
		f, _ := os.Create(filepath.Join(dir, "panel.png"))
		defer f.Close()
		png.Encode(f, img)
	}
}
