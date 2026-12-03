package overlay

import (
	"math"
	"testing"
)

func TestFoveaUV(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	for _, c := range []struct {
		ndc  [2]float32
		u, v float32
		ok   bool
	}{
		{[2]float32{0, 0}, 0.5, 0.5, true},
		// Up in device coordinates is the top of the image.
		{[2]float32{-1, 1}, 0, 0, true},
		{[2]float32{1, -1}, 1, 1, true},
		{[2]float32{0.5, 0.5}, 0.75, 0.25, true},
		// Past the edge, the gaze stays at the edge.
		{[2]float32{-1.5, 3}, 0, 0, true},
		{[2]float32{nan, 0}, 0.5, 0.5, false},
		{[2]float32{0, inf}, 0.5, 0.5, false},
	} {
		u, v, ok := foveaUV(c.ndc)
		if u != c.u || v != c.v || ok != c.ok {
			t.Errorf("foveaUV(%v) = %v, %v, %v; want %v, %v, %v", c.ndc, u, v, ok, c.u, c.v, c.ok)
		}
	}
}
