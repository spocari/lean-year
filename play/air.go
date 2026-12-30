package play

import (
	"math"

	"leanyear/view"
	"leanyear/world"
)

// weather is what is in the air: petals, pollen, leaves, snow. Each speck
// goes by the date of the place where it is.
func (g *Game) weather(s *view.Scene) {
	const n, high = 420, 34.0
	wide := 44 + s.Cam.Dist*0.55
	for i := range n {
		f := func(k int) float64 { return world.Chance(i, k, 3, 91) }
		x0, y0, z0 := f(0)*wide, f(1)*high, f(2)*wide
		c, sway := g.clock, math.Sin(g.clock*(0.7+f(3))+f(4)*9)
		fall := 2.2 + 1.5*f(5)
		x := wrap(x0+c*1.3-s.Cam.X, wide) + s.Cam.X
		z := wrap(z0+c*0.5-s.Cam.Z, wide) + s.Cam.Z
		y := world.Sea + wrap(y0-c*fall, high) + high/2
		t := s.TimeAt(x, z)
		if t < 0 || t >= world.T || y < float64(g.floor(x, z, t)) {
			continue
		}
		d := view.Dot{X: x + sway, Y: y, Z: z + sway*0.6, Size: 0.3}
		switch {
		case t < 36 && f(6) < 0.45-t*0.008:
			d.C = [3]float32{1.0, 0.52, 0.68}
		case t > 92 && t < 124 && f(6) < 0.3:
			d.C = [3]float32{0.9, 0.3 + 0.3*float32(f(7)), 0.06}
		case t > 120 && f(6) < (t-116)*0.05:
			d.C = [3]float32{0.75, 0.82, 1.0}
		case t > 40 && t < 95 && f(6) < 0.05:
			// pollen, drifting up
			d.Y = world.Sea + 3 + wrap(y0+c*0.5, 12) + 6
			d.C, d.Size, d.Add = [3]float32{0.5, 0.45, 0.2}, 0.2, true
		default:
			continue
		}
		s.Dots = append(s.Dots, d)
	}
	for _, p := range g.sparks {
		k := float32(min(1, p.life*1.6))
		s.Dots = append(s.Dots, view.Dot{
			X: p.p[0], Y: p.p[1], Z: p.p[2], Size: p.size, Add: true,
			C: [3]float32{p.c[0] * k, p.c[1] * k, p.c[2] * k},
		})
	}
	for _, r := range g.rockets {
		s.Dots = append(s.Dots, view.Dot{X: r.p[0], Y: r.p[1], Z: r.p[2], Size: 0.5, Add: true, C: [3]float32{2, 1.5, 0.8}})
	}
}

func (g *Game) floor(x, z, t float64) int {
	ix, iz := int(x), int(z)
	if !world.In(ix, iz, int(t)) {
		return world.Sea
	}
	return max(world.Sea, g.W.Floor(ix, world.H, iz, int(t)))
}

// wrap puts v into -size/2 to size/2.
func wrap(v, size float64) float64 { return v - size*math.Round(v/size) }

type spark struct {
	p, v [3]float64
	c    [3]float32
	life float64
	size float64
	hang bool // falls slowly, as fireworks do
}

type rocket struct {
	p, v [3]float64
	fuse float64
}

var bursts = [][3]float32{{2, 0.35, 0.3}, {0.4, 1.7, 0.5}, {0.45, 0.8, 2.4}, {2, 1.4, 0.3}, {1.6, 0.5, 2}, {1.8, 1.8, 1.9}}

