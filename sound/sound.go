// Package sound makes everything there is to hear, note by note.
package sound

import (
	"encoding/binary"
	"math"
	"sync"
)

// Rate is samples a second.
const Rate = 48000

// Synth is an endless stream of stereo 32-bit floats. Its methods may be
// called while it is being read.
type Synth struct {
	mu     sync.Mutex
	voices []*voice
	year   float64
	muted  bool
	vol    float64
	rnd    uint32
	n      int
	chirp  int
	rev    reverb

	surf, wind1, wind2 float64
}

// New is a quiet synth.
func New() *Synth { return &Synth{rnd: 2463534242, vol: 1, year: 60} }

// voice is one sound: some sines, some noise, both fading.
type voice struct {
	wait     int // samples until it starts
	age      int
	part     [4]struct{ ph, inc, amp, fade float64 }
	bend     float64 // of the pitch, a sample
	noise    float64
	nfade    float64
	lp, low  float64 // noise filter: how much passes, and its state
	attack   float64
	pan, wet float64
}

func (s *Synth) rand() float64 {
	s.rnd ^= s.rnd << 13
	s.rnd ^= s.rnd >> 17
	s.rnd ^= s.rnd << 5
	return float64(s.rnd) / (1 << 32)
}

func hz(key float64) float64 { return 440 * math.Pow(2, (key-69)/12) }

func fade(seconds float64) float64 { return math.Exp(-1 / (seconds * Rate)) }

func (s *Synth) add(v *voice) {
	if len(s.voices) >= 90 {
		s.voices = s.voices[1:]
	}
	s.voices = append(s.voices, v)
}

// pluck is a tooth of a music box.
func (s *Synth) pluck(n note, wait, pan float64) {
	v := &voice{wait: int(wait * Rate), pan: pan, wet: 0.35, attack: 1.0 / 60}
	f := hz(n.key)
	for i, p := range [4][3]float64{{1, 1, 1}, {2.002, 0.22, 0.5}, {5.41, 0.13, 0.12}, {9.1, 0.05, 0.05}} {
		if f*p[0] < Rate/2.2 {
			v.part[i].inc = 2 * math.Pi * f * p[0] / Rate
			v.part[i].amp = n.loud * p[1] * 0.42
			v.part[i].fade = fade(n.long * p[2] * 0.45)
		}
	}
	s.add(v)
}

// bell is a big one, far away.
func (s *Synth) bell(key, loud, wait float64) {
	v := &voice{wait: int(wait * Rate), wet: 0.6, attack: 1.0 / 90}
	f := hz(key)
	for i, p := range [4][3]float64{{0.5, 0.5, 2.6}, {1, 0.8, 2.0}, {1.19, 0.5, 1.4}, {2.74, 0.35, 0.7}} {
		v.part[i].inc = 2 * math.Pi * f * p[0] / Rate
		v.part[i].amp = loud * p[1] * 0.4
		v.part[i].fade = fade(p[2] * 0.6)
	}
	s.add(v)
}

func (s *Synth) hiss(loud, long, pass, pan, wet, wait float64) {
	s.add(&voice{wait: int(wait * Rate), noise: loud, nfade: fade(long), lp: pass, pan: pan, wet: wet, attack: 1.0 / 40})
}

// Step plays a step of the year.
func (s *Synth) Step(i int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i < 0 || i >= Steps {
		return
	}
	for _, n := range score[i] {
		s.pluck(n, 0, (s.rand()-0.5)*0.5)
	}
}

// Found greets an hour.
func (s *Synth) Found(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, k := range [6]float64{77, 81, 84, 89, 93, 96} {
		s.pluck(note{k, 0.45, 2.2}, float64(i)*0.075, float64(i)*0.12-0.3)
	}
	s.bell(65, 0.35, 0.1)
}

// Kind of ground under a foot.
type Kind int

// The kinds.
const (
	Soft Kind = iota
	Hard
	Wood
	Snow
)

// Foot is a footfall.
func (s *Synth) Foot(k Kind) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := (s.rand() - 0.5) * 0.3
	switch k {
	case Soft:
		s.hiss(0.10, 0.03, 0.10+0.04*s.rand(), p, 0.05, 0)
	case Hard:
		s.hiss(0.10, 0.012, 0.35, p, 0.15, 0)
	case Wood:
		s.hiss(0.08, 0.015, 0.2, p, 0.15, 0)
		v := &voice{pan: p, wet: 0.15, attack: 1.0 / 30}
		v.part[0].inc, v.part[0].amp, v.part[0].fade = 2*math.Pi*(150+40*s.rand())/Rate, 0.12, fade(0.03)
		s.add(v)
	case Snow:
		for i := range 4 {
			s.hiss(0.09, 0.012, 0.3+0.3*s.rand(), p, 0.03, float64(i)*0.016+0.01*s.rand())
		}
	}
}

// Level is the year falling flat.
func (s *Synth) Level() {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := &voice{wet: 0.3, attack: 1.0 / 400, bend: -0.00004}
	v.part[0].inc, v.part[0].amp, v.part[0].fade = 2*math.Pi*420/Rate, 0.10, fade(0.09)
	s.add(v)
}

// Rocket goes up.
func (s *Synth) Rocket() {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.rand() - 0.5
	v := &voice{pan: p, wet: 0.5, attack: 1.0 / 6000, bend: 0.000012, noise: 0.03, nfade: fade(0.5), lp: 0.6}
	v.part[0].inc, v.part[0].amp, v.part[0].fade = 2*math.Pi*(700+300*s.rand())/Rate, 0.025, fade(0.5)
	s.add(v)
}

