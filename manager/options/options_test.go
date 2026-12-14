package options

import (
	"testing"

	"dfrmanager/pkg/qvfrconfig"
)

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
