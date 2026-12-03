// Package overlay is the SteamVR side of the manager: a panel of the live
// settings, drawn off screen with the same UI toolkit as the window and
// shown as a tab of SteamVR's dashboard, where SteamVR's own laser works it.
package overlay

import (
	"fmt"
	"time"

	"dfrmanager/internal/state"
	"dfrmanager/pkg/dfrconfig"

	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu/theme"
)

// The panel's size in the view's units, and how many pixels each is drawn
// with: enough to read in a headset.
const (
	Width  = 800
	Height = 450
	Scale  = 1.5

	cardRadius = 28
	keyHeight  = 66
	keyGap     = 8
	// areaStep is how far a press of - or + moves an area, in percent.
	areaStep = 5
)

// Panel is the view shown in VR. It belongs to the goroutine that draws it.
type Panel struct {
	// Get returns the settings as they are, and Set applies new ones.
	Get func() dfrconfig.Settings
	Set func(dfrconfig.Settings)
	St  *state.Store
}

var (
	keyColor = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
	keyLit   = ui.Animation{Duration: 40 * time.Millisecond, Ease: ui.EaseOut}
)

// key draws one button of the panel and reports whether it was clicked.
// Under a pointer it takes a color of another hue than its neighbors: a
// shade lighter cannot be told apart at the end of a laser.
func (p *Panel) key(c *ui.Context, t *theme.Theme, label string, chosen bool) bool {
	b := ui.ButtonBase(c).Grow(1).Basis(0).Height(keyHeight).Radius(16).Center().Label(label)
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
	// The signs of the steppers are drawn larger than the words.
	size := float32(18)
	if len([]rune(label)) == 1 {
		size = 28
	}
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

	label := func(text string) {
		ui.Text(c, text).FontSize(16).TextColor(t.Scheme.OnSurfaceVariant).SingleLine()
	}
	ui.Column(c).Fill().Background(t.Scheme.SurfaceContainer).Padding(22, 26).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "DFR Manager").FontSize(24).FontWeight(700).TextColor(t.Scheme.OnSurface)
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
}