// Burst is a rocket going off.
func (s *Synth) Burst() {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.rand() - 0.5
	s.hiss(0.9, 0.22, 0.03, p, 0.7, 0)
	s.hiss(0.16, 0.05, 0.5, p, 0.5, 0)
	for range 14 {
		s.hiss(0.10, 0.006, 0.8, p+s.rand()*0.4-0.2, 0.4, 0.25+s.rand()*0.9)
	}
}

// Midnight strikes twelve.
func (s *Synth) Midnight() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range 12 {
		s.bell(53, 0.75, float64(i)*1.15)
	}
}

// Year tells the synth when it is, for wind, waves and birds.
func (s *Synth) Year(t float64) {
	s.mu.Lock()
	s.year = t
	s.mu.Unlock()
}

// Mute turns the sound off or on again.
func (s *Synth) Mute() {
	s.mu.Lock()
	s.muted = !s.muted
	s.mu.Unlock()
}

// Read fills p; it never ends and never fails.
func (s *Synth) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(p) / 8
	for i := range n {
		l, r := s.sample()
		binary.LittleEndian.PutUint32(p[i*8:], math.Float32bits(float32(l)))
		binary.LittleEndian.PutUint32(p[i*8+4:], math.Float32bits(float32(r)))
	}
	return n * 8, nil
}

func (s *Synth) birds() {
	// they sing from March to August, less and less
	if s.chirp--; s.chirp > 0 {
		return
	}
	s.chirp = int(Rate * (0.7 + 3.5*s.rand()))
	if s.year > 88 || s.rand()*88 < s.year*0.5 {
		return
	}
	f, pan, k := 2300+1900*s.rand(), s.rand()*1.6-0.8, 2+int(s.rand()*4)
	bend := (s.rand() - 0.5) * 0.0003
	for i := range k {
		v := &voice{wait: i * int(Rate*0.09), pan: pan, wet: 0.5, attack: 1.0 / 500, bend: bend}
		v.part[0].inc, v.part[0].amp, v.part[0].fade = 2*math.Pi*f/Rate, 0.016, fade(0.022)
		s.add(v)
	}
}

func (s *Synth) sample() (l, r float64) {
	s.n++
	s.birds()
	var wet float64
	// the sea, slow and low; wind towards winter
	a := s.rand()*2 - 1
	t := float64(s.n) / Rate
	s.surf += (a - s.surf) * 0.03
	swell := 0.55 + 0.45*math.Sin(t*0.7)*math.Sin(t*0.23+1)
	cold := min(1, max(0.12, (s.year-85)/50))
	f := 0.02 + 0.014*math.Sin(t*0.31) + 0.008*math.Sin(t*0.83)
	s.wind1 += (a - s.wind1) * f
	s.wind2 += (s.wind1 - s.wind2) * f
	bed := s.surf*0.05*swell + (s.wind1-s.wind2)*0.17*cold
	l, r = bed, s.surf*0.05*(1.1-swell)+(s.wind1-s.wind2)*0.17*cold

	live := s.voices[:0]
	for _, v := range s.voices {
		if v.wait > 0 {
			v.wait--
			live = append(live, v)
			continue
		}
		x, loud := 0.0, 0.0
		for i := range v.part {
			p := &v.part[i]
			if p.amp < 1e-5 {
				continue
			}
			x += math.Sin(p.ph) * p.amp
			if p.ph += p.inc; p.ph > 2*math.Pi {
				p.ph -= 2 * math.Pi
			}
			p.inc *= 1 + v.bend
			p.amp *= p.fade
			loud += p.amp
		}
		if v.noise > 1e-5 {
			v.low += (s.rand()*2 - 1 - v.low) * v.lp
			x += v.low * v.noise
			v.noise *= v.nfade
			loud += v.noise
		}
		x *= min(1, float64(v.age)*v.attack)
		v.age++
		if loud < 2e-5 {
			continue
		}
		live = append(live, v)
		l += x * (1 - v.pan) * 0.7
		r += x * (1 + v.pan) * 0.7
		wet += x * v.wet
	}
	s.voices = live
	wl, wr := s.rev.run(wet)
	l, r = l+wl, r+wr
	want := 0.8
	if s.muted {
		want = 0
	}
	s.vol += (want - s.vol) * 0.0005
	return math.Tanh(l * s.vol), math.Tanh(r * s.vol)
}

// reverb is four echoes that feed each other.
type reverb struct {
	line [4][]float64
	at   [4]int
	damp [4]float64
}

func (v *reverb) run(x float64) (l, r float64) {
	if v.line[0] == nil {
		for i, n := range [4]int{1687, 2053, 2647, 3221} {
			v.line[i] = make([]float64, n)
		}
	}
	var o [4]float64
	for i := range o {
		o[i] = v.line[i][v.at[i]]
	}
	sum := (o[0] + o[1] + o[2] + o[3]) / 2
	for i := range o {
		v.damp[i] += (o[i] - sum - v.damp[i]) * 0.45
		v.line[i][v.at[i]] = x + v.damp[i]*0.84
		if v.at[i]++; v.at[i] == len(v.line[i]) {
			v.at[i] = 0
		}
	}
	return (o[0] + o[2]) * 0.5, (o[1] + o[3]) * 0.5
}
