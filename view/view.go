// Package view draws the island with the processor alone: one ray a pixel,
// through four dimensions, into a plain RGBA picture.
package view

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"leanyear/world"
)

// Camera looks at a point from a distance.
type Camera struct {
	X, Y, Z    float64
	Yaw, Pitch float64 // radians; at yaw 0 it looks north, and right is east
	Dist       float64
}

// zoom is half the picture's height at distance 1.
const zoom = 0.30

// Scene is what to draw.
type Scene struct {
	Cam Camera

	// The slice of the year: at (X, Z) it is T, and every voxel further to
	// the right of the picture is Lean steps later.
	X, Y, Z float64
	T, Lean float64

	Clock   float64 // seconds, for waves and such
	Cave    float64 // 0 to 1: how far the rock round the player is cut open
	Models  []Model
	Dots    []Dot
	Flash   [3]float32 // light of fireworks
	FlashAt [3]float64
}

// Model is a small thing made of small voxels.
type Model struct {
	Shape   *Shape
	X, Y, Z float64 // middle of its base
	Yaw     float64
	Scale   float64 // of its voxels
	Ghost   bool    // shows through what hides it
	Shadow  float64 // radius of the round shadow under it
	Glow    float32
}

// Dot is a speck: a petal, a snowflake, a spark.
type Dot struct {
	X, Y, Z float64
	C       [3]float32
	Size    float64 // in voxels
	Add     bool    // shines instead of covering
}

// View draws scenes. It keeps its buffers from picture to picture.
type View struct {
	W *world.World

	w, h  int
	hdr   []rgb
	depth []float32
	small [2][]rgb
	keep  []uint64
}

// New returns a view on w.
func New(w *world.World) *View { return &View{W: w} }

// rows runs f for every row on all processors.
func rows(h int, f func(y int)) {
	var next atomic.Int32
	var wg sync.WaitGroup
	for range min(h, runtime.GOMAXPROCS(0)) {
		wg.Go(func() {
			for {
				y0 := int(next.Add(4)) - 4
				if y0 >= h {
					return
				}
				for y := y0; y < min(h, y0+4); y++ {
					f(y)
				}
			}
		})
	}
	wg.Wait()
}

type eye struct {
	pos               vec
	right, up, ahead  vec
	w, h              float64
	scale, near, dist float64
	sx, sz, t0, lean  float64
}

func newEye(s *Scene, w, h int) eye {
	c := s.Cam
	sy, cy := math.Sincos(c.Yaw)
	sp, cp := math.Sincos(c.Pitch)
	e := eye{
		right: vec{cy, 0, sy},
		ahead: vec{sy * cp, -sp, -cy * cp},
		up:    vec{sy * sp, cp, -cy * sp},
		w:     float64(w), h: float64(h),
		scale: zoom * 2 / float64(h),
		near:  c.Dist * 0.5,
		dist:  c.Dist,
		sx:    s.X, sz: s.Z, t0: s.T, lean: s.Lean,
	}
	e.pos = vec{c.X, c.Y, c.Z}.along(e.ahead, -c.Dist)
	return e
}

// ray goes through a point of the picture. Its u is distance ahead, not
// length, so that depths compare across the picture.
func (e *eye) ray(px, py float64) ray {
	a, b := (px-e.w/2)*e.scale, (e.h/2-py)*e.scale
	d := e.ahead.along(e.right, a).along(e.up, b)
	return ray{
		o: e.pos, d: d,
		t0: e.t0 + e.lean*(e.right[0]*(e.pos[0]-e.sx)+e.right[2]*(e.pos[2]-e.sz)),
		dt: e.lean * a,
	}
}

// project is where a point shows, and how far ahead it is.
func (e *eye) project(p vec) (x, y, u float64) {
	q := p.along(e.pos, -1)
	u = q.dot(e.ahead)
	if u < 0.1 {
		return 0, 0, -1
	}
	return e.w/2 + q.dot(e.right)/u/e.scale, e.h/2 - q.dot(e.up)/u/e.scale, u
}

