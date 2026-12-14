// Package overlay is the SteamVR side of the manager: a panel of the live
// settings, drawn off screen with the same UI toolkit as the window and
// shown as a tab of SteamVR's dashboard, where SteamVR's own laser works it.
package overlay

import (
	"fmt"
	"math"
	"time"

	"dfrmanager/internal/state"
	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/qvfrconfig"

	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu/theme"
)

// The panel's size in the view's units, and how many pixels each is drawn
// with: enough to read in a headset.
const (
	Width  = 800
	Height = 450
	Scale  = 2

	cardRadius = 28
	keyHeight  = 66
	keyGap     = 8
	// areaStep is how far a press of - or + moves an area, in percent.
	areaStep = 5
	// The keys at the top that choose the way of drawing.
	modeWidth  = 132
	modeHeight = 44
)

// Panel is the view shown in VR. It belongs to the goroutine that draws it.
type Panel struct {
	// Get returns the settings as they are, and Set applies new ones.
	Get func() dfrconfig.Settings
	Set func(dfrconfig.Settings)
	// GetQuad returns the settings of the quad views and whether those are
	// the way the game draws, and SetQuad applies new ones. While they are
	// the way, the panel shows them in place of the VRS settings. Without
	// GetQuad the panel is of the VRS settings only.
	GetQuad func() (qvfrconfig.Settings, bool)
	SetQuad func(qvfrconfig.Settings)
	// SetMode chooses the way the game draws: the quad views or VRS. With
	// it the panel has the two keys that choose.
	SetMode func(quad bool)
	St      *state.Store
}

var (
	keyColor = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
	keyLit   = ui.Animation{Duration: 40 * time.Millisecond, Ease: ui.EaseOut}
)

// key draws one button of the panel and reports whether it was clicked.
// Under a pointer it takes a color of another hue than its neighbors: a
// shade lighter cannot be told apart at the end of a laser.
func (p *Panel) key(c *ui.Context, t *theme.Theme, label string, chosen bool) bool {
	// The signs of the steppers are drawn larger than the words.
	size := float32(18)
	if len([]rune(label)) == 1 {
		size = 28
	}
	return p.press(c, ui.ButtonBase(c).Grow(1).Basis(0).Height(keyHeight).Radius(16), t, label, chosen, size)
}

// modeKey is one of the two keys at the top that choose the way of drawing.
func (p *Panel) modeKey(c *ui.Context, t *theme.Theme, label string, chosen bool) bool {
	return p.press(c, ui.ButtonBase(c).Width(modeWidth).Height(modeHeight).Radius(modeHeight/2), t, label, chosen, 16)
}

// press gives the button b the look of a key and reports whether it was
// clicked.
func (p *Panel) press(c *ui.Context, b ui.Element, t *theme.Theme, label string, chosen bool, size float32) bool {
	b.Center().Label(label)
	bg, fg, edge := t.Scheme.SurfaceContainerHighest, t.Scheme.OnSurface, ui.Transparent
	if chosen {
		bg, fg = t.Scheme.Primary, t.Scheme.OnPrimary
	}
	lit := b.Hovered()
	motion := keyColor
	if lit {
		motion = keyLit
		edge = t.Scheme.Primary
		if chosen {
			edge = t.Scheme.OnPrimaryContainer
		}
		bg, fg = t.Scheme.PrimaryContainer, t.Scheme.OnPrimaryContainer
	}
	b.Background(b.AnimateColor("bg", bg, motion)).TextColor(b.AnimateColor("fg", fg, motion)).
		Border(2, b.AnimateColor("edge", edge, motion))
	pose := ui.Pose{}
	switch {
	case b.Pressed():
		pose = ui.Pose{Scale: 0.93}
	case lit:
		pose = ui.Pose{Scale: 1.04}
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		ui.Text(c, label).FontSize(size).FontWeight(600).SingleLine()
	})
	return b.Clicked()
}

