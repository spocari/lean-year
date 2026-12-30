// Package world holds the island: a 4D block of voxels, three axes of space
// and one of time. One step along time is about two days; the whole block is
// one year, March 1 to December 31.
package world

import "math/bits"

// Size of the block. X points east, Z south, Y up.
const (
	WX = 176
	WZ = 144
	H  = 64
	T  = 160

	// Sea is the height of the water. Below it, all that is not solid is sea.
	Sea = 12
)

// World is the finished block. Columns repeat a lot along time, so each
// (t, z, x) keeps a bit mask and the number of a shared column of materials.
type World struct {
	Mask []uint64 // one bit per height, by Spot
	col  []uint32
	mats []Mat // H per shared column

	// Top is the highest solid voxel + 1 in blocks of Block steps along x,
	// z and t.
	Top []uint8
	// High is the same for blocks of Tall steps.
	High []uint8

	Hours  []Hour
	Lamps  []Lamp
	glow   []float32
	Ground [WZ][WX]uint8 // bare ground, without anything built or grown
}

// Blocks of the Top grid.
const (
	Shift = 2
	Block = 1 << Shift
	Cells = Block * Block * Block // columns in a block

	Tall = 16
	HX   = WX / Tall
	HZ   = WZ / Tall
	HT   = T / Tall
	BX   = WX / Block
	BZ   = WZ / Block
	BT   = T / Block
)

// Hour is a lost hour: a small gold clock at a place and a stretch of time.
type Hour struct {
	N       int // 1 to 12
	X, Y, Z float64
	T0, T1  float64
	Hint    string
}

// Lamp is a light at a place, lit from T0 to T1.
type Lamp struct {
	X, Y, Z float64
	R       float64
	T0, T1  float64
}

// Index is where a column stands in Mask.
func Index(x, z, t int) int { return (t*WZ+z)*WX + x }

// Spot is where a column stands in Mask: block by block, so that what is
// near in any direction is near in memory.
func Spot(x, z, t int) int {
	const m = Block - 1
	return ((t>>Shift*BZ+z>>Shift)*BX+x>>Shift)<<(3*Shift) | (t&m)<<(2*Shift) | (z&m)<<Shift | x&m
}

// In says whether a column is inside the block.
func In(x, z, t int) bool {
	return uint(x) < WX && uint(z) < WZ && uint(t) < T
}

// At is the material of a voxel; Air outside the block.
func (w *World) At(x, y, z, t int) Mat {
	if !In(x, z, t) || uint(y) >= H {
		return Air
	}
	return w.Column(Index(x, z, t))[y]
}

// Column is the materials of a column, bottom first.
func (w *World) Column(i int) []Mat {
	c := int(w.col[i]) * H
	return w.mats[c : c+H : c+H]
}

// Solid says whether a voxel stops a walker.
func (w *World) Solid(x, y, z, t int) bool { return w.At(x, y, z, t).Solid() }

// Floor is the height of the first free spot at or below y, -1 for none.
func (w *World) Floor(x, y, z, t int) int {
	if !In(x, z, t) {
		return -1
	}
	c := w.Column(Index(x, z, t))
	for y = min(y, H) - 1; y >= 0; y-- {
		if c[y].Solid() {
			return y + 1
		}
	}
	return -1
}

// Glow cells: lamp light in coarse blocks, blended when read.
const (
	gs  = 4 // voxels a cell
	gt  = 8 // steps a cell
	gx  = WX/gs + 1
	gy  = H/gs + 1
	gz  = WZ/gs + 1
	gtn = T/gt + 1
)

// Glow is the lamp light at a point.
func (w *World) Glow(x, y, z, t float64) float64 {
	x, y, z, t = x/gs, y/gs, z/gs, t/gt
	if x < 0 || y < 0 || z < 0 || t < 0 || x >= gx-1 || y >= gy-1 || z >= gz-1 || t >= gtn {
		return 0
	}
	ix, iy, iz, it := int(x), int(y), int(z), int(t)
	fx, fy, fz := float32(x)-float32(ix), float32(y)-float32(iy), float32(z)-float32(iz)
	i := ((it*gz+iz)*gy+iy)*gx + ix
	g := w.glow
	lerp := func(a, b, f float32) float32 { return a + (b-a)*f }
	a := lerp(lerp(g[i], g[i+1], fx), lerp(g[i+gx], g[i+gx+1], fx), fy)
	i += gx * gy
	b := lerp(lerp(g[i], g[i+1], fx), lerp(g[i+gx], g[i+gx+1], fx), fy)
	return float64(lerp(a, b, fz))
}

func (w *World) bakeGlow() {
	w.glow = make([]float32, gx*gy*gz*gtn)
	for _, l := range w.Lamps {
		x0, x1 := max(0, int((l.X-l.R)/gs)), min(gx-1, int((l.X+l.R)/gs)+1)
		y0, y1 := max(0, int((l.Y-l.R)/gs)), min(gy-1, int((l.Y+l.R)/gs)+1)
		z0, z1 := max(0, int((l.Z-l.R)/gs)), min(gz-1, int((l.Z+l.R)/gs)+1)
		for it := range gtn {
			at := float64(it*gt + gt/2)
			if at < l.T0 || at > l.T1 {
				continue
			}
			for iz := z0; iz <= z1; iz++ {
				for iy := y0; iy <= y1; iy++ {
					for ix := x0; ix <= x1; ix++ {
						dx, dy, dz := float64(ix*gs)-l.X, float64(iy*gs)-l.Y, float64(iz*gs)-l.Z
						q := 1 - (dx*dx+dy*dy+dz*dz)/(l.R*l.R)
						if q > 0 {
							w.glow[((it*gz+iz)*gy+iy)*gx+ix] += float32(q * q)
						}
					}
				}
			}
		}
	}
}

func (w *World) bakeTop() {
	w.Top, w.High = make([]uint8, BX*BZ*BT), make([]uint8, HX*HZ*HT)
	for t := range T {
		for z := range WZ {
			b := (t/Block*BZ + z/Block) * BX
			for x := range WX {
				h := uint8(bits.Len64(w.Mask[Spot(x, z, t)]))
				if k := b + x/Block; h > w.Top[k] {
					w.Top[k] = h
				}
				if k := (t/Tall*HZ+z/Tall)*HX + x/Tall; h > w.High[k] {
					w.High[k] = h
				}
			}
		}
	}
}
