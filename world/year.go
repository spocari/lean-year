package world

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

// New makes the island. The seed moves what doesn't matter to the way
// through: coast, trees, flowers.
func New(seed int) *World {
	w := &World{Mask: make([]uint64, WX*WZ*T), col: make([]uint32, WX*WZ*T)}
	for z := range WZ {
		for x := range WX {
			w.Ground[z][x] = uint8(ground(x, z, seed))
		}
	}
	trees := plant(w, seed)
	w.Hours = hours()
	w.Lamps = lamps()

	workers := max(1, min(runtime.NumCPU(), 16))
	type table struct {
		ids  map[uint64]uint32
		mats []Mat
	}
	tabs := make([]table, workers)
	owner := make([]int, T)
	var next atomic.Int32
	var wg sync.WaitGroup
	for k := range workers {
		wg.Go(func() {
			tab := table{ids: map[uint64]uint32{}}
			s := &slab{w: w, seed: seed, trees: trees, v: make([]Mat, WX*WZ*H)}
			for {
				t := int(next.Add(1)) - 1
				if t >= T {
					break
				}
				owner[t] = k
				s.t = t
				s.fill()
				i := Index(0, 0, t)
				for c := 0; c < len(s.v); c += H {
					col := s.v[c : c+H : c+H]
					h, mask := uint64(14695981039346656037), uint64(0)
					for y, m := range col {
						h = (h ^ uint64(m)) * 1099511628211
						if m != Air {
							mask |= 1 << y
						}
					}
					id, ok := tab.ids[h]
					if !ok {
						id = uint32(len(tab.mats) / H)
						tab.ids[h] = id
						tab.mats = append(tab.mats, col...)
					}
					w.Mask[Spot(c/H%WX, c/H/WX, t)], w.col[i] = mask, id
					i++
				}
			}
			tabs[k] = tab
		})
	}
	wg.Wait()

	all := map[uint64]uint32{}
	remap := make([][]uint32, workers)
	for k, tab := range tabs {
		remap[k] = make([]uint32, len(tab.mats)/H)
		for h, id := range tab.ids {
			g, ok := all[h]
			if !ok {
				g = uint32(len(w.mats) / H)
				all[h] = g
				w.mats = append(w.mats, tab.mats[int(id)*H:int(id+1)*H]...)
			}
			remap[k][id] = g
		}
	}
	for t := range T {
		m := remap[owner[t]]
		for i := Index(0, 0, t); i < Index(0, 0, t+1); i++ {
			w.col[i] = m[w.col[i]]
		}
	}
	w.bakeTop()
	w.bakeGlow()
	return w
}

// slab is the whole island at one step of time.
type slab struct {
	w     *World
	t     int
	seed  int
	trees []tree
	v     []Mat
}

func (s *slab) set(x, y, z int, m Mat) {
	if uint(x) < WX && uint(z) < WZ && uint(y) < H {
		s.v[(z*WX+x)*H+y] = m
	}
}

func (s *slab) get(x, y, z int) Mat {
	if uint(x) < WX && uint(z) < WZ && uint(y) < H {
		return s.v[(z*WX+x)*H+y]
	}
	return Air
}

// put sets a voxel only where there is air.
func (s *slab) put(x, y, z int, m Mat) {
	if s.get(x, y, z) == Air {
		s.set(x, y, z, m)
	}
}

func (s *slab) box(x0, y0, z0, x1, y1, z1 int, m Mat) {
	for z := z0; z < z1; z++ {
		for x := x0; x < x1; x++ {
			for y := y0; y < y1; y++ {
				s.set(x, y, z, m)
			}
		}
	}
}

// ramp goes from 0 at t0 to 1 at t1.
func (s *slab) ramp(t0, t1 float64) float64 {
	return min(1, max(0, (float64(s.t)-t0)/(t1-t0)))
}

func (s *slab) fill() {
	clear(s.v)
	s.land()
	s.lake()
	s.tunnel()
	s.ice()
	s.fields()
	for _, t := range s.trees {
		s.tree(t)
	}
	s.oak()
	s.hedge()
	for _, h := range houses {
		s.house(h)
	}
	s.barn()
	s.tower()
	s.piers()
	s.lamps()
	s.lighthouse()
	s.sunflower()
	s.ferry()
	s.balloon()
	s.whale()
	s.folk()
	s.snow()
}