// stepper is one area: its name, how much of the eye it is, and the keys
// that shrink and grow it. It reports the value after this frame.
func (p *Panel) stepper(c *ui.Context, t *theme.Theme, name, minus, plus string, value, lo, hi float64) float64 {
	ui.Row(c).FillWidth().Gap(keyGap).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Width(160).Shrink(0).Gap(2).Children(func() {
			ui.Text(c, name).FontSize(16).TextColor(t.Scheme.OnSurfaceVariant).SingleLine()
			ui.Text(c, fmt.Sprintf("%.0f%%", value)).FontSize(26).FontWeight(600).TextColor(t.Scheme.OnSurface).SingleLine()
		})
		if p.key(c.Key(minus), t, minus, false) {
			value = max(value-areaStep, lo)
		}
		if p.key(c.Key(plus), t, plus, false) {
			value = min(value+areaStep, hi)
		}
	})
	return value
}

func gazeText(snap state.Snapshot) (string, bool) {
	switch snap.Gaze {
	case state.GazeTracking:
		return "視線 取得中", true
	case state.GazeInvalid:
		return "視線 待機中", false
	case state.GazeStale:
		return "ブリッジ停止", false
	}
	return "ブリッジなし", false
}

var coarseKeys = []struct{ label, value string }{
	{"自動", dfrconfig.CoarseAuto}, {"2×2", dfrconfig.Coarse2x2}, {"2×4", dfrconfig.Coarse2x4}, {"4×4", dfrconfig.Coarse4x4},
}

// View is the panel's view. It fills the image: the corners are cut after.
func (p *Panel) View(c *ui.Context) {
	t := useTheme(c)
	s := p.Get()
	was := s
	var snap state.Snapshot
	if p.St != nil {
		snap = p.St.Get()
	}

	var (
		q    qvfrconfig.Settings
		quad bool
	)
	if p.GetQuad != nil {
		q, quad = p.GetQuad()
	}
	wasQuad := q
	// mode is the way of drawing after this frame.
	mode := quad

	label := func(text string) {
		ui.Text(c, text).FontSize(16).TextColor(t.Scheme.OnSurfaceVariant).SingleLine()
	}
	ui.Column(c).Fill().Background(t.Scheme.SurfaceContainer).Padding(22, 26).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "DFR Manager").FontSize(24).FontWeight(700).TextColor(t.Scheme.OnSurface)
			switch {
			case p.SetMode != nil && p.GetQuad != nil:
				// The way of drawing, which is also whose settings these
				// are: the two ways share the panel.
				ui.Row(c).Gap(keyGap).Children(func() {
					if p.modeKey(c.Key("mode-vrs"), t, "VRS", !quad) {
						mode = false
					}
					if p.modeKey(c.Key("mode-quad"), t, "Quad View", quad) {
						mode = true
					}
				})
			case quad:
				ui.Row(c).Padding(6, 14).Radius(16).Background(t.Scheme.PrimaryContainer).Children(func() {
					ui.Text(c, "Quad View").FontSize(15).FontWeight(600).TextColor(t.Scheme.OnPrimaryContainer).SingleLine()
				})
			}
			ui.Spacer(c)
			text, ok := gazeText(snap)
			bg, fg := t.Scheme.TertiaryContainer, t.Scheme.OnTertiaryContainer
			if ok {
				bg, fg = t.Scheme.SecondaryContainer, t.Scheme.OnSecondaryContainer
			}
			ui.Row(c).Padding(6, 14).Radius(16).Background(bg).Children(func() {
				ui.Text(c, text).FontSize(15).FontWeight(600).TextColor(fg).SingleLine()
			})
		})

		if quad {
			p.quadKeys(c, t, &q, label)
			return
		}
		ui.Row(c).FillWidth().Grow(1).Gap(28).AlignItems(ui.Start).Children(func() {
			// The areas on the left, what is drawn past and over them on
			// the right.
			ui.Column(c).Grow(1).Basis(0).Gap(18).Children(func() {
				s.FullArea = p.stepper(c.Key("full"), t, "フル解像度の範囲", "−", "＋", s.FullArea, 5, 100)
				// The middle area holds the full one: growing one past the
				// other takes it along.
				s.MidArea = max(s.MidArea, s.FullArea)
				mid := p.stepper(c.Key("mid"), t, "2×2 までの範囲", "−", "＋", s.MidArea, 5, 100)
				if mid < s.FullArea {
					s.FullArea = mid
				}
				s.MidArea = mid
				label("範囲は片目の画像に対する割合です")
			})
			ui.Column(c).Grow(1).Basis(0).Gap(keyGap).Children(func() {
				label("外周のシェーディングレート")
				for row := 0; row < len(coarseKeys); row += 2 {
					ui.Row(c.Key(row)).FillWidth().Gap(keyGap).Children(func() {
						for _, k := range coarseKeys[row : row+2] {
							if p.key(c.Key("coarse-"+k.value), t, k.label, s.Coarse == k.value) {
								s.Coarse = k.value
							}
						}
					})
				}
				ui.Box(c).Height(6)
				label("デバッグ表示")
				ui.Row(c).FillWidth().Gap(keyGap).Children(func() {
					if p.key(c.Key("frame"), t, "境界フレーム", s.Frame > 0) {
						if s.Frame > 0 {
							s.Frame = 0
						} else {
							s.Frame = 3
						}
					}
					if p.key(c.Key("dot"), t, "視線ドット", s.Dot) {
						s.Dot = !s.Dot
					}
				})
			})
		})
	})

	if s != was && p.Set != nil {
		s.Normalize()
		p.Set(s)
	}
	if mode != quad && p.SetMode != nil {
		p.SetMode(mode)
	}
	if q != wasQuad && p.SetQuad != nil {
		q.Normalize()
		p.SetQuad(q)
	}
}

