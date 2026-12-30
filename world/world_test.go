package world

import (
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	at := time.Now()
	w := New(1)
	t.Logf("made in %v, %d columns shared by %d", time.Since(at), len(w.mats)/H, len(w.col))
	for _, h := range w.Hours {
		x, y, z := int(h.X), int(h.Y), int(h.Z)
		for tt := int(h.T0); tt < int(h.T1); tt++ {
			if w.Solid(x, y, z, tt) && h.N != 5 && h.N != 12 || !w.Solid(x, y-1, z, T-1) {
				t.Errorf("hour %d at step %d: in the ground or in the air (floor %d, want %d)", h.N, tt, w.Floor(x, H, z, tt), y)
				break
			}
		}
	}
}
