package world

import "math"

func hash(a, b, c, d int) uint32 {
	h := uint32(a)*0x9E3779B1 ^ uint32(b)*0x85EBCA77 ^ uint32(c)*0xC2B2AE3D ^ uint32(d)*0x27D4EB2F
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	h *= 0x297A2D39
	return h ^ h>>15
}

// Chance is a fixed number from 0 to 1 for a place.
func Chance(a, b, c, d int) float64 { return float64(hash(a, b, c, d)) / (1 << 32) }

func smooth(v float64) float64 {
	v = min(1, max(0, v))
	return v * v * (3 - 2*v)
}

func lerp(a, b, f float64) float64 { return a + (b-a)*f }

// noise is smooth noise from 0 to 1.
func noise(x, z float64, seed int) float64 {
	fx, fz := math.Floor(x), math.Floor(z)
	ix, iz := int(fx), int(fz)
	sx, sz := smooth(x-fx), smooth(z-fz)
	return lerp(
		lerp(Chance(ix, iz, seed, 7), Chance(ix+1, iz, seed, 7), sx),
		lerp(Chance(ix, iz+1, seed, 7), Chance(ix+1, iz+1, seed, 7), sx), sz)
}

// oval is how deep a point lies in an ellipse, in voxels; negative outside.
func oval(x, z, cx, cz, rx, rz float64) float64 {
	return (1 - math.Hypot((x-cx)/rx, (z-cz)/rz)) * min(rx, rz)
}

// Places of the island that more than one part of it needs to know.
const (
	meadow = 15 // height of the flat land

	summit = 36
	mesa   = 30
	brim   = 19 // of the lake
	bed    = 13

	towerX, towerZ, towerW = 70, 60, 13
	towerTop               = 55
	towerT0, towerT1       = 16, 156
)

// land is how far inland a point is, in voxels; negative at sea.
func land(x, z float64, seed int) float64 {
	d := oval(x, z, 72, 72, 45, 38)
	d = min(d, -oval(x, z, 72, 113, 21, 15)) // the bay
	for _, o := range [][4]float64{
		{72, 34, 27, 20},  // mountain
		{25, 40, 14, 12},  // balloon field
		{36, 50, 15, 12},  // and the way there
		{108, 46, 16, 16}, // mesa
		{107, 104, 10, 15},
	} {
		d = max(d, oval(x, z, o[0], o[1], o[2], o[3]))
	}
	if z > 58 && z < 100 { // the strait before the west bluff
		d = min(d, math.Abs(x-26)*1.3-4.5)
	}
	d += (noise(x/9, z/9, seed) - 0.5) * 4
	d = max(d,
		oval(x, z, 14, 78, 9, 13),
		oval(x, z, 72, 114, 5.5, 5.5),
		oval(x, z, 160, 72, 9, 9),
		oval(x, z, 156, 113, 9, 8))
	return d
}

// ground is the bare height of the land, the same all year.
func ground(x, z int, seed int) int {
	fx, fz := float64(x)+0.5, float64(z)+0.5
	d := land(fx, fz, seed)
	var h float64
	switch {
	case d < 0:
		h = max(3, Sea+d*0.8)
	case d < 5:
		h = Sea + 0.6 + d*0.6
	default:
		h = meadow
		if noise(fx/11, fz/11, seed+1) > 0.72 && !built(x, z, 3) {
			h++
		}
	}
	if d < 0 && z > 58 && z < 100 && x > 22 && x < 30 {
		h = min(h, 8) // no wading through the strait, and no way out of it
	}
	// lake hill
	if r := math.Hypot((fx-96.5)/16, (fz-88.5)/14); r < 1 {
		h = max(h, meadow+(brim-meadow)*min(1, (1-r)*3.2))
	}
	if r := math.Hypot(fx-96.5, fz-88.5); r < 9 {
		h = min(h, max(bed, bed+(r-2)*0.95))
	}
	// mesa: a wall all round
	if q := math.Pow(math.Abs(fx-108)/10, 4) + math.Pow(math.Abs(fz-44.5)/8.5, 4); q < 1 {
		h = mesa
	}
	// mountain
	r := math.Hypot((fx-72)/22, (fz-34)/15) + (noise(fx/5, fz/5, seed+2)-0.5)*0.08
	if r < 1 {
		h = max(h, meadow+5+(summit-meadow-5)*smooth((1-r)/0.25))
		if p := 1 - math.Hypot((fx-82)/9, (fz-25)/6); p > 0 { // the peak
			h = max(h, summit+18*p*p+4*p+3*noise(fx/2, fz/2, seed+3)*min(1, p*4))
		}
	}
	return int(h)
}

type rect struct{ x0, z0, x1, z1 int }

// sites are kept free of trees and bumps.
var sites = []rect{
	{towerX - 4, towerZ - 4, towerX + towerW + 4, 98}, // tower, start
	{56, 76, 78, 88},     // barn and its drift
	{39, 80, 57, 96},     // garden
	{104, 52, 113, 64},   // sunflower
	{12, 30, 52, 46},     // balloon
	{56, 28, 64, 60},     // tunnel
	{80, 69, 122, 76},    // road to the ferry
	{28, 72, 42, 84},     // oak
	{6, 72, 22, 84},      // bluff
	{84, 76, 109, 101},   // lake
	{103, 108, 114, 124}, // whale pier
	{152, 106, 162, 124},
	{150, 64, 170, 80},
	{66, 108, 79, 121},
	{57, 26, 78, 42},   // summit
	{102, 38, 114, 53}, // mesa
}

func built(x, z, m int) bool {
	for _, r := range sites {
		if x >= r.x0-m && x < r.x1+m && z >= r.z0-m && z < r.z1+m {
			return true
		}
	}
	for _, h := range houses {
		if x >= h.x-m && x < h.x+h.w+m && z >= h.z-m && z < h.z+h.d+m {
			return true
		}
	}
	return false
}
