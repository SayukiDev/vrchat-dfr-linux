package overlay

import "math"

// roundCorners makes what is outside the card see-through: the pixels of
// pix, width×height of RGBA, past corners of radius r. The view draws the
// card with the same corners, over a background that fills the image.
func roundCorners(pix []byte, stride, width, height int, r float64) {
	n := int(math.Ceil(r))
	if n <= 0 || 2*n > width || 2*n > height || len(pix) < (height-1)*stride+width*4 {
		return
	}
	for y := range n {
		for x := range n {
			// How much of the pixel is inside the corner, from how far its
			// middle is from the middle of the corner's circle.
			cover := r - math.Hypot(r-float64(x)-0.5, r-float64(y)-0.5) + 0.5
			if cover >= 1 {
				continue
			}
			cover = max(cover, 0)
			for _, at := range [4][2]int{{x, y}, {width - 1 - x, y}, {x, height - 1 - y}, {width - 1 - x, height - 1 - y}} {
				a := &pix[at[1]*stride+at[0]*4+3]
				*a = uint8(float64(*a)*cover + 0.5)
			}
		}
	}
}

// cover is how much of the pixel at x, y is inside the rectangle from x0, y0
// to x1, y1 with corners of radius r, 0 to 1.
func cover(x, y int, x0, y0, x1, y1, r float64) float64 {
	px, py := float64(x)+0.5, float64(y)+0.5
	// How far inside the edges; in a corner, how far inside its circle.
	dx := min(px-x0, x1-px)
	dy := min(py-y0, y1-py)
	d := min(dx, dy)
	if dx < r && dy < r {
		d = r - math.Hypot(r-dx, r-dy)
	}
	return min(max(d+0.5, 0), 1)
}
