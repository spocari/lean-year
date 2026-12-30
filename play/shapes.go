package play

import (
	"math"

	"leanyear/view"
)

// walker is the one who walks, at a point of the stride (in voxels walked).
func walker(stride float64) *view.Shape {
	s := view.NewShape(12, 17, 11,
		view.Paint(0xd8332f, 0.10), // 1 cape
		view.Paint(0xa82228, 0.06), // 2 its folds
		view.Paint(0xffdcb8, 0.12), // 3 face
		view.Paint(0x3a2c34, 0),    // 4 boots, eyes
		view.Paint(0xffd860, 1.8),  // 5 lantern
		view.Paint(0x4a4452, 0),    // 6 its frame
		view.Paint(0xf4e8d8, 0.08), // 7 scarf
	)
	swing := math.Sin(stride / 2.2 * math.Pi)
	bob := 0
	if math.Abs(swing) > 0.6 {
		bob = 1
	}
	for i, k := range [2]float64{1, -1} { // legs
		x, z := 3+3*i, 5+int(math.Round(swing*2*k))
		s.Box(x, 0, z-1, x+2, 1, z+1, 4)
		s.Box(x, 1, z, x+2, 4, z+1, 4)
	}
	y := 3 + bob
	for i := range 7 { // cape, wide below
		w := 4 - i/3
		s.Box(5-w, y+i, 5-w+1, 6+w, y+i+1, 5+w, 1)
	}
	for i := range 4 {
		s.Box(2+2*i, y, 7, 3+2*i, y+4, 9, 2)
	}
	h := y + 7
	s.Box(3, h-1, 3, 8, h, 8, 7)
	s.Box(3, h, 3, 8, h+5, 8, 1) // hood
	s.Box(4, h+5, 4, 7, h+6, 8, 1)
	s.Box(5, h+5, 7, 6, h+7, 9, 2)
	s.Box(4, h, 2, 7, h+4, 4, 3) // face looks to -z
	s.Set(4, h+2, 2, 4)
	s.Set(6, h+2, 2, 4)
	l := int(math.Round(swing)) // lantern
	s.Box(9, y+4, 3+l, 11, y+5, 6+l, 1)
	s.Box(9, y, 2+l, 12, y+3, 5+l, 5)
	s.Box(9, y+3, 2+l, 12, y+4, 5+l, 6)
	return s
}

// dials are the lost hours, each showing its own.
var dials = func() (d [13]*view.Shape) {
	for n := range d {
		s := view.NewShape(13, 14, 3,
			view.Paint(0xffb820, 0.55), // 1 rim
			view.Paint(0xfff6e0, 0.35), // 2 dial
			view.Paint(0x4a2a30, 0),    // 3 hands
			view.Paint(0xffe27a, 0.9),  // 4 marks
		)
		for y := range 13 {
			for x := range 13 {
				r := math.Hypot(float64(x)-6, float64(y)-6)
				switch {
				case r > 6.4:
				case r > 4.7:
					s.Box(x, y, 0, x+1, y+1, 3, 1)
				default:
					s.Set(x, y, 1, 2)
				}
			}
		}
		s.Box(5, 13, 1, 8, 14, 2, 1)
		hand := func(a, l float64) {
			for r := 0.0; r <= l; r += 0.4 {
				x, y := int(math.Round(6+math.Sin(a)*r)), int(math.Round(6+math.Cos(a)*r))
				s.Set(x, y, 0, 3)
				s.Set(12-x, y, 2, 3)
			}
		}
		// seen from -z, x runs to the left
		hand(-float64(n)/12*2*math.Pi, 2.6)
		hand(0, 4)
		d[n] = s
	}
	return d
}()

// Roman is a number from 1 to 12 as on a clock.
func Roman(n int) string {
	return [13]string{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}[n]
}
