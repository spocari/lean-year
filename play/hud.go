package play

import (
	_ "embed"
	"fmt"
	"strings"

	"leanyear/view"
	"leanyear/world"
)

//go:embed font.txt
var fontText string

// glyphs are 5 by 8, a byte a row.
var glyphs = func() map[rune][8]uint8 {
	m := map[rune][8]uint8{}
	lines := strings.Split(strings.ReplaceAll(strings.TrimRight(fontText, "\r\n"), "\r", ""), "\n")
	for i := 0; i+8 < len(lines); i += 9 {
		for k, r := range []rune(lines[i]) {
			var g [8]uint8
			for y := range g {
				row := lines[i+1+y]
				for x := range 5 {
					if j := k*6 + x; j < len(row) && row[j] == '#' {
						g[y] |= 1 << x
					}
				}
			}
			m[r] = g
		}
	}
	return m
}()

type canvas struct {
	pix  []byte
	w, h int
	k    int // size of a dot of the font
}

type color [4]uint8

var (
	cream = color{255, 246, 226, 255}
	gold  = color{255, 202, 84, 255}
	dim   = color{214, 206, 222, 170}
	ink   = color{18, 14, 34, 200}
)

func (c *canvas) dot(x, y int, q color) {
	if uint(x) >= uint(c.w) || uint(y) >= uint(c.h) {
		return
	}
	p := c.pix[(y*c.w+x)*4:]
	a := int(q[3])
	for i := range 3 {
		p[i] = uint8((int(p[i])*(255-a) + int(q[i])*a) / 255)
	}
}

func (c *canvas) box(x0, y0, x1, y1 int, q color) {
	for y := max(0, y0); y < min(c.h, y1); y++ {
		for x := max(0, x0); x < min(c.w, x1); x++ {
			c.dot(x, y, q)
		}
	}
}

func (c *canvas) width(s string) int { return len([]rune(s))*6*c.k - c.k }

// text writes s with its top left at x, y, on a dark edge.
func (c *canvas) text(x, y int, s string, q color) {
	edge := ink
	edge[3] = uint8(int(ink[3]) * int(q[3]) / 255)
	for pass := range 2 {
		at := x
		for _, r := range s {
			g := glyphs[r]
			for gy, row := range g {
				for gx := range 5 {
					if row>>gx&1 == 0 {
						continue
					}
					px, py := at+gx*c.k, y+gy*c.k
					if pass == 0 {
						c.box(px-1, py-1, px+c.k+1, py+c.k+1, edge)
					} else {
						c.box(px, py, px+c.k, py+c.k, q)
					}
				}
			}
			at += 6 * c.k
		}
	}
}

func (c *canvas) middle(x, y int, s string, q color) { c.text(x-c.width(s)/2, y, s, q) }

var months = []struct {
	name string
	days int
}{{"March", 31}, {"April", 30}, {"May", 31}, {"June", 30}, {"July", 31}, {"August", 31}, {"September", 30}, {"October", 31}, {"November", 30}, {"December", 31}}

const days = 306

// Date is the day of a step of the year.
func Date(t float64) string {
	d := min(days-1, max(0, int(t*days/world.T)))
	for _, m := range months {
		if d < m.days {
			return fmt.Sprintf("%s %d", m.name, d+1)
		}
		d -= m.days
	}
	return ""
}

func fade(q color, f float64) color {
	q[3] = uint8(float64(q[3]) * min(1, max(0, f)))
	return q
}