func (s *slab) land() {
	for z := range WZ {
		for x := range WX {
			h := int(s.w.Ground[z][x])
			c := s.v[(z*WX+x)*H:]
			steep := false
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if a, b := x+d[0], z+d[1]; uint(a) < WX && uint(b) < WZ && int(s.w.Ground[b][a]) < h-2 {
					steep = true
				}
			}
			for y := range h {
				m := Stone
				switch {
				case h <= Sea+1:
					m = Sand
					if y < h-3 {
						m = Stone
					}
				case y == h-1 && !steep:
					m = Grass
				case y == h-1 && h > meadow+1:
					m = Grass
				case y >= h-4 && !steep:
					m = Dirt
				case y >= Sea && h > brim+1:
					m = Rock
				}
				if m == Stone && y < h-5 && Chance(x/2, y/2, z/2, 5) > 0.985 {
					m = Ore
				}
				c[y] = m
			}
			if s.t > 20 && h >= meadow && road(x, z) && s.t > 20+int(8*Chance(x, z, 1, 1)) {
				c[h-1] = Path
			}
		}
	}
}

func road(x, z int) bool {
	switch {
	case z >= 71 && z <= 73 && x > 50 && x < 118:
		return !(x >= 86 && x < 88 && z == 99)
	case x >= 78 && x <= 80 && z >= 72 && z < 92:
		return true
	case x >= 58 && x <= 60 && z >= 46 && z < 72:
		return true
	case z >= 48 && z <= 49 && x >= 24 && x < 60:
		return true
	case x >= 22 && x <= 24 && z >= 42 && z < 50:
		return true
	case x >= 107 && x <= 109 && z >= 64 && z < 121:
		return true
	}
	return false
}

func (s *slab) lake() {
	level := brim - int(6*s.ramp(66, 84)) + int(6*s.ramp(102, 120))
	for z := 78; z < 100; z++ {
		for x := 86; x < 108; x++ {
			r := math.Hypot(float64(x)-96, float64(z)-88)
			if r >= 10 {
				continue
			}
			h := int(s.w.Ground[z][x])
			if h < brim {
				s.set(x, h-1, z, Sand)
			}
			for y := h; y < level; y++ {
				m := Pond
				if y == level-1 && float64(s.t) > 128+6*Chance(x, z, 2, 2)-r*0.6 {
					m = Ice
				}
				s.set(x, y, z, m)
			}
		}
	}
}

// tunnel is dug south to north and falls in at its mouth before it is
// through: at no moment is there a way from end to end.
func (s *slab) tunnel() {
	for z := 24; z < 37; z++ {
		for x := 53; x < 68; x++ {
			dx, dz := float64(x)-60, float64(z)-30
			for y := meadow; y < 21; y++ {
				dy := float64(y - meadow)
				if q := dx*dx/36 + dz*dz/28 + dy*dy/40; q < 1 {
					s.set(x, y, z, Air)
				} else if q < 1.5 && Chance(x, y, z, 3) > 0.75 {
					s.set(x, y, z, Ore)
				}
			}
		}
	}
	front := 52 - int(18*s.ramp(22, 58))
	for z := front; z < 54; z++ {
		for x := 58; x < 62; x++ {
			for y := meadow; y < meadow+4; y++ {
				s.set(x, y, z, Air)
			}
			if s.get(x, meadow-1, z) != Air {
				s.set(x, meadow-1, z, Path)
			}
		}
		if z%4 == 0 && int(s.w.Ground[z][60]) > meadow+4 { // props
			for y := meadow; y < meadow+4; y++ {
				s.set(57, y, z, Timber)
				s.set(62, y, z, Timber)
			}
			for x := 57; x < 63; x++ {
				s.set(x, meadow+4, z, Timber)
			}
		}
	}
	if s.t >= 50 {
		for z := 44; z < 52; z++ {
			for x := 57; x < 63; x++ {
				h := 5
				if z > 47 {
					h = 52 - z + int(2*Chance(x, z, 4, 4))
				}
				for y := range h {
					if m := s.get(x, meadow+y, z); m == Air {
						s.set(x, meadow+y, z, Rubble)
					}
				}
			}
		}
	}
}

