package view

import (
	"math"

	"leanyear/world"
)

// rgb is linear light.
type rgb [3]float32

func (a rgb) mul(k float32) rgb { return rgb{a[0] * k, a[1] * k, a[2] * k} }
func (a rgb) add(b rgb) rgb     { return rgb{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a rgb) by(b rgb) rgb      { return rgb{a[0] * b[0], a[1] * b[1], a[2] * b[2]} }
func (a rgb) mix(b rgb, f float32) rgb {
	return rgb{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f, a[2] + (b[2]-a[2])*f}
}

// hex is a colour as painters write it.
func hex(v uint32) rgb {
	f := func(b uint32) float32 { return float32(math.Pow(float64(b&255)/255, 2.2)) }
	return rgb{f(v >> 16), f(v >> 8), f(v)}
}

// key is a colour at a step of the year.
type key struct {
	t float64
	c uint32
}

// steps is a table with a colour for every step, and one more to blend to.
type steps [world.T + 1]rgb

func (s *steps) at(t float64) rgb {
	t = min(world.T-0.001, max(0, t))
	i := int(t)
	return s[i].mix(s[i+1], float32(t-float64(i)))
}

func over(gain func(t float64) float64, keys ...key) (s steps) {
	for i := range s {
		t, k := float64(i), 0
		for k+1 < len(keys) && keys[k+1].t <= t {
			k++
		}
		c := hex(keys[k].c)
		if k+1 < len(keys) && t > keys[k].t {
			c = c.mix(hex(keys[k+1].c), float32((t-keys[k].t)/(keys[k+1].t-keys[k].t)))
		}
		if gain != nil {
			c = c.mul(float32(gain(t)))
		}
		s[i] = c
	}
	return s
}

// curve blends numbers given at steps of the year.
func curve(kv ...float64) func(t float64) float64 {
	return func(t float64) float64 {
		for i := 2; i < len(kv); i += 2 {
			if t < kv[i] {
				f := max(0, (t-kv[i-2])/(kv[i]-kv[i-2]))
				return kv[i-1] + (kv[i+1]-kv[i-1])*f
			}
		}
		return kv[len(kv)-1]
	}
}

// The light of the year: dawn in March, noon in July, sunset in November,
// night in December.
var (
	sunLight = over(curve(0, 1.45, 25, 1.6, 70, 1.65, 105, 1.75, 120, 1.4, 129, 0.25, 137, 0.5, 160, 0.46),
		key{0, 0xffb090}, key{25, 0xffe6c0}, key{70, 0xfff2d6}, key{104, 0xffb868}, key{121, 0xff7448}, key{132, 0x8fa4ff}, key{160, 0x9ab6ff})
	skyLight = over(curve(0, 0.62, 25, 0.62, 70, 0.6, 105, 0.55, 122, 0.5, 137, 0.55, 160, 0.5),
		key{0, 0x9d8cc4}, key{25, 0xa4c4ea}, key{70, 0xa8cdf2}, key{105, 0xb49cba}, key{122, 0x7a66a8}, key{137, 0x4256a0}, key{160, 0x3c50a0})
	earthLight = over(curve(0, 0.35, 70, 0.42, 122, 0.3, 137, 0.3, 160, 0.3),
		key{0, 0xa07a70}, key{70, 0x90a070}, key{110, 0xb07a50}, key{137, 0x303a68}, key{160, 0x303a68})
	zenith = over(nil,
		key{0, 0x6d7ac6}, key{25, 0x5c9ce2}, key{70, 0x3a88dc}, key{105, 0x6478bc}, key{122, 0x3a3676}, key{136, 0x0d1438}, key{160, 0x0a1030})
	horizon = over(nil,
		key{0, 0xffc4b8}, key{25, 0xd8ecf4}, key{70, 0xbfe4f6}, key{104, 0xffd294}, key{122, 0xff8a66}, key{136, 0x31407e}, key{160, 0x2a3874})
	deep = over(nil,
		key{0, 0x3b5f92}, key{25, 0x1f6ea6}, key{70, 0x126cae}, key{105, 0x2d5a86}, key{122, 0x33386c}, key{136, 0x0f1e46}, key{160, 0x0c1a40})
	shallow = over(nil,
		key{0, 0x86b4bc}, key{25, 0x5cc8c0}, key{70, 0x4cd6c8}, key{105, 0x86b89c}, key{122, 0x8a6f90}, key{136, 0x2a5878}, key{160, 0x245070})
)

// sunDirs point to the sun, or to the moon.
var sunDirs = func() (d [world.T + 1][3]float64) {
	az := curve(0, 100, 25, 130, 70, 165, 105, 235, 123, 262, 130, 150, 160, 205) // compass degrees
	el := curve(0, 20, 25, 42, 70, 62, 105, 32, 123, 14, 130, 40, 160, 52)
	for i := range d {
		a, e := az(float64(i))*math.Pi/180, el(float64(i))*math.Pi/180
		d[i] = [3]float64{math.Sin(a) * math.Cos(e), math.Sin(e), -math.Cos(a) * math.Cos(e)}
	}
	return d
}()

// paint is the colour of every material at every step.
var paint = func() (p [world.Mats]steps) {
	still := func(m world.Mat, c uint32) { p[m] = over(nil, key{0, c}) }
	p[world.Grass] = over(nil, key{0, 0xa9ad6c}, key{14, 0x93c95c}, key{45, 0x67b24a}, key{85, 0x7fae46}, key{106, 0xb99c4a}, key{126, 0x8d7a4e}, key{160, 0x7c7460})
	p[world.LeafA] = over(nil, key{0, 0xffd0e0}, key{20, 0xff9cc2}, key{36, 0xf0b0b8}, key{44, 0x8ed070}, key{82, 0x46a04c}, key{98, 0xdc5a30}, key{120, 0xb8302a})
	p[world.LeafB] = over(nil, key{0, 0xb6dd7a}, key{25, 0x8fd45a}, key{70, 0x3f9644}, key{88, 0x5a9a40}, key{100, 0xe88c2c}, key{120, 0xc2601e})
	p[world.LeafC] = over(nil, key{0, 0xd2e68c}, key{30, 0xa6da62}, key{75, 0x58a63e}, key{88, 0x98b03c}, key{100, 0xf4cc34}, key{120, 0xd29c22})
	p[world.Hedge] = over(nil, key{0, 0x7ab04a}, key{80, 0x3b8640}, key{110, 0x64742f}, key{160, 0x40603a})
	p[world.Wheat] = over(nil, key{34, 0x96cc5a}, key{58, 0xb8c850}, key{74, 0xf2c94e}, key{104, 0xe0a840})
	p[world.Pond] = over(nil, key{0, 0x4fa0b0}, key{70, 0x3cb4c4}, key{120, 0x5a7090}, key{136, 0x1c3c60})
	p[world.Pine] = over(nil, key{0, 0x4a8a5a}, key{70, 0x2f7a4c}, key{160, 0x2c5f4c})
	still(world.Dirt, 0x8a5f42)
	still(world.Stone, 0x7d7a82)
	still(world.Rock, 0x9a8f88)
	still(world.Sand, 0xecd6a0)
	still(world.Snow, 0xf2f6ff)
	still(world.Ice, 0xa8dcf0)
	still(world.Path, 0xd2b48a)
	still(world.Trunk, 0x7a5540)
	still(world.Wall, 0xf4e6cc)
	still(world.Brick, 0xcf9a78)
	still(world.Timber, 0x8c6040)
	still(world.Plank, 0xc08d5a)
	still(world.RoofA, 0xd0573f)
	still(world.RoofB, 0x4f7aa0)
	still(world.Glass, 0x6f98b4)
	still(world.Dial, 0xfff4da)
	still(world.Hand, 0x2a2430)
	still(world.Lamplight, 0xfff0c0)
	still(world.Iron, 0x3e3c4a)
	still(world.Gold, 0xffc53d)
	still(world.Ore, 0x58d8d0)
	still(world.Rubble, 0x8c8078)
	still(world.Stalk, 0x6fae3e)
	still(world.Petal, 0xffc928)
	still(world.Heart, 0x8a5228)
	still(world.Pumpkin, 0xf0832a)
	still(world.Flower, 0xffffff)
	still(world.Wool, 0xfaf4ea)
	still(world.Face, 0x54424a)
	still(world.CoatA, 0x3f78b8)
	still(world.CoatB, 0x8a4aa0)
	still(world.Whale, 0x4a6a94)
	still(world.Belly, 0xd6e2ea)
	still(world.ClothA, 0xf0503c)
	still(world.ClothB, 0xffc23c)
	still(world.Wicker, 0xb98748)
	still(world.Rope, 0xd8c49a)
	still(world.White, 0xf8f2e8)
	still(world.Red, 0xd0443a)
	still(world.Coal, 0x2c2a30)
	return p
}()

var flowers = [4]rgb{hex(0xff6a8a), hex(0xffd84a), hex(0xffffff), hex(0xa884ff)}

// shine is the light a material gives by itself.
func shine(m world.Mat, t float64) float32 {
	night := float32(0)
	switch {
	case t > 124:
		night = 1
	case t > 108:
		night = float32(t-108) / 16
	case t < 8:
		night = float32(8-t) / 8
	}
	switch m {
	case world.Lamplight:
		return 0.3 + 2.0*night
	case world.Glass:
		return 1.7 * night
	case world.Dial:
		return 0.55 * night
	case world.Ore:
		return 0.7
	case world.Gold:
		return 0.35
	}
	return 0
}

var lampColor = hex(0xffb45a).mul(1.15)
