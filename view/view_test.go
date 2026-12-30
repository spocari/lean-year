package view

import (
	"math"
	"testing"

	"leanyear/world"
)

var island = world.New(1)

func scene(lean float64) *Scene {
	return &Scene{
		Cam: Camera{X: 78, Y: 16, Z: 80, Yaw: -0.1, Pitch: 0.6, Dist: 78},
		X:   78, Y: 15, Z: 80, T: 60.5, Lean: lean,
	}
}

// TestTrace compares the ray through blocks and masks with one that looks at
// every point on the way.
func TestTrace(t *testing.T) {
	v := New(island)
	for _, lean := range []float64{0, 0.3, -1, 2} {
		s := scene(lean)
		e := newEye(s, 64, 36)
		miss := 0
		for py := range 36 {
			for px := range 64 {
				r := e.ray(float64(px)+0.5, float64(py)+0.5)
				h := v.trace(&r, e.near, far, nil)
				u, end := e.near, 260.0
				for ; u < end; u += 0.01 {
					p := r.o.along(r.d, u)
					if island.At(int(math.Floor(p[0])), int(math.Floor(p[1])), int(math.Floor(p[2])), int(math.Floor(r.t(u)))) != world.Air {
						break
					}
				}
				if d := math.Min(h.u, end) - math.Min(u, end); math.Abs(d) > 0.03 {
					miss++
				}
			}
		}
		if miss > 64*36/200 {
			t.Errorf("lean %v: %d of %d rays differ", lean, miss, 64*36)
		}
	}
}

// TestColumn checks that the ruler and the picture agree.
func TestColumn(t *testing.T) {
	s := scene(1.3)
	for _, x := range []float64{0, 100, 320, 500} {
		if got := s.Column(s.When(x, 640, 360), 640, 360); math.Abs(got-x) > 1e-6 {
			t.Errorf("column %v: %v", x, got)
		}
	}
	px, _, _ := s.Project(s.X+20*math.Cos(s.Cam.Yaw), 16, s.Z+20*math.Sin(s.Cam.Yaw), 640, 360)
	if a, b := s.When(px, 640, 360), s.T+20*1.3; math.Abs(a-b) > 0.5 {
		t.Errorf("ruler says %v, the slice %v", a, b)
	}
}

func BenchmarkDraw(b *testing.B) {
	v, s := New(island), scene(1.2)
	pix := make([]byte, 640*360*4)
	for b.Loop() {
		v.Draw(s, pix, 640, 360)
	}
}
