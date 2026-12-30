package play

import (
	"fmt"
	"math"
	"sync"
	"testing"

	"leanyear/world"
)

// bot plays with the same Input a person gives.
type bot struct {
	*testing.T
	g *Game
	n int // steps taken
}

const seeds = 8

// islands are made once and only read.
var islands = func() (w [seeds]func() *world.World) {
	for i := range w {
		w[i] = sync.OnceValue(func() *world.World { return world.New(i) })
	}
	return w
}()

func start(t *testing.T, seed int) *bot {
	b := &bot{T: t, g: On(islands[seed](), seed)}
	b.g.Step(Input{Start: true})
	b.g.yaw = 0 // right is east, ahead is north
	return b
}

func (b *bot) step(in Input) {
	b.Helper()
	b.g.Step(in)
	if b.n++; b.n > 60*60*20 {
		b.Fatal("took longer than twenty minutes")
	}
	if b.g.hits(b.g.X, b.g.Y, b.g.Z, b.g.T) {
		b.Fatalf("stuck in something at %s", b.where())
	}
}

func (b *bot) where() string {
	g := b.g
	return fmt.Sprintf("%s: x %.1f y %.1f z %.1f, step %.1f", Date(g.T), g.X, g.Y, g.Z, g.T)
}

// lean turns the wheel until the year leans by v.
func (b *bot) lean(v float64) {
	b.Helper()
	for i := 0; math.Abs(b.g.Lean-v) > 0.01; i++ {
		in := Input{}
		if d := v - b.g.wantLean; math.Abs(d) > 0.01 {
			in.Lean = d / 0.25
		}
		b.step(in)
		if i > 200 {
			b.Fatal("won't lean")
		}
	}
}

// to walks straight to a place, level or leaning as the year is.
func (b *bot) to(x, z float64) {
	b.Helper()
	if b.g.wantLean == 0 {
		for b.g.Lean != 0 {
			b.step(Input{})
		}
		for _, p := range b.path(x, z) {
			if !b.near(p[0], p[1]) {
				b.Fatalf("stuck on the way to %.0f, %.0f: at %s", x, z, b.where())
			}
		}
	}
	if !b.near(x, z) {
		b.Fatalf("can't get to %.0f, %.0f: at %s", x, z, b.where())
	}
}

// path is a way through a level year, from voxel to voxel; nil if there is
// none.
func (b *bot) path(x, z float64) (way [][2]float64) {
	g := b.g
	type cell struct{ x, y, z int }
	mid := func(c cell) (float64, float64, float64) { return float64(c.x) + 0.5, float64(c.y), float64(c.z) + 0.5 }
	first := cell{int(g.X), int(g.Y + 0.5), int(g.Z)}
	from := map[cell]cell{first: first}
	for queue := []cell{first}; len(queue) > 0; queue = queue[1:] {
		c := queue[0]
		if c.x == int(x) && c.z == int(z) {
			for ; c != first; c = from[c] {
				px, _, pz := mid(c)
				way = append([][2]float64{{px, pz}}, way...)
			}
			return way
		}
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			n := cell{c.x + d[0], c.y, c.z + d[1]}
			nx, ny, nz := mid(n)
			if g.hits(nx, ny, nz, g.T) {
				n.y++
				if ny++; g.hits(nx, ny, nz, g.T) {
					continue
				}
			}
			for !g.hits(nx, ny-0.5, nz, g.T) && ny > 1 {
				n.y--
				ny--
			}
			if _, ok := from[n]; ok || g.deep(nx, ny, nz, g.T) {
				continue
			}
			from[n] = c
			queue = append(queue, n)
		}
	}
	return nil
}

func (b *bot) near(x, z float64) bool {
	still := 0
	for math.Hypot(x-b.g.X, z-b.g.Z) > 0.1 && b.g.Mode == Walking {
		dx, dz := x-b.g.X, z-b.g.Z
		l := 2.0
		if h := math.Hypot(dx, dz); h > 0.4 {
			l = h
		}
		ox, oz := b.g.X, b.g.Z
		b.step(Input{Right: dx / l, Ahead: -dz / l})
		if math.Hypot(b.g.X-ox, b.g.Z-oz) < 0.01 {
			if still++; still > 20 {
				return false
			}
		} else {
			still = 0
		}
	}
	return true
}

// tack walks to and fro between x0 and x1, turning the lean each time, until
// it is t.
func (b *bot) tack(x0, x1, t float64) {
	b.Helper()
	for i := 0; math.Abs(b.g.T-t) > 0.5; i++ {
		if i > 80 {
			b.Fatalf("can't get to step %.0f: at %s", t, b.where())
		}
		right := i%2 == 0
		want := MaxLean
		if (t < b.g.T) == right {
			want = -MaxLean
		}
		b.lean(want)
		still := 0
		for math.Abs(b.g.T-t) > 0.3 && still < 6 {
			in, ox := Input{Right: 1}, b.g.X
			if !right {
				in.Right = -1
			}
			if right && b.g.X >= x1 || !right && b.g.X <= x0 {
				break
			}
			if b.step(in); math.Abs(b.g.X-ox) < 0.01 {
				still++
			}
		}
	}
	b.lean(0)
}

func (b *bot) found(n int) {
	b.Helper()
	if !b.g.Got[n] {
		b.Errorf("hour %d not found: at %s", n, b.where())
	}
	b.Logf("hour %d after %d s", n, b.n/TPS)
}