// fadeSteps are the widths of the blend between the two views that the
// fade key goes through, in pixels.
var fadeSteps = []int{0, 8, 16, 32}

// quadKeys is the panel's body for the quad views: the sizes of the two
// views on the left, what is turned on and off on the right. The size of the
// game's image and its anti-aliasing are set once, in the window.
func (p *Panel) quadKeys(c *ui.Context, t *theme.Theme, q *qvfrconfig.Settings, label func(string)) {
	// Settings are fractions kept as whole percents, so that steps there
	// and back end where they began.
	percent := func(key, name string, v *float64, lo float64) {
		was := math.Round(*v * 100)
		// The lowest step is the least the setting takes, not zero.
		if now := p.stepper(c.Key(key), t, name, "−", "＋", was, lo*100, 100); now != was {
			*v = now / 100
		}
	}
	ui.Row(c).FillWidth().Grow(1).Gap(28).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(18).Children(func() {
			percent("scale", "全体の解像度", &q.Scale, qvfrconfig.ScaleMin)
			percent("focus", "注視の範囲", &q.Focus, qvfrconfig.FocusMin)
			percent("focus-scale", "注視の解像度", &q.FocusScale, qvfrconfig.ScaleMin)
			label("割合は片目の画像の一辺に対するものです")
		})
		ui.Column(c).Grow(1).Basis(0).Gap(keyGap).Children(func() {
			label("描画")
			ui.Row(c).FillWidth().Gap(keyGap).Children(func() {
				if p.key(c.Key("enabled"), t, "有効", q.Enabled) {
					q.Enabled = !q.Enabled
				}
				// The fade goes round its steps: a key is easier to hit
				// with a laser than a slider is to drag.
				if p.key(c.Key("fade"), t, fmt.Sprintf("ぼかし %d px", q.Fade), q.Fade > 0) {
					next := fadeSteps[0]
					for _, step := range fadeSteps {
						if step > q.Fade {
							next = step
							break
						}
					}
					q.Fade = next
				}
			})
			ui.Box(c).Height(6)
			label("デバッグ表示")
			ui.Row(c).FillWidth().Gap(keyGap).Children(func() {
				if p.key(c.Key("outline"), t, "範囲の枠", q.Outline) {
					q.Outline = !q.Outline
				}
				if p.key(c.Key("fixed"), t, "中央に固定", q.FixedGaze) {
					q.FixedGaze = !q.FixedGaze
				}
			})
		})
	})
}
