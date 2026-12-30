// Package play is the game without a window: who walks where and when.
package play

import (
	"math"

	"leanyear/view"
	"leanyear/world"
)

// TPS is how often Step is called a second.
const TPS = 60

const (
	speed   = 8.5 // voxels a second
	half    = 0.6 // of the walker's width
	tall    = 2.6
	MaxLean = 2.0 // steps of the year per voxel
	edge    = 0.05
)

// Input is what the player asks for in one step.
type Input struct {
	Right, Ahead  float64 // -1 to 1, as seen
	Lean          float64 // notches of the wheel
	Level         bool
	Turn, Tilt    float64 // of the camera, radians
	Zoom          float64
	Hints, Start  bool
	Hide          bool
	Wind          float64 // through time, once the year is whole
	NewYear, Home bool
}

// Event is something to hear.
type Event struct {
	Kind Kind
	N    int
	At   float64 // step of the year
}

// Kind of an event.
type Kind int

// What can be heard.
const (
	Tick     Kind = iota // a step of the year went by: N is which
	Found                // hour N
	Footfall             // N is the material
	Level
	Rocket
	Burst
	Midnight
)

// Mode is what the game is doing.
type Mode int

// The modes.
const (
	Title Mode = iota
	Walking
	Finale
)

// Game is one island and who walks on it.
type Game struct {
	W    *world.World
	Seed int
	Mode Mode

	X, Y, Z, T float64 // where the walker stands, and when
	Lean       float64
	wantLean   float64
	fall       float64
	grounded   bool
	face       float64 // which way the walker looks
	stride     float64
	drawY      float64

	Got    [13]bool // hours found, by number
	Whole  bool     // all twelve found, once
	Events []Event  // of the last step

	yaw, pitch, dist float64
	wantDist         float64
	cam              [3]float64
	cave             float64
	clock            float64
	lesson           int
	lessonAge        float64
	walked, shifted  float64
	hints, hide      bool
	toast            string
	toastAge         float64
	finale           float64
	sparks           []spark
	rockets          []rocket
	flash            [3]float32
	flashAt          [3]float64
	rnd              uint32
}

// New starts a year. The seed changes how the island looks.
func New(seed int) *Game { return On(world.New(seed), seed) }

// On starts a year on an island made before with the same seed.
func On(w *world.World, seed int) *Game {
	g := &Game{Seed: seed, W: w, rnd: uint32(seed)*7919 + 1}
	g.home()
	g.wantDist = 78
	g.dist = 170
	g.pitch = 0.6
	g.yaw = -0.35
	g.cam = [3]float64{84, 16, 74}
	return g
}

func (g *Game) home() {
	g.X, g.Z, g.T = 78.5, 80.5, 60.5
	g.Y = float64(g.W.Floor(78, world.H, 80, 60))
	g.drawY, g.fall, g.grounded = g.Y, 0, true
	g.wantLean = 0
	g.face = math.Pi
}

func (g *Game) emit(k Kind, n int) { g.Events = append(g.Events, Event{k, n, g.T}) }

// Count is how many hours are found.
func (g *Game) Count() (n int) {
	for _, v := range g.Got {
		if v {
			n++
		}
	}
	return n
}

// Step moves the game on by 1/TPS second.
func (g *Game) Step(in Input) {
	const dt = 1.0 / TPS
	g.Events = g.Events[:0]
	g.clock += dt
	g.toastAge += dt
	g.lessonAge += dt
	if in.Hide {
		g.hide = !g.hide
	}
	switch g.Mode {
	case Title:
		g.Lean = 0.95 * math.Sin(g.clock*0.6+0.25)
		g.yaw = -0.35 + 0.1*math.Sin(g.clock*0.2)
		if in.Start {
			g.Mode = Walking
			g.wantLean = 0
			g.lessonAge = 0
			g.pitch, g.yaw = 0.6, -0.12
		}
	case Walking:
		g.walk(in, dt)
		g.look(in, dt)
		g.gather()
		g.teach(in)
		if in.NewYear && g.Whole {
			g.Seed++
			g.W = world.New(g.Seed)
			g.Got, g.Whole = [13]bool{}, false
			g.sparks, g.rockets = nil, nil
			g.home()
			g.say("Another year")
		}
	case Finale:
		g.end(in, dt)
	}
	g.camera(dt)
	g.fireworks(dt)
}

