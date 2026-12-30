package sound

import (
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func listen(s *Synth, seconds float64) []float64 {
	b := make([]byte, int(seconds*Rate)*8)
	s.Read(b)
	x := make([]float64, len(b)/8)
	for i := range x {
		x[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[i*8:])))
	}
	return x
}

func level(x []float64) float64 {
	q := 0.0
	for _, v := range x {
		q += v * v
	}
	return math.Sqrt(q / float64(len(x)))
}

// strength is how much of a pitch is in x.
func strength(x []float64, f float64) float64 {
	a, b := 0.0, 0.0
	for i, v := range x {
		s, c := math.Sincos(2 * math.Pi * f * float64(i) / Rate)
		a, b = a+v*s, b+v*c
	}
	return math.Hypot(a, b) / float64(len(x))
}

func TestTune(t *testing.T) {
	s := New()
	listen(s, 0.1)
	s.Step(16) // the first F of the tune, an octave up
	x := listen(s, 0.25)
	if in, off := strength(x, hz(77)), strength(x, hz(78)); in < 6*off {
		t.Errorf("step 16: %.4f of its pitch, %.4f of the next", in, off)
	}
	n := 0
	for _, c := range score {
		n += len(c)
	}
	if n < Steps+50 {
		t.Errorf("only %d notes", n)
	}
}

// TestLoud plays more than can happen at once.
func TestLoud(t *testing.T) {
	s := New()
	quiet := level(listen(s, 1))
	at := time.Now()
	for i := range 40 {
		s.Step(i * 4)
		s.Burst()
		s.Found(3)
		for _, v := range listen(s, 0.05) {
			if math.IsNaN(v) || math.Abs(v) > 1 {
				t.Fatalf("sample %v", v)
			}
		}
	}
	busy := time.Since(at)
	t.Logf("2 s of the busiest sound took %v", busy)
	listen(s, 6)
	if after := level(listen(s, 1)); after > 3*quiet {
		t.Errorf("doesn't calm down: %v, before %v", after, quiet)
	}
}
