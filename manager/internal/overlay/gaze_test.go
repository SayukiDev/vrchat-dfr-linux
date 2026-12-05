package overlay

import (
	"math"
	"testing"
	"time"

	"dfrmanager/pkg/openvr"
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

func TestEyesShut(t *testing.T) {
	for _, c := range []struct {
		name string
		e    openvr.EyeSample
		want bool
	}{
		{"no tracker", openvr.EyeSample{}, false},
		{"no openness", openvr.EyeSample{Active: true}, false},
		{"open", openvr.EyeSample{Active: true, OpenValid: true, Open: [2]float32{0.9, 0.8}}, false},
		{"wink", openvr.EyeSample{Active: true, OpenValid: true, Open: [2]float32{0, 0.9}}, false},
		{"shut", openvr.EyeSample{Active: true, OpenValid: true, Open: [2]float32{0.05, 0.1}}, true},
		// What is left in the sample of a tracker that is gone.
		{"inactive", openvr.EyeSample{OpenValid: true}, false},
	} {
		if got := eyesShut(c.e); got != c.want {
			t.Errorf("%s: eyesShut = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestShutWatch(t *testing.T) {
	var w shutWatch
	t0 := time.Unix(1000, 0)
	w.step(t0, false)
	if w.asleep(t0.Add(time.Hour)) {
		t.Error("asleep with open eyes")
	}
	// A blink is over before the hold.
	w.step(t0, true)
	if w.asleep(t0.Add(shutHold - time.Millisecond)) {
		t.Error("asleep within a blink")
	}
	w.step(t0.Add(shutHold/2), true)
	if !w.asleep(t0.Add(shutHold)) {
		t.Error("not asleep after the hold")
	}
	w.step(t0.Add(shutHold+time.Millisecond), false)
	if w.asleep(t0.Add(time.Hour)) {
		t.Error("asleep after the eyes opened")
	}
}