func (g *Game) say(s string) { g.toast, g.toastAge = s, 0 }

func (g *Game) look(in Input, dt float64) {
	g.yaw = math.Remainder(g.yaw+in.Turn, 2*math.Pi)
	g.pitch = min(1.35, max(0.28, g.pitch+in.Tilt))
	g.wantDist = min(190, max(34, g.wantDist*math.Exp(in.Zoom)))
	g.wantLean = min(MaxLean, max(-MaxLean, g.wantLean+in.Lean*0.25))
	if in.Lean == 0 {
		// comes to rest on a notch
		n := math.Round(g.wantLean*4) / 4
		g.wantLean += min(0.01, max(-0.01, n-g.wantLean))
	}
	if in.Level && g.wantLean != 0 {
		g.wantLean = 0
		g.emit(Level, 0)
	}
	g.Lean += (g.wantLean - g.Lean) * (1 - math.Exp(-9*dt))
	if math.Abs(g.Lean-g.wantLean) < 0.004 {
		g.Lean = g.wantLean
	}
	if in.Hints {
		g.hints = !g.hints
	}
	if in.Home {
		g.home()
	}
}

func (g *Game) walk(in Input, dt float64) {
	r, a := in.Right, in.Ahead
	if l := math.Hypot(r, a); l > 1 {
		r, a = r/l, a/l
	}
	before := g.T
	sy, cy := math.Sincos(g.yaw)
	dx, dz := (cy*r+sy*a)*speed*dt, (sy*r-cy*a)*speed*dt
	if dx != 0 || dz != 0 {
		// along x and z in turn, so that walls are slid along. Each part
		// takes its own share of time with it.
		ox, oz := g.X, g.Z
		g.try(dx, 0, g.Lean*cy*dx)
		g.try(0, dz, g.Lean*sy*dz)
		d := math.Hypot(g.X-ox, g.Z-oz)
		g.walked += d
		s := g.stride + d
		if math.Floor(s/2.2) != math.Floor(g.stride/2.2) && g.grounded {
			t := int(g.T)
			g.emit(Footfall, int(g.W.At(int(g.X), int(g.Y+0.1)-1, int(g.Z), t)))
		}
		g.stride = s
		want := math.Atan2(dx, -dz)
		g.face += math.Remainder(want-g.face, 2*math.Pi) * (1 - math.Exp(-14*dt))
	} else {
		g.stride = math.Floor(g.stride/2.2) * 2.2
	}
	if in.Wind != 0 && g.Whole {
		g.try(0, 0, in.Wind*14*dt)
	}
	g.drop(dt)
	g.shifted += math.Abs(g.T - before)
	g.ticks(before)
}

// ticks tells of every step of the year that went by since before.
func (g *Game) ticks(before float64) {
	a, b := int(math.Floor(before)), int(math.Floor(g.T))
	for ; a < b; a++ {
		g.emit(Tick, a+1)
	}
	for ; a > b; a-- {
		g.emit(Tick, a)
	}
}

// try moves the walker if there is room, up a step of one voxel if need be.
func (g *Game) try(dx, dz, dt float64) {
	x, z, t := g.X+dx, g.Z+dz, g.T+dt
	if t < edge || t > world.T-edge {
		return
	}
	y := g.Y
	if g.hits(x, y, z, t) {
		up := math.Floor(y+0.001) + 1
		if !g.grounded || g.hits(x, up, z, t) || g.hits(g.X, up, g.Z, g.T) && g.hits(g.X, up-0.3, g.Z, g.T) {
			return
		}
		y = up
	}
	if g.deep(x, y, z, t) {
		return
	}
	g.X, g.Y, g.Z, g.T = x, y, z, t
}

// hits says whether the walker's body would be in something. A body is all
// at one moment, however much the year leans.
func (g *Game) hits(x, y, z, t float64) bool {
	it := int(math.Floor(t))
	for iz := int(math.Floor(z - half)); iz <= int(math.Floor(z+half)); iz++ {
		for ix := int(math.Floor(x - half)); ix <= int(math.Floor(x+half)); ix++ {
			for iy := int(math.Floor(y + 0.001)); iy <= int(math.Floor(y+tall)); iy++ {
				if g.W.Solid(ix, iy, iz, it) {
					return true
				}
			}
		}
	}
	return false
}