func (s *slab) ice() {
	if s.t < 118 {
		return
	}
	for z := 86; z < 140; z++ {
		for x := 46; x < 98; x++ {
			r := math.Hypot(float64(x)-72, float64(z)-112)
			if r < 23 && int(s.w.Ground[z][x]) < Sea &&
				float64(s.t) > 119+9*noise(float64(x)/4, float64(z)/4, 9) {
				s.set(x, Sea-1, z, Ice)
			}
		}
	}
}

func (s *slab) fields() {
	// wheat
	if s.t > 34 && s.t < 104 {
		top := 1 + int(2.4*s.ramp(40, 70))
		for z := 60; z < 70; z++ {
			for x := 38; x < 45; x++ {
				if g := int(s.w.Ground[z][x]); z%3 != 0 && float64(s.t) < 96+float64(z-60) {
					for y := range top {
						s.put(x, g+y, z, Wheat)
					}
				}
			}
		}
	}
	// flowers
	for z := 1; z < WZ-1; z++ {
		for x := 1; x < WX-1; x++ {
			g := int(s.w.Ground[z][x])
			if g < meadow || Chance(x, z, s.seed, 11) < 0.982 || s.get(x, g-1, z) != Grass {
				continue
			}
			from := 6 + 70*noise(float64(x)/14, float64(z)/14, s.seed+4)
			if t := float64(s.t); t > from && t < from+30+20*Chance(x, z, 3, 3) {
				s.put(x, g, z, Flower)
			}
		}
	}
}

type tree struct {
	x, z, base int
	kind       Mat
	born       float64
	tall, r    float64
}

func plant(w *World, seed int) []tree {
	var ts []tree
	for i := 0; i < 900 && len(ts) < 74; i++ {
		x, z := int(Chance(i, seed, 1, 21)*WX), int(Chance(i, seed, 2, 21)*WZ)
		g := int(w.Ground[z][x])
		if x < 3 || z < 3 || x > WX-4 || z > WZ-4 || g < meadow || built(x, z, 2) || road(x, z) {
			continue
		}
		flat, near := true, false
		for _, d := range [4][2]int{{2, 0}, {-2, 0}, {0, 2}, {0, -2}} {
			if q := int(w.Ground[z+d[1]][x+d[0]]); q < g-1 || q > g+1 {
				flat = false
			}
		}
		for _, o := range ts {
			if math.Hypot(float64(o.x-x), float64(o.z-z)) < 5.5 {
				near = true
			}
		}
		if !flat || near {
			continue
		}
		t := tree{x: x, z: z, base: g, tall: 5 + 3*Chance(i, 5, seed, 1), r: 2.6 + 1.3*Chance(i, 6, seed, 1)}
		switch k := Chance(i, 7, seed, 1); {
		case g > meadow+4 || z < 58 && k < 0.6 || k < 0.12:
			t.kind, t.tall = Pine, t.tall+4
		case k < 0.45:
			t.kind = LeafA
		case k < 0.72:
			t.kind = LeafB
		default:
			t.kind = LeafC
		}
		t.born = -60 + 95*Chance(i, 8, seed, 1)
		ts = append(ts, t)
	}
	for _, p := range [][3]int{{18, 88, 0}, {10, 72, 1}, {161, 109, 1}, {151, 111, 1}, {168, 75, 1}} {
		k := LeafA
		if p[2] == 1 {
			k = Pine
		}
		ts = append(ts, tree{p[0], p[1], int(w.Ground[p[1]][p[0]]), k, -50, 7, 2.8})
	}
	return ts
}

func (s *slab) tree(t tree) {
	if t.base < Sea+1 {
		return
	}
	g := min(1, (float64(s.t)-t.born)/50)
	if g <= 0.04 {
		return
	}
	g = math.Sqrt(g)
	if t.kind == Pine {
		tall := t.tall * g
		for y := range int(tall) {
			s.set(t.x, t.base+y, t.z, Trunk)
		}
		for y := 2; y <= int(tall)+1; y++ {
			r := (tall + 1.5 - float64(y)) * 0.42
			if y%2 == 0 {
				r += 0.7
			}
			r = min(r, 3.4)
			for dz := -4; dz <= 4; dz++ {
				for dx := -4; dx <= 4; dx++ {
					if float64(dx*dx+dz*dz) <= r*r {
						s.put(t.x+dx, t.base+y, t.z+dz, Pine)
					}
				}
			}
		}
		return
	}
	trunk := int(t.tall*g*0.7) + 1
	for y := range trunk {
		s.set(t.x, t.base+y, t.z, Trunk)
	}
	r := t.r * g
	s.crown(t.x, float64(t.base+trunk)+r*0.5, t.z, r, 1, t.kind, 104+22*Chance(t.x, t.z, 9, 9))
}

