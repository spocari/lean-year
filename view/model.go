package view

import (
	"math"

	"leanyear/world"
)

// Shape is a small block of voxels. Vox holds colour numbers, 0 for air, x
// fastest, then z, then y.
type Shape struct {
	W, H, D int
	Vox     []uint8
	Pal     []Tint
}

// Tint is a colour of a shape, and how much it shines.
type Tint struct {
	C    [3]float32
	Glow float32
}

// Paint makes a Tint of a colour as painters write it.
func Paint(hexColor uint32, glow float32) Tint { return Tint{hex(hexColor), glow} }

// NewShape is an empty shape.
func NewShape(w, h, d int, pal ...Tint) *Shape {
	return &Shape{W: w, H: h, D: d, Vox: make([]uint8, w*h*d), Pal: append([]Tint{{}}, pal...)}
}

// Set paints one voxel; outside the shape it does nothing.
func (s *Shape) Set(x, y, z int, c uint8) {
	if uint(x) < uint(s.W) && uint(y) < uint(s.H) && uint(z) < uint(s.D) {
		s.Vox[(y*s.D+z)*s.W+x] = c
	}
}

// Box paints from the first corner up to, not including, the second.
func (s *Shape) Box(x0, y0, z0, x1, y1, z1 int, c uint8) {
	for y := y0; y < y1; y++ {
		for z := z0; z < z1; z++ {
			for x := x0; x < x1; x++ {
				s.Set(x, y, z, c)
			}
		}
	}
}

func (v *View) model(s *Scene, e *eye, m *Model) {
	sh := m.Shape
	k := m.Scale
	tall := float64(sh.H) * k
	mid := vec{m.X, m.Y + tall/2, m.Z}
	cx, cy, u := e.project(mid)
	if u < e.near {
		return
	}
	wide := math.Hypot(float64(sh.W), float64(sh.D)) * k / 2
	rad := math.Hypot(wide, tall/2) / u / e.scale
	x0, x1 := max(0, int(cx-rad)-1), min(v.w, int(cx+rad)+2)
	y0, y1 := max(0, int(cy-rad)-1), min(v.h, int(cy+rad)+2)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	t := s.TimeAt(m.X, m.Z)
	if t < 0 || t >= world.T {
		return
	}
	sun := vec(sunDirs[int(t)])
	lit := sunLight.at(t)
	if v.blocked(mid, sun, int(t), nil) {
		lit = lit.mul(0.15)
	}
	amb := skyLight.at(t)
	if g := v.W.Glow(m.X, m.Y+1, m.Z, t); g > 0 {
		amb = amb.add(lampColor.mul(float32(g) * 0.8))
	}
	amb = amb.add(v.flash(s, mid, vec{0, 1, 0}))
	sy, cyw := math.Sincos(m.Yaw)
	// into the shape's own axes: turn round, shrink, move
	in := func(p vec) vec {
		return vec{(p[0]*cyw + p[2]*sy) / k, p[1] / k, (-p[0]*sy + p[2]*cyw) / k}
	}
	base := vec{float64(sh.W) / 2, 0, float64(sh.D) / 2}
	o := in(e.pos.along(vec{m.X, m.Y, m.Z}, -1)).add(base)
	ls := in(sun).mul(k)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			d := in(e.ray(float64(x)+0.5, float64(y)+0.5).d)
			c, ax, side, far := sh.cast(o, d)
			if c == 0 {
				continue
			}
			i := y*v.w + x
			tint := sh.Pal[c]
			if float32(far) > v.depth[i]+0.05 {
				if m.Ghost && (x+y)%2 == 0 {
					v.hdr[i] = v.hdr[i].mix(rgb{1.0, 0.42, 0.25}, 0.55)
				}
				continue
			}
			n := vec{}
			n[ax] = side
			light := amb.mul(float32(0.62 + 0.3*n[1]))
			if q := n.dot(ls); q > 0 {
				light = light.add(lit.mul(float32(q)))
			}
			col := rgb(tint.C)
			v.hdr[i] = col.by(light).add(col.mul(tint.Glow))
			v.depth[i] = float32(far)
		}
	}
}