// deep says whether the walker would be over water too deep to stand in.
func (g *Game) deep(x, y, z, t float64) bool {
	ix, iz, it := int(math.Floor(x)), int(math.Floor(z)), int(math.Floor(t))
	f := g.W.Floor(ix, int(y+1.01), iz, it)
	if f < world.Sea-1 {
		// a foot on an edge still carries, so a gap of one voxel is no gap
		for _, d := range [4][2]float64{{-half, -half}, {half, -half}, {-half, half}, {half, half}} {
			if g.W.Floor(int(x+d[0]), int(y+1.01), int(z+d[1]), it) >= world.Sea-1 {
				return false
			}
		}
		return true
	}
	return g.W.At(ix, f+1, iz, it) == world.Pond
}

func (g *Game) drop(dt float64) {
	if g.hits(g.X, g.Y-0.02, g.Z, g.T) {
		g.grounded, g.fall = true, 0
	} else if d := math.Floor(g.Y - 0.01); g.grounded && !g.hits(g.X, d, g.Z, g.T) && g.hits(g.X, d-0.02, g.Z, g.T) {
		g.Y = d // down a step
	} else {
		g.grounded = false
		g.fall = min(40, g.fall+45*dt)
		y := g.Y - g.fall*dt
		if g.hits(g.X, y, g.Z, g.T) {
			y = math.Floor(y) + 1
			g.grounded, g.fall = true, 0
		}
		g.Y = max(1, y)
	}
	g.drawY += (g.Y - g.drawY) * (1 - math.Exp(-16*dt))
}

func (g *Game) gather() {
	for _, h := range g.W.Hours {
		if g.Got[h.N] || g.T < h.T0 || g.T >= h.T1 || math.Hypot(g.X-h.X, g.Z-h.Z) > 1.9 || math.Abs(g.Y-h.Y) > 2.2 {
			continue
		}
		g.Got[h.N] = true
		g.emit(Found, h.N)
		for range 60 {
			a, b := g.rand()*2*math.Pi, g.rand()
			g.sparks = append(g.sparks, spark{
				p: [3]float64{h.X, h.Y + 1.5, h.Z}, v: [3]float64{math.Cos(a) * 7 * b, 5 + 9*g.rand(), math.Sin(a) * 7 * b},
				c: [3]float32{1.6, 1.0, 0.25}, life: 0.7 + 0.7*g.rand(), size: 0.22,
			})
		}
		if n := g.Count(); n == 12 {
			g.Whole, g.Mode, g.finale = true, Finale, 0
			g.hints = false
			g.say("The year is whole")
		} else {
			g.say(Roman(h.N) + " o'clock")
		}
	}
}

// Lessons, one at a time, each until it was done.
var lessons = []string{
	"W A S D: walk",
	"Mouse wheel, or Q E: lean the year",
	"Walk right: later. Walk left: earlier",
	"Space: level the year",
	"12 hours are lost in this year. Tab: hints",
}

func (g *Game) teach(in Input) {
	done := false
	switch g.lesson {
	case 0:
		done = g.walked > 5
	case 1:
		done = math.Abs(g.wantLean) >= 0.75
	case 2:
		done = g.shifted > 14
	case 3:
		done = in.Level || g.wantLean == 0
	case 4:
		done = g.lessonAge > 9 || g.hints
	}
	if done {
		g.lesson++
		g.lessonAge, g.shifted = 0, 0
	}
}

// covered says whether there is rock overhead.
func (g *Game) covered() bool {
	t, n := int(g.T), 0
	for _, d := range [5][2]int{{0, 0}, {2, 0}, {-2, 0}, {0, 2}, {0, -2}} {
		for y := int(g.Y) + 3; y < int(g.Y)+14; y++ {
			switch g.W.At(int(g.X)+d[0], y, int(g.Z)+d[1], t) {
			case world.Stone, world.Rock, world.Ore, world.Dirt, world.Rubble:
				n++
			default:
				continue
			}
			break
		}
	}
	return n >= 3
}