func (g *Game) fireworks(dt float64) {
	for i := range g.flash {
		g.flash[i] *= float32(math.Exp(-5 * dt))
		if g.flash[i] < 0.01 {
			g.flash[i] = 0
		}
	}
	// they belong to the last night, once the year is whole
	if g.Whole && g.T > world.T-3 && (g.Mode == Walking || g.finale > sweep+1.2) && g.rand() < 2.6*dt {
		a := g.rand() * 2 * math.Pi
		g.rockets = append(g.rockets, rocket{
			p:    [3]float64{76 + 34*math.Cos(a), world.Sea + 4, 74 + 30*math.Sin(a)},
			v:    [3]float64{6 * (g.rand() - 0.5), 40 + 12*g.rand(), 6 * (g.rand() - 0.5)},
			fuse: 1.15 + 0.4*g.rand(),
		})
		g.emit(Rocket, 0)
	}
	live := g.rockets[:0]
	for _, r := range g.rockets {
		for i := range r.p {
			r.p[i] += r.v[i] * dt
		}
		r.v[1] -= 9 * dt
		if r.fuse -= dt; r.fuse > 0 {
			if g.rand() < 0.5 {
				g.sparks = append(g.sparks, spark{p: r.p, v: [3]float64{0, -2, 0}, c: [3]float32{1.2, 0.7, 0.3}, life: 0.35, size: 0.3})
			}
			live = append(live, r)
			continue
		}
		c := bursts[int(g.rand()*float64(len(bursts)))]
		c2 := bursts[int(g.rand()*float64(len(bursts)))]
		pow := 20 + 14*g.rand()
		ring := g.rand() < 0.3
		for i := range 150 {
			y := 1 - 2*(float64(i)+0.5)/150
			if ring {
				y = 0.12 * (g.rand() - 0.5)
			}
			a, q := float64(i)*2.39996, math.Sqrt(1-y*y)
			k := pow * (0.9 + 0.2*g.rand())
			col := c
			if i%3 == 0 {
				col = c2
			}
			g.sparks = append(g.sparks, spark{
				p: r.p, v: [3]float64{math.Cos(a) * q * k, y * k, math.Sin(a) * q * k},
				c: col, life: 1.2 + 0.9*g.rand(), size: 0.62, hang: true,
			})
		}
		g.flash = [3]float32{c[0] * 1.5, c[1] * 1.5, c[2] * 1.5}
		g.flashAt = r.p
		g.emit(Burst, 0)
	}
	g.rockets = live
	keep := g.sparks[:0]
	for _, p := range g.sparks {
		pull, drag := 18.0, 0.5
		if p.hang {
			pull, drag = 4, 1.9
		}
		p.v[1] -= pull * dt
		for i := range p.p {
			p.v[i] *= math.Exp(-drag * dt)
			p.p[i] += p.v[i] * dt
		}
		if p.life -= dt; p.life > 0 {
			keep = append(keep, p)
		}
	}
	g.sparks = keep
}

// The finale plays the whole year through, then midnight strikes.
const (
	sweep    = 32.0 // seconds for the year
	midnight = 16.0 // and for its last night
)

func (g *Game) end(in Input, dt float64) {
	if g.finale == 0 {
		g.wantLean = 1.1
	}
	was := g.finale
	g.finale += dt
	const wait = 1.6
	before := g.T
	switch f := (g.finale - wait) / (sweep - wait); {
	case f < 0:
		g.T += (0.5 - g.T) * (1 - math.Exp(-4*dt))
		if g.finale+dt >= wait {
			g.T = 0.1
		}
		before = g.T
	case f < 1:
		g.T = max(g.T, f*(world.T-0.5))
	default:
		g.T = world.T - 0.5
		g.wantLean = 0
	}
	if was < sweep+1 && g.finale >= sweep+1 {
		g.emit(Midnight, 0)
	}
	g.yaw = math.Remainder(g.yaw+dt*0.05, 2*math.Pi)
	g.pitch += (0.42 - 0.14*smooth((g.finale-sweep)/3) - g.pitch) * (1 - math.Exp(-1.5*dt))
	g.Lean += (g.wantLean - g.Lean) * (1 - math.Exp(-1.8*dt))
	g.ticks(before)
	if g.finale > sweep+midnight || in.Start && g.finale > sweep+5 {
		// back on top of the tower, on the last night
		g.Mode = Walking
		g.X, g.Z, g.T = 76.5, 70.5, world.T-0.5
		g.Y = float64(g.W.Floor(76, world.H, 70, world.T-1))
		g.drawY, g.fall, g.grounded = g.Y, 0, true
		g.Lean, g.wantLean = 0, 0
		g.pitch = 0.5
		g.lesson = len(lessons)
		g.say("Z X: wind time. N: another year")
	}
}