// crown is a ball of leaves round bare branches; the leaves fall one by one
// from fall on.
func (s *slab) crown(x int, y float64, z int, r, flat float64, m Mat, fall float64) {
	k := int(r) + 1
	for dy := -k; dy <= k; dy++ {
		for dz := -k; dz <= k; dz++ {
			for dx := -k; dx <= k; dx++ {
				fy := float64(dy) / flat
				q := (float64(dx*dx+dz*dz) + fy*fy) / (r * r)
				px, py, pz := x+dx, int(y)+dy, z+dz
				c := Chance(px, py, pz, 13)
				if q > 1.12-0.35*c {
					continue
				}
				if branch := (dx == 0 || dz == 0 || dx == dz) && dy >= -1 && q < 0.75 && (dx+dy+dz)%2 == 0; branch {
					s.put(px, py, pz, Trunk)
				} else if float64(s.t) < fall+20*c {
					s.put(px, py, pz, m)
				}
			}
		}
	}
}

// The oak stands until the storm, then lies across the strait.
func (s *slab) oak() {
	const x, z, storm = 36, 78, 112
	switch {
	case s.t < storm:
		for y := meadow; y < 31; y++ {
			s.box(x-1, y, z-1, x+2, y+1, z+2, Trunk)
		}
		s.crown(x, 32, z, 7.4, 0.75, LeafB, 100)
	case s.t == storm:
		for i := range 20 {
			s.box(x-i, meadow+i*3/4, z-1, x-i+2, meadow+i*3/4+3, z+2, Trunk)
		}
	default:
		s.box(x-19, 14, z-1, x+1, 16, z+2, Trunk)
		s.box(x+2, meadow, z-1, x+4, meadow+2, z+2, Trunk) // the stump
	}
}

func (s *slab) hedge() {
	const x0, z0, x1, z1 = 41, 82, 55, 94
	tall := int(6 * s.ramp(24, 44))
	for z := z0; z < z1; z++ {
		for x := x0; x < x1; x++ {
			if x == x0 || z == z0 || x == x1-1 || z == z1-1 {
				s.box(x, int(s.w.Ground[z][x]), z, x+1, meadow+tall, z+1, Hedge)
				continue
			}
			if x%3 == 0 && s.t > 20 {
				s.set(x, meadow-1, z, Dirt)
				if s.t > 78+int(10*Chance(x, z, 6, 6)) && s.t < 134 && z%3 == 1 {
					s.put(x, meadow, z, Pumpkin)
				}
			}
		}
	}
}

type house struct {
	x, z, w, d, h, born int
	roof                Mat
}

var houses = []house{
	{46, 55, 8, 7, 5, 18, RoofA},
	{62, 62, 6, 7, 5, 48, RoofB},
	{88, 60, 8, 7, 5, 30, RoofB},
	{100, 64, 6, 6, 4, 70, RoofA},
	{46, 74, 8, 5, 4, 84, RoofA},
	{58, 91, 7, 5, 4, 58, RoofB},
}

func (s *slab) house(h house) {
	n := (s.t - h.born) / 2 // layers built
	if n <= 0 {
		return
	}
	for y := range min(n, h.h) {
		for z := h.z; z < h.z+h.d; z++ {
			for x := h.x; x < h.x+h.w; x++ {
				ex, ez := x == h.x || x == h.x+h.w-1, z == h.z || z == h.z+h.d-1
				m := Wall
				switch {
				case ex && ez || y == h.h-1 && (ex || ez):
					m = Timber
				case !ex && !ez:
					m = Plank // filled: nobody can walk in
				case y == 2 && (x-h.x)%3 == 2 && ez || y == 2 && (z-h.z)%3 == 2 && ex:
					m = Glass
				case y < 3 && x == h.x+h.w/2 && z == h.z+h.d-1:
					m = Timber
				}
				s.set(x, meadow+y, z, m)
			}
		}
	}
	for y := h.h; y < n; y++ {
		k := y - h.h
		if h.d-2*k+2 <= 0 {
			break
		}
		s.box(h.x-1, meadow+y, h.z-1+k, h.x+h.w+1, meadow+y+1, h.z+h.d+1-k, h.roof)
	}
	if n > h.h+3 {
		s.box(h.x+1, meadow+h.h, h.z+1, h.x+2, meadow+h.h+5, h.z+2, Brick)
	}
}

