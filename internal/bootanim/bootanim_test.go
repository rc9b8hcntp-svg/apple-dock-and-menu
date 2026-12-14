package bootanim

import (
	"testing"
	"time"
)

func TestDebutEtFin(t *testing.T) {
	a := At(0)
	if a.Cover != 1 || a.Slide != 1 || a.Progress != 0 || a.Logo != 0 || a.Done {
		t.Fatalf("début inattendu : %+v", a)
	}
	z := At(Total)
	if z.Cover != 0 || z.Slide != 0 || z.Progress != 1 || !z.Done {
		t.Fatalf("fin inattendue : %+v", z)
	}
}

func TestProgressionSansRecul(t *testing.T) {
	prev := At(0)
	for d := time.Duration(0); d <= Total; d += 10 * time.Millisecond {
		f := At(d)
		if f.Progress < prev.Progress || f.Cover > prev.Cover || f.Slide > prev.Slide {
			t.Fatalf("recul à %v : %+v après %+v", d, f, prev)
		}
		if f.Cover < 1 && f.Progress != 1 {
			t.Fatalf("fondu avant la fin de la barre à %v", d)
		}
		prev = f
	}
}