// When is the step of the year at column x of a picture w wide, as deep in
// it as the player stands.
func (s *Scene) When(x, w, h float64) float64 {
	return s.T + s.Lean*(x-w/2)*(zoom*2/h)*s.Cam.Dist
}

// Column is the reverse of When.
func (s *Scene) Column(t, w, h float64) float64 {
	return w/2 + (t-s.T)/s.Lean/(zoom*2/h)/s.Cam.Dist
}

// Project is where a point of the island shows in a w by h picture; ok is
// false behind the camera.
func (s *Scene) Project(x, y, z float64, w, h int) (px, py float64, ok bool) {
	e := newEye(s, w, h)
	px, py, u := e.project(vec{x, y, z})
	return px, py, u > 0
}

// TimeAt is the step of the year that shows at a place.
func (s *Scene) TimeAt(x, z float64) float64 {
	sy, cy := math.Sincos(s.Cam.Yaw)
	return s.T + s.Lean*(cy*(x-s.X)+sy*(z-s.Z))
}

// Draw paints the scene into pix, 4 bytes a pixel, w by h.
func (v *View) Draw(s *Scene, pix []byte, w, h int) {
	if v.w != w || v.h != h {
		v.w, v.h = w, h
		v.hdr = make([]rgb, w*h)
		v.depth = make([]float32, w*h)
		n := (w/4 + 1) * (h/4 + 1)
		v.small = [2][]rgb{make([]rgb, n), make([]rgb, n)}
	}
	e := newEye(s, w, h)
	keep := v.cave(s, &e)
	rows(h, func(y int) {
		for x := range w {
			r := e.ray(float64(x)+0.5, float64(y)+0.5)
			c, u := v.look(s, &e, &r, keep)
			v.hdr[y*w+x], v.depth[y*w+x] = c, float32(u)
		}
	})
	for i := range s.Models {
		v.model(s, &e, &s.Models[i])
	}
	v.dots(s, &e)
	v.finish(pix)
}

// cave opens the rock round the player, so that inside the mountain there
// is something to see.
func (v *View) cave(s *Scene, e *eye) []uint64 {
	if s.Cave <= 0.01 {
		return nil
	}
	if v.keep == nil {
		v.keep = make([]uint64, world.WX*world.WZ)
	}
	for i := range v.keep {
		v.keep[i] = ^uint64(0)
	}
	r := 15 * s.Cave
	fx, fz := math.Sin(s.Cam.Yaw), -math.Cos(s.Cam.Yaw)
	for z := max(0, int(s.Z-r-30)); z < min(world.WZ, int(s.Z+r+31)); z++ {
		for x := max(0, int(s.X-r-30)); x < min(world.WX, int(s.X+r+31)); x++ {
			dx, dz := float64(x)+0.5-s.X, float64(z)+0.5-s.Z
			side, ahead := dx*math.Cos(s.Cam.Yaw)+dz*math.Sin(s.Cam.Yaw), dx*fx+dz*fz
			// a round hole, drawn out towards the camera
			if ahead < 0 {
				ahead *= 0.4
			}
			if side*side+ahead*ahead > r*r || float64(v.W.Ground[z][x]) < s.Y+3 {
				continue
			}
			lid := s.Y + 4
			if ahead < -0.6 {
				lid = s.Y + 1
			}
			v.keep[z*world.WX+x] = 1<<uint(max(0, min(63, int(lid)))) - 1
		}
	}
	return v.keep
}