// The barn, and the drift that reaches its roof by the end of December.
func (s *slab) barn() {
	const x0, z0, x1, z1, tall = 58, 78, 68, 86, 6
	n := (s.t - 36) / 2
	for y := range min(n, tall) {
		s.box(x0, meadow+y, z0, x1, meadow+y+1, z1, Red)
		for _, c := range [4][2]int{{x0, z0}, {x1 - 1, z0}, {x0, z1 - 1}, {x1 - 1, z1 - 1}} {
			s.set(c[0], meadow+y, c[1], White)
		}
	}
	if n > tall {
		s.box(61, meadow, z1-1, 65, meadow+4, z1, White)
		s.box(62, meadow, z1-1, 64, meadow+3, z1, Timber)
	}
	for k := range 5 {
		if n > tall+k {
			s.box(x0+k, meadow+tall+k, z0, x1-k, meadow+tall+k+1, z1, RoofB)
		}
	}
	if f := s.ramp(124, 148); f > 0 {
		for x := x1; x < x1+8; x++ {
			for z := z0 - 1; z < z1+2; z++ {
				side := 0.0
				if z < z0 || z >= z1 {
					side = 2
				}
				d := float64(tall-(x-x1))*f - side
				for y := range int(d + 0.5) {
					s.put(x, meadow+y, z, Snow)
				}
			}
		}
	}
}

// tower grows all year, one layer every three and a half steps.
func (s *slab) tower() {
	const x0, z0, x1, z1 = towerX, towerZ, towerX + towerW, towerZ + towerW
	top := TowerTop(float64(s.t))
	if top < meadow {
		return
	}
	for y := meadow - 1; y < top; y++ {
		m := Brick
		if y%8 == 6 {
			m = White
		}
		s.box(x0, y, z0, x1, y+1, z1, Timber)
		for i := range towerW {
			for _, c := range [4][2]int{{x0 + i, z0}, {x0 + i, z1 - 1}, {x0, z0 + i}, {x1 - 1, z0 + i}} {
				k := m
				if i == 0 || i == towerW-1 {
					k = White
				} else if y < 40 && y%8 >= 1 && y%8 < 4 && (i == 3 || i == 9) {
					k = Glass
				}
				s.set(c[0], y, c[1], k)
			}
		}
	}
	s.box(x0+1, top-1, z0+1, x1-1, top, z1-1, Plank)
	if s.t < towerT1 { // scaffold posts
		for _, c := range [4][2]int{{x0 - 1, z0 - 1}, {x1, z0 - 1}, {x0 - 1, z1}, {x1, z1}} {
			s.box(c[0], meadow, c[1], c[0]+1, min(top+4, H), c[1]+1, Timber)
		}
	} else {
		for _, c := range [4][2]int{{x0, z0}, {x1 - 1, z0}, {x0, z1 - 1}, {x1 - 1, z1 - 1}} {
			s.box(c[0], top, c[1], c[0]+1, top+3, c[1]+1, White)
			s.set(c[0], top+3, c[1], Gold)
		}
	}
	// four clock faces; the hands show the time of year
	const mid = 47
	for dy := -4; dy <= 4; dy++ {
		for d := -4; d <= 4; d++ {
			if y := mid + dy; y < top && d*d+dy*dy <= 20 {
				m := Dial
				if d*d+dy*dy >= 17 {
					m = Iron
				}
				c := 6 + d
				s.set(x0+c, y, z1-1, m)
				s.set(x0+c, y, z0, m)
				s.set(x0, y, z0+c, m)
				s.set(x1-1, y, z0+c, m)
			}
		}
	}
	if top > mid+4 {
		a := (float64(s.t)/T - 1) * 2 * math.Pi
		hand := func(a, l float64) {
			for r := 0.0; r <= l; r += 0.5 {
				dx, dy := int(math.Round(math.Sin(a)*r)), int(math.Round(math.Cos(a)*r))
				s.set(x0+6+dx, mid+dy, z1-1, Hand)
				s.set(x0+6-dx, mid+dy, z0, Hand)
				s.set(x0, mid+dy, z0+6+dx, Hand)
				s.set(x1-1, mid+dy, z0+6-dx, Hand)
			}
		}
		hand(a, 3)
		hand(a*12, 2)
	}
}