// ways are how the hours can be reached, each from the start.
var ways = map[int]func(b *bot){
	1: func(b *bot) { b.to(83, 80) },
	2: func(b *bot) {
		b.tack(77, 86, 145)
		b.to(73, 114)
	},
	3: func(b *bot) {
		b.tack(77, 84, 14)
		b.to(48, 89)
		b.tack(43.5, 52, 108)
		b.to(48, 88)
	},
	4: func(b *bot) {
		b.tack(77, 84, 92)
		b.to(96, 88)
	},
	5: func(b *bot) {
		b.tack(77, 86, 154)
		b.to(75, 82)
		b.to(63, 82)
	},
	6: func(b *bot) {
		b.tack(77, 84, 48)
		b.to(60, 41)
		b.tack(58.7, 61.3, 66)
		b.to(60, 30)
	},
	7: func(b *bot) {
		b.tack(77, 86, 118)
		b.to(14, 78.5)
	},
	8: func(b *bot) {
		b.tack(77, 84, 36)
		b.to(108, 57)
		b.tack(105.8, 110.8, 84)
		b.to(106, 43)
	},
	9: func(b *bot) {
		b.tack(77, 84, 60)
		b.to(100, 72.5)
		b.to(119, 72.5)
		b.lean(MaxLean) // the ferry reaches from shore to shore
		b.to(152, 72.5)
		b.lean(0)
		b.to(157, 73)
	},
	10: func(b *bot) {
		b.tack(77, 86, 130)
		b.to(108.5, 121)
		b.lean(-1)
		b.to(108.5, 126)
		b.to(156.5, 126)
		b.lean(0)
		b.to(156.5, 113)
	},
	11: func(b *bot) {
		b.tack(77, 84, 50)
		b.to(21.5, 38.5)
		b.lean(1) // up the whole flight
		b.to(54, 38.5)
		b.lean(0)
		b.to(72, 32)
	},
	12: func(b *bot) {
		b.tack(77, 84, 17)
		b.to(77, 70)
		b.tack(71.5, 81.5, 158)
		b.to(76.5, 66.5)
	},
}

func TestEveryHourCanBeReached(t *testing.T) {
	for seed := range seeds {
		for n := 1; n <= 12; n++ {
			t.Run(fmt.Sprintf("seed %d/%s", seed, Roman(n)), func(t *testing.T) {
				t.Parallel()
				b := start(t, seed)
				ways[n](b)
				b.found(n)
			})
		}
	}
}

// TestLevelYear looks at every day by itself: without a lean, only some of
// the hours can be reached, and only at the right time of year.
func TestLevelYear(t *testing.T) {
	for seed := range seeds {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()
			levelYear(t, seed)
		})
	}
}

func levelYear(t *testing.T, seed int) {
	b := start(t, seed)
	days := map[int][]int{}
	for step := 1; step < world.T; step += 4 {
		b.g.Place(78.5, -1, 81.5, float64(step)+0.5, 0, 0, 0.6, 78)
		for _, h := range b.g.W.Hours {
			if float64(step) >= h.T0 && b.path(h.X, h.Z) != nil {
				days[h.N] = append(days[h.N], step)
			}
		}
	}
	for n := 1; n <= 12; n++ {
		t.Log(Roman(n), days[n])
		switch n {
		case 1, 2, 4, 5, 7:
			if len(days[n]) == 0 {
				t.Errorf("hour %d: never open", n)
			}
		default:
			if len(days[n]) > 0 {
				t.Errorf("hour %d needs no lean", n)
			}
		}
	}
}

// TestFerry boards at the wrong moment, too, and looks a little askew.
func TestFerry(t *testing.T) {
	for _, step := range []float64{45, 55, 60, 63} {
		b := start(t, 1)
		b.g.Place(118, 14, 72.5, step, MaxLean, -0.05, 0.6, 78)
		b.to(152, 72.5)
	}
}

// TestWholeGame plays from the title to the next year with nothing but
// Input.
func TestWholeGame(t *testing.T) {
	t.Parallel()
	b := start(t, 2)
	for _, n := range []int{3, 1, 9, 12, 6, 2, 11, 4, 8, 10, 5, 7} {
		b.step(Input{Home: true, Level: true})
		ways[n](b)
		b.found(n)
	}
	if b.g.Mode != Finale {
		t.Fatal("twelve hours, no finale")
	}
	ticks, heard := map[int]bool{}, map[Kind]int{}
	for i := 0; b.g.Mode == Finale; i++ {
		b.g.Step(Input{})
		for _, e := range b.g.Events {
			if heard[e.Kind]++; e.Kind == Tick {
				ticks[e.N] = true
			}
		}
		if i > 120*TPS {
			t.Fatal("the finale doesn't end")
		}
	}
	if len(ticks) < world.T-2 || heard[Midnight] != 1 || heard[Burst] < 10 {
		t.Errorf("finale: %d of %d steps of the tune, %d midnights, %d bursts", len(ticks), world.T, heard[Midnight], heard[Burst])
	}
	at := b.g.T
	for range 2 * TPS {
		b.step(Input{Wind: -1})
	}
	if b.g.T > at-20 {
		t.Errorf("can't wind time: %v, then %v", at, b.g.T)
	}
	kept := b.g.Keep()
	b.step(Input{NewYear: true})
	if b.g.Seed != 3 || b.g.Count() != 0 || b.g.Whole {
		t.Error("no new year")
	}
	if b.g.Restore(kept); b.g.Count() != 12 {
		t.Error("nothing kept")
	}
}