// HUD writes on a finished picture.
func (g *Game) HUD(s *view.Scene, pix []byte, w, h int) {
	c := &canvas{pix, w, h, max(1, (h+90)/360)}
	k := c.k
	if g.Mode == Title {
		c.k = 5 * k
		c.middle(w/2, h/2-34*k, "LEAN YEAR", cream)
		c.k = k
		c.middle(w/2, h/2+16*k, "a year is a place", gold)
		if int(g.clock*1.6)%3 != 0 {
			c.middle(w/2, h-34*k, "press any key", cream)
		}
		g.ruler(c, s)
		return
	}
	if g.Mode == Finale {
		g.ruler(c, s)
		if g.finale > sweep+1.5 {
			c.k = 3 * k
			c.middle(w/2, 40*k, "HAPPY NEW YEAR", gold)
			c.k = k
		}
		return
	}
	if g.hide {
		return
	}
	g.ruler(c, s)

	// the hours found
	n := 0
	for i := 1; i <= 12; i++ {
		s, q := Roman(i), fade(dim, 0.55)
		if g.Got[i] {
			q = gold
		}
		if g.Got[i] || g.hints {
			c.text(8*k+n, h-14*k, s, q)
			n += c.width(s) + 7*k
		}
	}
	if n == 0 && g.lesson >= len(lessons) {
		c.text(8*k, h-14*k, "0 of 12", dim)
	}

	if g.toastAge < 3.2 {
		c.k = 2 * k
		c.middle(w/2, h/4, g.toast, fade(gold, 3.2-g.toastAge))
		c.k = k
	}
	if g.lesson < len(lessons) && !g.hints {
		c.middle(w/2, h-30*k, lessons[g.lesson], fade(cream, g.lessonAge*2))
	}
	if g.hints {
		g.panel(c)
	}
}

// ruler shows which part of the picture is when.
func (g *Game) ruler(c *canvas, s *view.Scene) {
	w, h, k := float64(c.w), float64(c.h), c.k
	y := 18 * k
	lean := s.Lean
	if lean < 0 {
		lean = -lean
	}
	if lean > 0.01 {
		a, b := s.Column(0, w, h), s.Column(world.T, w, h)
		c.box(int(max(-1, min(a, b))), y, int(min(w+1, max(a, b))), y+k, fade(cream, lean*6))
		d := 0
		for i := 0; i <= len(months); i++ {
			x := s.Column(float64(d)*world.T/days, w, h)
			if x > -50 && x < w+50 {
				c.box(int(x), y-4*k, int(x)+k, y+k, fade(cream, lean*6))
			}
			if i == len(months) {
				break
			}
			next := s.Column(float64(d+months[i].days)*world.T/days, w, h)
			if mid := (x + next) / 2; mid > -40 && mid < w+40 {
				name := months[i].name
				if room := next - x; room < 0 && -room < float64(c.width(name)+4) || room >= 0 && room < float64(c.width(name)+4) {
					name = name[:3]
				}
				c.middle(int(mid), y-13*k, name, fade(cream, lean*6))
			}
			d += months[i].days
		}
	}
	if g.Mode == Title {
		return
	}
	x := c.w / 2
	for i := range 4 { // the needle
		c.box(x-3*k+i*k, y+(2+i)*k, x+4*k-i*k, y+(3+i)*k, gold)
	}
	c.middle(x, y+9*k, Date(g.T), gold)
}

func (g *Game) panel(c *canvas) {
	k := c.k
	wide := 0
	for _, h := range g.W.Hours {
		wide = max(wide, c.width(h.Hint))
	}
	wide += 36 * k
	if wide > c.w-8*k && k > 1 {
		c.k, k = 1, 1
		wide = 0
		for _, h := range g.W.Hours {
			wide = max(wide, c.width(h.Hint))
		}
		wide += 36
	}
	x, y := (c.w-wide)/2, 44*k
	c.box(x-8*k, y-8*k, x+wide+8*k, y+12*14*k+20*k, color{14, 11, 30, 190})
	for i, h := range g.W.Hours {
		q, hint := cream, h.Hint
		if g.Got[h.N] {
			q, hint = fade(gold, 0.6), "found"
		}
		c.text(x, y+i*14*k, Roman(h.N), gold)
		c.text(x+34*k, y+i*14*k, hint, q)
	}
	c.text(x, y+12*14*k+6*k, "Drag, arrows: look   + -: zoom   Space: level   Home: start again   H: hide text", fade(dim, 0.9))
}