// TowerTop is how high the clock tower stands at a time.
func TowerTop(t float64) int {
	if t < towerT0 {
		return 0
	}
	f := min(1, (t-towerT0)/(towerT1-towerT0))
	return meadow + int(f*(towerTop-meadow))
}

func (s *slab) piers() {
	pier := func(x0, z0, x1, z1, y int) {
		for z := z0; z < z1; z++ {
			for x := x0; x < x1; x++ {
				if int(s.w.Ground[z][x]) <= y {
					s.set(x, y, z, Plank)
					if (x+z)%5 == 0 && (x == x0 || x == x1-1 || z == z0 || z == z1-1) {
						s.box(x, 4, z, x+1, y, z+1, Timber)
					}
				}
			}
		}
	}
	pier(112, 71, 121, 74, 13)
	pier(149, 71, 155, 74, 13)
	pier(107, 114, 110, 122, 13)
	pier(155, 116, 158, 122, 13)
}

var posts = [][2]int{{66, 74}, {84, 74}, {98, 75}, {112, 70}, {76, 90}, {57, 58}, {44, 50}, {27, 44}, {106, 80}, {106, 100}, {46, 70}}

func dark(t int) bool { return t < 8 || t >= 108 }

func (s *slab) lamps() {
	if s.t < 24 {
		return
	}
	for _, p := range posts {
		g := int(s.w.Ground[p[1]][p[0]])
		s.box(p[0], g, p[1], p[0]+1, g+4, p[1]+1, Iron)
		s.set(p[0], g+4, p[1], Lamplight)
	}
}

func lamps() []Lamp {
	var ls []Lamp
	for _, p := range posts {
		ls = append(ls, Lamp{float64(p[0]) + 0.5, meadow + 4, float64(p[1]) + 0.5, 13, 108, T})
	}
	for _, h := range houses {
		x, z := float64(h.x)+float64(h.w)/2, float64(h.z)+float64(h.d)/2
		ls = append(ls, Lamp{x, meadow + 2, z, 12, max(108, float64(h.born+12)), T})
	}
	return append(ls,
		Lamp{162.5, meadow + 20, 64.5, 26, 0, T},
		Lamp{60, meadow + 3, 30, 10, 0, T},
		Lamp{76, 47, 74, 18, 128, T},
	)
}

func (s *slab) lighthouse() {
	const x, z = 160, 62
	g := int(s.w.Ground[z+2][x+2]) - 1
	for y := g; y < meadow+18; y++ {
		m := White
		if (y-g)/3%2 == 1 {
			m = Red
		}
		s.box(x, y, z, x+5, y+1, z+5, m)
	}
	s.box(x-1, meadow+18, z-1, x+6, meadow+19, z+6, Iron)
	s.box(x+1, meadow+19, z+1, x+4, meadow+22, z+4, Lamplight)
	s.box(x, meadow+22, z, x+5, meadow+23, z+5, Red)
	s.box(x+1, meadow+23, z+1, x+4, meadow+24, z+4, Red)
}

// SunflowerTop is how high its head stands.
func SunflowerTop(t float64) int {
	switch {
	case t < 24 || t >= 140:
		return 0
	case t < 44:
		return meadow + 1
	case t < 112:
		return meadow + 1 + int(min(1, (t-44)/35)*(mesa-meadow-1))
	}
	return mesa - int((t-112)*0.45)
}

func (s *slab) sunflower() {
	const x, z = 108, 56
	top := SunflowerTop(float64(s.t))
	if top == 0 {
		return
	}
	s.box(x, meadow, z, x+2, top-1, z+2, Stalk)
	for y := meadow + 4; y < top-3; y += 5 { // leaves
		s.box(x+2, y, z, x+5, y+1, z+2, Stalk)
		s.box(x-3, y+2, z, x, y+3, z+2, Stalk)
	}
	open := s.t >= 40
	for dz := -4; dz <= 4; dz++ {
		for dx := -4; dx <= 4; dx++ {
			r := math.Hypot(float64(dx), float64(dz))
			switch {
			case r < 3.3:
				m := Heart
				if !open {
					m = Stalk
				}
				s.set(x+dx, top-1, z+dz, m)
			case open && r < 4.6:
				s.put(x+dx, top-1, z+dz, Petal)
			}
		}
	}
}