// look is the colour along a ray, and how far it went.
func (v *View) look(s *Scene, e *eye, r *ray, keep []uint64) (rgb, float64) {
	near := e.near
	if r.d[1] < 0 { // never begin below the sea
		near = min(near, max(0, (world.Sea+1-r.o[1])/r.d[1]))
	}
	h := v.trace(r, near, far, keep)
	// the sea
	if r.d[1] < 0 && r.o[1] > world.Sea {
		u := (world.Sea - r.o[1]) / r.d[1]
		if u < h.u-1e-3 {
			if t := r.t(u); t >= 0 && t < world.T {
				return v.water(s, e, r, u, t, &h, keep), u
			} else if r.dt != 0 {
				// over the edge of the year: the sea seen from its side
				edge := 0.0
				if t >= world.T {
					edge = world.T
				}
				w := (edge - r.t0) / r.dt
				if w > u && w < h.u {
					if y := r.o[1] + r.d[1]*w; y > 0 {
						f := float32(y / world.Sea)
						c := deep.at(edge).mix(shallow.at(edge), f*f*0.6).mul(0.55 + 0.6*f)
						return c, w
					}
				}
			}
		}
	}
	if h.face == none {
		return v.sky(s, r, e), far
	}
	return v.fog(v.shade(s, e, r, &h, keep), r, h.u, e), h.u
}

func (v *View) fog(c rgb, r *ray, u float64, e *eye) rgb {
	f := float32(1 - math.Exp(-max(0, u/e.dist-1.5)*0.45))
	return c.mix(horizon.at(r.t(u)), f)
}

func (v *View) sky(s *Scene, r *ray, e *eye) rgb {
	t := r.t(s.Cam.Dist * 1.6)
	l := math.Sqrt(r.d.dot(r.d))
	up := r.d[1] / l
	spots := stars(r.d.mul(1 / l))
	// outside the year there is nothing but stars
	void := hex(0x0b0d22).mix(hex(0x1c1a44), float32(min(1, max(0, up+1)))).add(rgb{0.5, 0.55, 0.8}.mul(spots))
	in := 1.0
	if s.Lean != 0 {
		// the sky of a leaning year thins out at its edges
		in = min(1, max(0, t/14), max(0, (world.T-t)/14)) * min(1, max(0, up*11))
		in += (1 - in) * max(0, 1-math.Abs(s.Lean)*4)
		if t < 0 || t >= world.T {
			in = 0
		}
	}
	if up < -0.02 {
		in = 0
	}
	if in <= 0 {
		return void
	}
	c := horizon.at(t).mix(zenith.at(t), float32(math.Sqrt(max(0, min(1, up*1.8)))))
	if n := shine(world.Glass, t) / 1.7; n > 0.3 {
		c = c.add(rgb{0.7, 0.75, 1}.mul(spots * n))
	}
	return void.mix(c, float32(smooth(in)))
}

func smooth(v float64) float64 { return v * v * (3 - 2*v) }

func stars(d vec) float32 {
	const n = 130
	a, b := math.Atan2(d[0], d[2])*n/2, d[1]*n*0.8
	x, y := int(math.Floor(a)), int(math.Floor(b))
	h := world.Chance(x, y, 5, 77)
	if h < 0.965 {
		return 0
	}
	if math.Hypot(a-float64(x)-0.5, b-float64(y)-0.5) > 0.32 {
		return 0
	}
	return float32((h - 0.965) * 28)
}

// waves is a slow pattern on the water, -1 to 1.
func waves(x, z, clock float64) float64 {
	x, z = math.Floor(x*2)/2, math.Floor(z*2)/2
	return 0.4*math.Sin(x*0.55+z*0.2+clock*1.1) + 0.35*math.Sin(x*-0.31+z*0.72+clock*0.9) + 0.25*math.Sin(x*1.3-z*1.1+clock*1.7)
}