// cast finds the first voxel of the shape along a ray.
func (s *Shape) cast(o, d vec) (c uint8, axis int, side, u float64) {
	size := [3]float64{float64(s.W), float64(s.H), float64(s.D)}
	u0, u1 := 0.0, far
	for i := range 3 {
		if math.Abs(d[i]) < 1e-9 {
			if o[i] < 0 || o[i] >= size[i] {
				return 0, 0, 0, 0
			}
			continue
		}
		a, b := -o[i]/d[i], (size[i]-o[i])/d[i]
		if a > b {
			a, b = b, a
		}
		if a > u0 {
			u0, axis = a, i
		}
		u1 = min(u1, b)
	}
	if u0 >= u1 {
		return 0, 0, 0, 0
	}
	var at, step [3]int
	var next, inc [3]float64
	for i := range 3 {
		at[i] = min(int(size[i])-1, max(0, int(o[i]+d[i]*(u0+1e-7))))
		next[i], inc[i] = far, far
		if d[i] > 1e-9 {
			step[i], next[i], inc[i] = 1, (float64(at[i]+1)-o[i])/d[i], 1/d[i]
		} else if d[i] < -1e-9 {
			step[i], next[i], inc[i] = -1, (float64(at[i])-o[i])/d[i], -1/d[i]
		}
	}
	u = u0
	for {
		if c = s.Vox[(at[1]*s.D+at[2])*s.W+at[0]]; c != 0 {
			return c, axis, -math.Copysign(1, d[axis]), u
		}
		axis = 0
		if next[1] < next[axis] {
			axis = 1
		}
		if next[2] < next[axis] {
			axis = 2
		}
		u = next[axis]
		if u >= u1 {
			return 0, 0, 0, 0
		}
		at[axis] += step[axis]
		if uint(at[axis]) >= uint(size[axis]) {
			return 0, 0, 0, 0
		}
		next[axis] += inc[axis]
	}
}

func (v *View) dots(s *Scene, e *eye) {
	for _, d := range s.Dots {
		x, y, u := e.project(vec{d.X, d.Y, d.Z})
		if u < e.near {
			continue
		}
		n := max(1, int(d.Size/u/e.scale+0.5))
		x0, y0 := int(x)-n/2, int(y)-n/2
		for py := max(0, y0); py < min(v.h, y0+n); py++ {
			for px := max(0, x0); px < min(v.w, x0+n); px++ {
				i := py*v.w + px
				if float32(u) > v.depth[i] {
					continue
				}
				if d.Add {
					v.hdr[i] = v.hdr[i].add(rgb(d.C))
				} else {
					v.hdr[i] = d.C
				}
			}
		}
	}
}

// gamma turns linear light into bytes, after a soft shoulder.
var gamma = func() (g [4096]uint8) {
	for i := range g {
		v := float64(i) / 4095 * 4
		v = v * (1 + v/9) / (1 + v*0.62) * 1.12 // bright things fade to white, slowly
		g[i] = uint8(min(255, 255*math.Pow(min(1, v), 1/2.2)+0.5))
	}
	return g
}()

func tone(v float32) uint8 {
	return gamma[int(max(0, min(4095, v*(4095.0/4))))]
}

// finish adds the glow round bright things and writes the picture.
func (v *View) finish(pix []byte) {
	w, h := v.w, v.h
	sw, sh := w/4+1, h/4+1
	a, b := v.small[0], v.small[1]
	rows(sh, func(y int) {
		for x := range sw {
			var c rgb
			for j := y * 4; j < min(h, y*4+4); j++ {
				for i := x * 4; i < min(w, x*4+4); i++ {
					p := v.hdr[j*w+i]
					if l := max(p[0], p[1], p[2]); l > 1.05 {
						c = c.add(p.mul((l - 1.05) / l))
					}
				}
			}
			a[y*sw+x] = c.mul(1.0 / 16)
		}
	})
	kernel := [5]float32{0.2, 0.17, 0.12, 0.07, 0.04}
	blur := func(dst, src []rgb, dx, dy int) {
		rows(sh, func(y int) {
			for x := range sw {
				c := src[y*sw+x].mul(kernel[0])
				for k := 1; k < 5; k++ {
					for _, q := range [2]int{-k, k} {
						i, j := min(sw-1, max(0, x+q*dx)), min(sh-1, max(0, y+q*dy))
						c = c.add(src[j*sw+i].mul(kernel[k]))
					}
				}
				dst[y*sw+x] = c
			}
		})
	}
	blur(b, a, 1, 0)
	blur(a, b, 0, 1)
	rows(h, func(y int) {
		fy := (float32(y)+0.5)/4 - 0.5
		j := max(0, int(fy))
		gy := max(0, fy-float32(j))
		j1 := min(sh-1, j+1)
		vy := (float32(y)/float32(h) - 0.5) * 2
		for x := range w {
			fx := (float32(x)+0.5)/4 - 0.5
			i := max(0, int(fx))
			gx := max(0, fx-float32(i))
			i1 := min(sw-1, i+1)
			g := a[j*sw+i].mix(a[j*sw+i1], gx).mix(a[j1*sw+i].mix(a[j1*sw+i1], gx), gy)
			vx := (float32(x)/float32(w) - 0.5) * 2
			c := v.hdr[y*w+x].add(g.mul(1.1)).mul(1 - 0.16*(vx*vx+vy*vy)*(vx*vx+vy*vy)*0.5)
			p := pix[(y*w+x)*4:]
			p[0], p[1], p[2], p[3] = tone(c[0]), tone(c[1]), tone(c[2]), 255
		}
	})
}