// FerryX is where the middle of the ferry is.
func FerryX(t float64) float64 { return 127.5 + min(14, max(0, (t-66)*0.45)) }

func (s *slab) ferry() {
	if s.t < 10 {
		return
	}
	x := int(FerryX(float64(s.t) + 0.5))
	s.box(x-6, 10, 70, x+7, 11, 75, Red)
	s.box(x-7, 11, 69, x+8, 13, 76, Red)
	s.box(x-7, 13, 69, x+8, 14, 76, Plank)
	s.box(x-7, 13, 69, x+8, 15, 70, White) // sides
	s.box(x-7, 13, 75, x+8, 15, 76, White)
	s.box(x, 14, 69, x+1, 30, 70, Timber)
	for y := 19; y < 29; y++ {
		w := (29 - y) / 2
		for z := 70; z < 72+w; z++ {
			m := ClothB
			if y%4 < 2 {
				m = White
			}
			s.set(x, y, z, m)
		}
	}
}

// Balloon is where the floor of the basket is.
func Balloon(t float64) (x, y float64) {
	switch f := (t - 52) / 32; {
	case f < 0:
		return 22, meadow
	case f < 1:
		return 22 + 32*f, meadow + f*(summit-1-meadow)
	case t < 100:
		return 54, summit - 1
	default:
		return 54 + (t-100)*0.5, summit - 1 + (t - 100)
	}
}

func (s *slab) balloon() {
	if s.t < 30 {
		return
	}
	fx, fy := Balloon(float64(s.t) + 0.5)
	x, y := int(fx), int(fy)
	const z = 38
	s.box(x-3, y, z-2, x+4, y+1, z+3, Wicker)
	s.box(x-3, y+1, z-2, x+4, y+2, z-1, Wicker)
	s.box(x-3, y+1, z+2, x+4, y+2, z+3, Wicker)
	if s.t < 40 {
		return
	}
	full := s.ramp(38, 50)
	for _, c := range [4][2]int{{-3, -2}, {3, -2}, {-3, 2}, {3, 2}} {
		s.box(x+c[0], y+2, z+c[1], x+c[0]+1, y+8, z+c[1]+1, Rope)
	}
	r := 3 + 4*full
	for dy := -8; dy <= 8; dy++ {
		for dz := -7; dz <= 7; dz++ {
			for dx := -7; dx <= 7; dx++ {
				w := r
				if dy < 0 {
					w = r * (1 + float64(dy)*0.075)
				}
				q := math.Sqrt(float64(dx*dx+dz*dz)/(w*w) + float64(dy*dy)/((r+1)*(r+1)))
				if q >= 1 || q < 0.72 {
					continue
				}
				m := ClothA
				if a := math.Atan2(float64(dz), float64(dx)) + math.Pi; int(a/math.Pi*4)%2 == 0 {
					m = White
				}
				if dy == 0 || dy == 1 {
					m = ClothB
				}
				s.put(x+dx, y+14+dy, z+dz, m)
			}
		}
	}
}

// WhaleX is where the whale is as it passes the south coast, east to west.
func WhaleX(t float64) float64 { return 240 - t }

func (s *slab) whale() {
	const z = 126
	if s.t < 56 {
		return
	}
	x := int(WhaleX(float64(s.t)))
	down := max(0, (s.t-150)*2)
	for dx := -10; dx <= 15; dx++ {
		f := float64(dx) / 10
		half := 4.4 * math.Sqrt(max(0, 1-f*f))
		if dx > 4 { // the tail thins out
			half = max(1.2, 4.0*(1-float64(dx-4)/9))
		}
		top := 14 - down
		if dx > 8 || dx < -8 {
			top--
		}
		if dx > 12 {
			half = 3.6
		}
		for dz := -5; dz <= 5; dz++ {
			if math.Abs(float64(dz)) > half {
				continue
			}
			for y := top - 6; y < top; y++ {
				if y < 3 || dx > 8 && y < top-1 {
					continue
				}
				m := Whale
				if y < top-3 {
					m = Belly
				}
				if dx == -7 && y == top-2 && math.Abs(float64(dz)) > half-1 {
					m = White
				}
				s.set(x+dx, y, z+dz, m)
			}
		}
	}
	for _, d := range [2]int{-1, 1} { // fins
		s.box(x-3, 11-down, z+min(d*7, d*4), x, 12-down, z+max(d*7, d*4), Whale)
	}
}