func (v *View) water(s *Scene, e *eye, r *ray, u, t float64, h *hit, keep []uint64) rgb {
	p := r.o.along(r.d, u)
	w := waves(p[0], p[2], s.Clock)
	thick := 9.0
	if h.face != none && h.face != inside {
		thick = min(9, world.Sea-(r.o[1]+r.d[1]*h.u))
	}
	f := float32(math.Exp(-thick * 0.42))
	c := deep.at(t).mix(shallow.at(t), f)
	if h.face != none && thick < 5 {
		b := v.shade(s, e, r, h, keep)
		c = c.mix(b.by(shallow.at(t)).mul(1.3), f*0.75)
	}
	// foam along the shore
	if thick < 1.3+0.7*w {
		c = c.mix(skyLight.at(t).add(sunLight.at(t).mul(0.25)), 0.5)
	}
	sun := sunDirs[min(world.T, int(t))]
	bright := float32(1)
	if math.Abs(p[0]-world.WX/2) < world.WX/2 && math.Abs(p[2]-world.WZ/2) < world.WZ/2 &&
		v.blocked(vec{p[0], world.Sea + 0.01, p[2]}, sun, int(t), keep) {
		bright = 0.62
	}
	c = c.mul(bright)

	// the mirror image: the same ray with its height turned over
	l := math.Sqrt(r.d.dot(r.d))
	m := ray{o: p, d: vec{r.d[0], -r.d[1], r.d[2]}, t0: t, dt: r.dt}
	m.o[1] = world.Sea + 0.001
	m.d[0] += w * 0.05
	m.d[2] += w * 0.03
	graze := 1 + r.d[1]/l // 0 straight down
	k := float32(0.10 + 0.75*graze*graze*graze)
	var mc rgb
	if mh := v.trace(&m, 0, 60, nil); mh.face != none {
		mc = v.quick(&m, &mh)
	} else {
		up := -r.d[1] / l
		mc = horizon.at(t).mix(zenith.at(t), float32(math.Sqrt(up)))
	}
	c = c.mix(mc, k)

	// glitter: now one spot, now another
	fine := 1.5 * min(1, 85/e.dist)
	gx, gz := int(math.Floor(p[0]*fine)), int(math.Floor(p[2]*fine))
	k1 := world.Chance(gx, gz, 1, 55)
	if g := math.Sin(s.Clock*(0.6+k1)+world.Chance(gx, gz, 2, 55)*40) - 0.965; g > 0 {
		c = c.add(sunLight.at(t).mul(float32(g) * 13 * bright))
	}
	c = c.mul(1 + 0.07*float32(w))
	if g := v.W.Glow(p[0], world.Sea+1, p[2], t); g > 0 {
		c = c.add(lampColor.mul(float32(g) * 0.12 * (1 + float32(w))))
	}
	c = c.add(v.flash(s, p, vec{0, 1, 0}).by(rgb{0.4, 0.5, 0.6}))
	return v.fog(c, r, u, e)
}

func (v *View) flash(s *Scene, p, n vec) rgb {
	if s.Flash == [3]float32{} {
		return rgb{}
	}
	d := vec(s.FlashAt).along(p, -1)
	q := d.dot(d)
	k := max(0, d.dot(n)) / math.Sqrt(q) / (1 + q/900)
	return rgb(s.Flash).mul(float32(k))
}

// base is a voxel's own colour, and the light it gives.
func (v *View) base(h *hit, m world.Mat, t float64) (rgb, float32) {
	c := paint[m].at(t)
	k := world.Chance(h.x, h.y, h.z, 3)
	if m == world.Flower {
		c = flowers[int(k*4)&3]
	}
	return c.mul(float32(0.92 + 0.16*k)), shine(m, t)
}

// quick is a cheap colour for mirror images.
func (v *View) quick(r *ray, h *hit) rgb {
	t := r.t(h.u)
	c, own := v.base(h, v.W.At(h.x, h.y, h.z, h.t), t)
	k := float32(0.55)
	if h.face == top {
		k = 0.9
	}
	return c.by(skyLight.at(t).mul(0.8).add(sunLight.at(t).mul(k * 0.45))).add(c.mul(own))
}

