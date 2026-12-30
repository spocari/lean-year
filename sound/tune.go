package sound

// The year has a tune: "Auld Lang Syne", traditional, one eighth note for
// every step from March to December. Whoever walks through time plays it,
// backwards too.

const Steps = 160

type note struct {
	key  float64 // as on a piano: 60 is middle C
	loud float64
	long float64 // seconds to fade
}

// score is what each step sounds like.
var score = func() (s [Steps][]note) {
	const (
		C, D, F, G, A = 60, 62, 65, 67, 69
		c, d          = 72, 74
	)
	tune := []struct{ key, n int }{
		{C, 2},
		{F, 3}, {F, 1}, {F, 2}, {A, 2},
		{G, 3}, {F, 1}, {G, 2}, {A, 2},
		{F, 3}, {F, 1}, {A, 2}, {c, 2},
		{d, 6}, {d, 2},
		{c, 3}, {A, 1}, {A, 2}, {F, 2},
		{G, 3}, {F, 1}, {G, 2}, {A, 2},
		{F, 3}, {D, 1}, {D, 2}, {C, 2},
		{F, 6}, {d, 2},
		{c, 3}, {A, 1}, {A, 2}, {F, 2},
		{G, 3}, {F, 1}, {G, 2}, {d, 2},
		{c, 3}, {A, 1}, {A, 2}, {c, 2},
		{d, 6}, {d, 2},
		{c, 3}, {A, 1}, {A, 2}, {F, 2},
		{G, 3}, {F, 1}, {G, 2}, {A, 2},
		{F, 3}, {D, 1}, {D, 2}, {C, 2},
		{F, 8},
	}
	at := 14
	for _, n := range tune {
		s[at] = append(s[at], note{float64(n.key + 12), 0.5, 1.6})
		at += n.n
	}
	// a chord for every bar of 8 steps; the tune begins with the third
	f, bb, c7, dm := [3]int{41, 45, 48}, [3]int{46, 50, 53}, [3]int{43, 48, 52}, [3]int{45, 50, 53}
	bars := [20][3]int{f, f, f, c7, f, bb, f, c7, dm, f, f, c7, f, bb, f, c7, dm, f, f, f}
	for i := range s {
		ch := bars[i/8]
		k := [8]int{ch[0], ch[2], ch[1] + 12, ch[2] + 12, ch[0] + 24, ch[2] + 12, ch[1] + 12, ch[2]}[i%8]
		loud := 0.10
		if i%8 == 0 {
			loud = 0.2
		}
		s[i] = append(s[i], note{float64(k + 12), loud, 1.0})
	}
	for i := 146; i < Steps; i += 4 { // bells to the end
		s[i] = append(s[i], note{float64([4]int{89, 84, 81, 77}[(i-146)/4]), 0.3, 2.4})
	}
	return s
}()
