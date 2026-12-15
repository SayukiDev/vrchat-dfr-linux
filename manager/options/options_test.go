package options

import (
	"testing"

	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/qvfrconfig"
)

// The files the game reads say which way draws: the other is told to rest.
func TestLive(t *testing.T) {
	c := &Config{DFR: dfrconfig.New(), QVFR: qvfrconfig.New()}
	c.DFR.Frame, c.DFR.Dot, c.DFR.Idle = 3, true, true
	c.SetQuadView(false)
	if c.QuadView() || c.LiveDFR() != c.DFR || c.LiveQVFR().Enabled {
		t.Fatalf("VRS: %+v %+v", c.LiveDFR(), c.LiveQVFR())
	}
	c.SetQuadView(true)
	d := c.LiveDFR()
	if !c.QuadView() || c.LiveQVFR() != c.QVFR || d.FullArea != 100 || d.MidArea != 100 || d.Frame != 0 || d.Dot || d.Idle {
		t.Fatalf("quad views: %+v %+v", d, c.LiveQVFR())
	}
	// What is kept is untouched: going back brings the areas back.
	if c.DFR.FullArea == 100 || !c.QVFR.Enabled {
		t.Fatalf("settings changed: %+v %+v", c.DFR, c.QVFR)
	}
}

func TestTakeEyeSize(t *testing.T) {
	c := &Config{QVFR: qvfrconfig.New(), QVFRAutoSize: true}
	was := c.QVFR
	// Nothing known, or a size the quad views cannot have, changes nothing.
	for _, size := range [][2]int{{0, 0}, {2000, 0}, {-1, 2000}, {qvfrconfig.EyeWidthMax + 1, 2000}, {2000, qvfrconfig.EyeHeightMax + 1}} {
		if c.TakeEyeSize(size[0], size[1]) || c.QVFR != was {
			t.Fatalf("%v taken: %+v", size, c.QVFR)
		}
	}
	if !c.TakeEyeSize(3120, 3408) || c.QVFR.EyeWidth != 3120 || c.QVFR.EyeHeight != 3408 {
		t.Fatalf("not taken: %+v", c.QVFR)
	}
	// The same again is no change, so nothing is written for it.
	if c.TakeEyeSize(3120, 3408) {
		t.Fatal("taken twice")
	}
	// The rest of the settings stay.
	was.EyeWidth, was.EyeHeight = 3120, 3408
	if c.QVFR != was {
		t.Fatalf("other settings changed: %+v", c.QVFR)
	}
	// By hand, SteamVR's size is left alone.
	c.QVFRAutoSize = false
	if c.TakeEyeSize(2000, 2000) || c.QVFR != was {
		t.Fatalf("taken while by hand: %+v", c.QVFR)
	}
}
