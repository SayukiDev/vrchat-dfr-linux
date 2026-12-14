package overlay

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dfrmanager/internal/state"
	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/qvfrconfig"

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

func TestQuadPanel(t *testing.T) {
	s := dfrconfig.New()
	q := qvfrconfig.New()
	quad := false
	p := &Panel{St: state.New(),
		Get: func() dfrconfig.Settings { return s }, Set: func(n dfrconfig.Settings) { s = n },
		GetQuad: func() (qvfrconfig.Settings, bool) { return q, quad },
		SetQuad: func(n qvfrconfig.Settings) { q = n },
		SetMode: func(on bool) { quad = on }}
	tt := ui.NewTesterWith(p.View, Width, Height, ui.TesterOptions{Dark: true})
	tt.SetScale(Scale)
	tt.Frame()
	// With VRS the way, the panel is the one of VRS.
	if !tt.HasText("フル解像度の範囲") || tt.HasText("全体の解像度") {
		t.Fatalf("VRS panel: %v", tt.Texts())
	}
	click := func(label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q in %v", label, tt.Texts())
		}
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	// The keys at the top choose the way, and the panel shows its settings.
	click("Quad View")
	if !quad || tt.HasText("フル解像度の範囲") || !tt.HasText("全体の解像度") {
		t.Fatalf("quad panel: %v %v", quad, tt.Texts())
	}
	click("VRS")
	if quad || !tt.HasText("フル解像度の範囲") {
		t.Fatalf("back to VRS: %v %v", quad, tt.Texts())
	}
	click("Quad View")
	click("有効")
	if q.Enabled {
		t.Fatalf("still enabled: %+v", q)
	}
	click("有効")
	was := s
	// The first − is the whole image's resolution.
	click("−")
	if q.Scale != 0.45 || q.Focus != 0.25 || q.FocusScale != 1 {
		t.Fatalf("after −: %+v", q)
	}
	click("＋")
	if q.Scale != 0.5 {
		t.Fatalf("there and back: %v", q.Scale)
	}
	// It stops at the least the setting takes.
	for i := 0; i < 12; i++ {
		click("−")
	}
	if q.Scale != qvfrconfig.ScaleMin {
		t.Fatalf("lowest scale = %v", q.Scale)
	}
	click("ぼかし 0 px")
	click("ぼかし 8 px")
	if q.Fade != 16 {
		t.Fatalf("fade = %d", q.Fade)
	}
	click("ぼかし 16 px")
	click("ぼかし 32 px")
	if q.Fade != 0 {
		t.Fatalf("fade went round to %d", q.Fade)
	}
	click("範囲の枠")
	click("中央に固定")
	if !q.Outline || !q.FixedGaze || !q.Enabled {
		t.Fatalf("keys: %+v", q)
	}
	// The size of the game's image is not the panel's, and VRS is untouched.
	if q.EyeWidth != qvfrconfig.New().EyeWidth || q.Samples != qvfrconfig.New().Samples || s != was {
		t.Fatalf("other settings changed: %+v %+v", q, s)
	}
	if dir := os.Getenv("GUI_SNAPSHOT_DIR"); dir != "" {
		tt.Advance(time.Second)
		tt.Frame()
		img := tt.Image()
		f, _ := os.Create(filepath.Join(dir, "panel-quad.png"))
		defer f.Close()
		png.Encode(f, img)
	}
}
