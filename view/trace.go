package view

import (
	"math"
	"math/bits"

	"leanyear/world"
)

type vec [3]float64

func (a vec) add(b vec) vec     { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec) mul(k float64) vec { return vec{a[0] * k, a[1] * k, a[2] * k} }
func (a vec) dot(b vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec) along(d vec, u float64) vec {
	return vec{a[0] + d[0]*u, a[1] + d[1]*u, a[2] + d[2]*u}
}

// ray is a straight line through the four axes: x, z and t move with it at
// their own rates, and so the slice of the year it runs through may lean.
type ray struct {
	o, d   vec
	t0, dt float64
}

func (r *ray) t(u float64) float64 { return r.t0 + r.dt*u }

type face uint8

const (
	none  face = iota
	xFace      // entered along x
	zFace      // along z
	tFace      // along time: a cut through something about to change
	top
	bottom
	inside // the ray began in there
)

type hit struct {
	u          float64
	x, y, z, t int
	face       face
}

const (
	ceiling = 62.0 // nothing is higher
	far     = 1e9
)

// trace finds the first voxel along the ray between from and to. keep, if
// given, masks columns by (x, z): what it leaves out is seen through.
func (v *View) trace(r *ray, from, to float64, keep []uint64) (h hit) {
	h.u = far
	// clip to the block
	u0, u1, ax := from, to, inside
	clip := func(o, d, lo, hi float64, f face) bool {
		if d == 0 {
			return o >= lo && o < hi
		}
		a, b := (lo-o)/d, (hi-o)/d
		if a > b {
			a, b = b, a
		}
		if a > u0 {
			u0, ax = a, f
		}
		u1 = min(u1, b)
		return u0 < u1
	}
	if !clip(r.o[0], r.d[0], 0, world.WX, xFace) || !clip(r.o[2], r.d[2], 0, world.WZ, zFace) ||
		!clip(r.t0, r.dt, 0, world.T, tFace) || !clip(r.o[1], r.d[1], 0, ceiling, top) {
		return h
	}

	// three axes to step along: x, z, t
	o := [3]float64{r.o[0], r.o[2], r.t0}
	d := [3]float64{r.d[0], r.d[2], r.dt}
	size := [3]int{world.WX, world.WZ, world.T}
	var inv, long [3]float64
	var step [3]int
	for i, c := range d {
		switch {
		case c > 1e-9:
			inv[i], step[i] = 1/c, 1
		case c < -1e-9:
			inv[i], step[i] = 1/c, -1
		}
		long[i] = math.Abs(inv[i])
	}
	oy, dy := r.o[1], r.d[1]
	if math.Abs(dy) < 1e-9 {
		dy = -1e-9
	}
	iy := 1 / dy
	mask, tops := v.W.Mask, v.W.Top

	// blocks
	var b [3]int
	var bn [3]float64
	for i := range 3 {
		b[i] = min(size[i]-1, max(0, int(o[i]+d[i]*u0))) >> world.Shift
		bn[i] = far
		if step[i] != 0 {
			bn[i] = (float64((b[i]+(step[i]+1)/2)*world.Block) - o[i]) * inv[i]
		}
	}
	faces := [3]face{xFace, zFace, tFace}
	const many = world.Tall / world.Block
	high, fresh := v.W.High, true
	for {
		if fresh {
			// over a tall block in one go, if the ray stays above it
			fresh = false
			q := [3]int{b[0] / many, b[1] / many, b[2] / many}
			lid := float64(high[(q[2]*world.HZ+q[1])*world.HX+q[0]])
			ue, a := far, 0
			for i := range 3 {
				if step[i] != 0 {
					if n := (float64((q[i]+(step[i]+1)/2)*world.Tall) - o[i]) * inv[i]; n < ue {
						ue, a = n, i
					}
				}
			}
			if dy < 0 && oy+dy*ue > lid || dy > 0 && oy+dy*u0 > lid {
				if ue >= u1 {
					return h
				}
				u0, ax, fresh = ue, faces[a], true
				for i := range 3 {
					if i == a {
						b[i] = q[i]*many + many
						if step[i] < 0 {
							b[i] -= many + 1
						}
						if uint(b[i]) >= uint(size[i]/world.Block) {
							return h
						}
					} else {
						b[i] = min(q[i]*many+many-1, max(q[i]*many, int(o[i]+d[i]*u0)>>world.Shift))
					}
					if step[i] != 0 {
						bn[i] = (float64((b[i]+(step[i]+1)/2)*world.Block) - o[i]) * inv[i]
					}
				}
				continue
			}
		}
		// where the block ends
		ba := 0
		if bn[1] < bn[ba] {
			ba = 1
		}
		if bn[2] < bn[ba] {
			ba = 2
		}
		ue := min(u1, bn[ba])
		block := (b[2]*world.BZ+b[1])*world.BX + b[0]
		lid := float64(tops[block])
		if dy < 0 && oy+dy*u0 > lid+0.01 {
			u0 = (lid + 0.01 - oy) * iy // nothing above that
		} else if dy > 0 && oy+dy*u0 >= lid {
			u0 = ue
		}
		if u0 < ue {
			var c [3]int
			var n [3]float64
			for i := range 3 {
				c[i] = min(b[i]*world.Block+world.Block-1, max(b[i]*world.Block, int(o[i]+d[i]*u0)))
				n[i] = far
				if step[i] != 0 {
					n[i] = (float64(c[i]+(step[i]+1)/2) - o[i]) * inv[i]
				}
			}
			cells := (*[world.Cells]uint64)(mask[block*world.Cells:])
			u := u0
			for {
				a := 0
				if n[1] < n[a] {
					a = 1
				}
				if n[2] < n[a] {
					a = 2
				}
				next := min(ue, n[a])
				m := cells[(c[2]&3*4+c[1]&3)*4+c[0]&3]
				if keep != nil {
					m &= keep[c[1]*world.WX+c[0]]
				}
				if m != 0 {
					ya, yb := oy+dy*u, oy+dy*next
					if dy < 0 {
						ia, ib := int(ya), int(yb)
						if yb < 0 {
							ib = 0
						}
						if ia > 63 {
							ia = 63
						}
						if s := m << (63 - uint(ia)); s != 0 {
							y := ia - bits.LeadingZeros64(s)
							if y >= ib {
								h.x, h.y, h.z, h.t = c[0], y, c[1], c[2]
								if y == ia {
									h.u, h.face = u, ax
								} else {
									h.u, h.face = (float64(y+1)-oy)*iy, top
								}
								return h
							}
						}
					} else {
						ia, ib := int(ya), int(yb)
						if ib > 63 {
							ib = 63
						}
						if ia <= 63 {
							if s := m >> uint(ia); s != 0 {
								y := ia + bits.TrailingZeros64(s)
								if y <= ib {
									h.x, h.y, h.z, h.t = c[0], y, c[1], c[2]
									if y == ia {
										h.u, h.face = u, ax
									} else {
										h.u, h.face = (float64(y)-oy)*iy, bottom
									}
									return h
								}
							}
						}
					}
				}
				if n[a] >= ue {
					break
				}
				u = n[a]
				if c[a] += step[a]; c[a]>>world.Shift != b[a] {
					break // rounding: the next block has it
				}
				ax = faces[a]
				n[a] += long[a]
			}
		}
		if bn[ba] >= u1 {
			return h
		}
		u0 = bn[ba]
		ax = faces[ba]
		was := b[ba]
		b[ba] += step[ba]
		fresh = (was^b[ba])&^(many-1) != 0
		if uint(b[ba]) >= uint(size[ba]>>world.Shift) {
			return h
		}
		bn[ba] += world.Block * long[ba]
	}
}

// blocked says whether anything stands between a point and the sun at one
// moment of time.
func (v *View) blocked(p, dir vec, t int, keep []uint64) bool {
	r := ray{o: p, d: dir, t0: float64(t) + 0.5}
	return v.trace(&r, 0, 70, keep).face != none
}