// folk are sheep and villagers. They walk slowly, so that a lean of the
// year draws them out into long caterpillars.
func (s *slab) folk() {
	for i := range 5 {
		if s.t < 14+6*i {
			continue
		}
		cx, cz := 64.0, 54.0
		if i > 1 {
			cx, cz = 112, 82
		}
		a := float64(s.t)*0.09 + float64(i)*2.1
		x, z := int(cx+math.Cos(a)*(2+float64(i)*0.6)), int(cz+math.Sin(a)*(1.5+float64(i)*0.5))
		g := int(s.w.Ground[z][x])
		if g < Sea+1 {
			continue
		}
		hx := 1
		if math.Sin(a) > 0 {
			hx = -1
		}
		s.box(x-1, g+1, z, x+2, g+3, z+2, Wool)
		s.box(x-1, g, z, x, g+1, z+1, Face)
		s.box(x+1, g, z+1, x+2, g+1, z+2, Face)
		s.set(x+2*hx, g+2, z, Face)
	}
	for i := range 4 {
		if s.t < 18+9*i {
			continue
		}
		p := math.Mod(float64(s.t)*0.5+float64(i)*17, 60)
		if p > 30 {
			p = 60 - p
		}
		x, z, m := 0, 0, CoatA
		switch i {
		case 0:
			x, z = 84+int(p), 69
		case 1:
			x, z, m = 60+int(p/2), 75, CoatB
		case 2:
			x, z = 40+int(p/2), 51
		case 3:
			x, z, m = 104, 72+int(p), CoatB
		}
		g := int(s.w.Ground[z][x])
		s.box(x, g, z, x+1, g+2, z+1, m)
		s.set(x, g+2, z, Face)
	}
}

func (s *slab) snow() {
	if s.t > 10 && s.t < 116 {
		return
	}
	for z := range WZ {
		for x := range WX {
			c := Chance(x, z, 8, 8)*0.6 + noise(float64(x)/7, float64(z)/7, 31)*0.4
			if s.t > 10 && float64(s.t) < 116+c*16 || s.t <= 10 && float64(s.t) > 11*c-1 {
				continue
			}
			v := s.v[(z*WX+x)*H : (z*WX+x+1)*H]
			for y := H - 1; y >= Sea; y-- {
				if v[y] != Air {
					if v[y].takesSnow() {
						v[y] = Snow
					}
					break
				}
			}
		}
	}
}

func hours() []Hour {
	at := func(n int, x, y, z, t0, t1 float64, hint string) Hour {
		return Hour{n, x, y, z, t0, t1, hint}
	}
	return []Hour{
		at(1, 84, meadow, 80, 0, T, "Lies in the grass east of the start."),
		at(2, 72.5, meadow, 114.5, 0, T, "An islet in the south bay. The bay freezes."),
		at(3, 48, meadow, 88, 104, T, "Ripens in October, inside the hedge. Be there before the hedge."),
		at(4, 96.5, bed, 88.5, 0, T, "Bottom of the lake. Some lakes forget themselves in August."),
		at(5, 63, meadow+11, 82, 50, T, "Ridge of the red barn. December piles up a way."),
		at(6, 60, meadow, 29, 0, T, "Heart of the mountain. The tunnel falls in before it is through: wait inside."),
		at(7, 13, meadow, 78, 0, T, "The west bluff. An old oak won't outlive the November storm."),
		at(8, 106, mesa, 42, 0, T, "On the mesa. Get on the sunflower while it is small."),
		at(9, 158, meadow, 73, 0, T, "Lighthouse. A slow boat is a long bridge, seen aslant."),
		at(10, 156, meadow, 112, 0, T, "South-east islet. The whale goes the other way: so must the lean."),
		at(11, 72, summit, 32, 0, T, "The summit. A balloon leaves its whole flight behind."),
		at(12, towerX+towerW/2.0, towerTop, towerZ+towerW/2.0, 150, T, "Top of the clock tower, last days of December. Ride it up."),
	}
}