func (g *Game) camera(dt float64) {
	k := 1 - math.Exp(-7*dt)
	want, dist := [3]float64{g.X, g.drawY + 1.5, g.Z}, g.wantDist
	switch g.Mode {
	case Title:
		want, dist, k = [3]float64{84, 16, 74}, 165, 1-math.Exp(-2*dt)
	case Finale:
		want, dist, k = [3]float64{80, 22 + 16*smooth((g.finale-sweep)/3), 72}, 165+25*smooth((g.finale-sweep)/3), 1-math.Exp(-1.6*dt)
	}
	for i := range g.cam {
		g.cam[i] += (want[i] - g.cam[i]) * k
	}
	g.dist += (dist - g.dist) * (1 - math.Exp(-2.6*dt))
	c := 0.0
	if g.Mode == Walking && g.covered() {
		c = 1
	}
	g.cave += (c - g.cave) * (1 - math.Exp(-6*dt))
}

// Scene is what there is to see.
func (g *Game) Scene() *view.Scene {
	s := &view.Scene{
		Cam: view.Camera{X: g.cam[0], Y: g.cam[1], Z: g.cam[2], Yaw: g.yaw, Pitch: g.pitch, Dist: g.dist},
		X:   g.X, Y: g.drawY, Z: g.Z, T: g.T, Lean: g.Lean,
		Clock: g.clock, Cave: g.cave, Flash: g.flash, FlashAt: g.flashAt,
	}
	if g.Mode != Walking {
		// the year leans about the middle of the picture
		s.X, s.Z = g.cam[0], g.cam[2]
	}
	if g.Mode == Walking {
		s.Models = append(s.Models, view.Model{
			Shape: walker(g.stride), X: g.X, Y: g.drawY, Z: g.Z, Yaw: g.face, Scale: 0.18, Ghost: true, Shadow: 0.85, Glow: 0.35,
		})
	}
	for _, h := range g.W.Hours {
		if g.Got[h.N] {
			continue
		}
		if t := s.TimeAt(h.X, h.Z); t < h.T0 || t >= h.T1 {
			continue
		}
		s.Models = append(s.Models, view.Model{
			Shape: dials[h.N], X: h.X, Y: h.Y + 0.7 + 0.25*math.Sin(g.clock*2+float64(h.N)), Z: h.Z,
			Yaw: math.Pi + g.yaw + 0.7*math.Sin(g.clock*1.3+float64(h.N)), Scale: 0.21, Shadow: 0.6, Glow: 0.9,
		})
	}
	g.weather(s)
	return s
}

func (g *Game) rand() float64 {
	g.rnd ^= g.rnd << 13
	g.rnd ^= g.rnd >> 17
	g.rnd ^= g.rnd << 5
	return float64(g.rnd) / (1 << 32)
}

// Place puts the walker and the camera somewhere, for pictures and tests.
// With y below 0 it is on top of whatever is there.
func (g *Game) Place(x, y, z, t, lean, yaw, pitch, dist float64) {
	if y < 0 {
		y = float64(g.W.Floor(int(x), world.H, int(z), int(t)))
	}
	g.Mode = Walking
	g.X, g.Y, g.Z, g.T, g.drawY = x, y, z, t, y
	g.fall, g.grounded = 0, true
	g.Lean, g.wantLean = lean, lean
	g.yaw, g.pitch, g.dist, g.wantDist = yaw, pitch, dist, dist
	g.cam = [3]float64{x, y + 1.5, z}
	if g.covered() {
		g.cave = 1
	}
}

// Kept is what is worth keeping between two evenings.
type Kept struct {
	Seed   int
	Got    [13]bool
	Whole  bool
	Lesson int
}

// Keep is what to write down.
func (g *Game) Keep() Kept { return Kept{g.Seed, g.Got, g.Whole, g.lesson} }

// Restore goes on where Keep left off.
func (g *Game) Restore(k Kept) { g.Got, g.Whole, g.lesson = k.Got, k.Whole, k.Lesson }

func smooth(v float64) float64 {
	v = min(1, max(0, v))
	return v * v * (3 - 2*v)
}