func (v *View) shade(s *Scene, e *eye, r *ray, h *hit, keep []uint64) rgb {
	p := r.o.along(r.d, h.u)
	t := min(world.T-0.01, max(0, r.t(h.u)))
	m := v.W.At(h.x, h.y, h.z, h.t)
	c, own := v.base(h, m, t)

	var n vec
	open := float32(1)
	switch h.face {
	case xFace:
		n[0] = -math.Copysign(1, r.d[0])
		open = v.corners(h, 0, int(n[0]), p[1], p[2])
	case zFace:
		n[2] = -math.Copysign(1, r.d[2])
		open = v.corners(h, 2, int(n[2]), p[0], p[1])
	case top:
		n[1] = 1
		open = v.corners(h, 1, 1, p[0], p[2])
	case bottom:
		n[1] = -1
	case tFace:
		n = e.right.mul(-math.Copysign(1, r.dt/orOne(s.Lean)))
	default:
		// cut by the lens itself
		return c.by(skyLight.at(t)).mul(0.35)
	}
	if keep != nil && h.face == top && h.y < 63 && v.W.Mask[world.Spot(h.x, h.z, h.t)]>>(uint(h.y)+1)&1 != 0 {
		// the cut through the rock
		return c.by(skyLight.at(t).add(rgb{0.05, 0.05, 0.06})).mul(0.35).add(c.mul(own))
	}

	i := min(world.T, int(t))
	sun := vec(sunDirs[i])
	light := earthLight.at(t).mix(skyLight.at(t), float32(n[1]*0.5+0.5)).mul(open)
	if k := n.dot(sun); k > 0 {
		q := p.along(n, 0.02)
		if !v.blocked(q, sun, h.t, keep) {
			light = light.add(sunLight.at(t).mul(float32(k)))
		}
	}
	if g := v.W.Glow(p[0]+n[0]*1.5, p[1]+n[1]*1.5, p[2]+n[2]*1.5, t); g > 0 {
		light = light.add(lampColor.mul(float32(g) * open))
	}
	light = light.add(v.flash(s, p, n))
	if h.face == top {
		for i := range s.Models {
			if o := &s.Models[i]; o.Shadow > 0 && p[1] < o.Y+0.3 {
				d := math.Hypot(p[0]-o.X, p[2]-o.Z)
				if d < o.Shadow {
					light = light.mul(0.45)
				} else if o.Glow > 0 && d < 5 {
					g := float32(1 - d/5)
					light = light.add(hex(0xffc860).mul(o.Glow * g * g))
				}
			}
		}
	}
	return c.by(light).add(c.mul(own))
}

func orOne(v float64) float64 {
	if v == 0 {
		return 1
	}
	return v
}

// corners darkens a face where other voxels crowd it. axis is that of the
// face, s its side, a and b the place on it along the other two axes in
// their order (x, y, z).
func (v *View) corners(h *hit, axis, s int, a, b float64) float32 {
	at := [3]int{h.x, h.y, h.z}
	at[axis] += s
	i, j := (axis+1)%3, (axis+2)%3
	if i > j {
		i, j = j, i
	}
	fa, fb := float32(a-math.Floor(a)), float32(b-math.Floor(b))
	full := func(da, db int) float32 {
		q := at
		q[i] += da
		q[j] += db
		if !world.In(q[0], q[2], h.t) || uint(q[1]) >= world.H {
			return 0
		}
		return float32(v.W.Mask[world.Spot(q[0], q[2], h.t)] >> uint(q[1]) & 1)
	}
	l, r, d, u := full(-1, 0), full(1, 0), full(0, -1), full(0, 1)
	corner := func(a, b float32, da, db int) float32 {
		if a+b == 2 {
			return 3
		}
		return a + b + full(da, db)
	}
	lo := corner(l, d, -1, -1)*(1-fa) + corner(r, d, 1, -1)*fa
	hi := corner(l, u, -1, 1)*(1-fa) + corner(r, u, 1, 1)*fa
	return 1 - 0.2*(lo*(1-fb)+hi*fb)
}
