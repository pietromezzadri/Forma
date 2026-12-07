package doc

import "testing"

// Combine joins (or cuts) only the bodies picked: a third box touching the
// tool stays a body of its own.
func TestCombineOnlyPicked(t *testing.T) {
	for _, op := range []string{"Join", "Cut"} {
		for _, gap := range []string{"0", "-2"} { // touching, overlapping
			d := New()
			box := func(x string) *Feature {
				f := d.Insert(NewPrim(KBox))
				f.Inputs["Width"], f.Inputs["X"] = "10", x
				return f
			}
			a, b := box("0"), box("10"+gap)
			c := box("20" + gap + gap)
			d.Regenerate()
			n0 := len(d.Bodies)
			cb := d.Insert(NewCombine(BodyKey(a.ID, 0), []int{BodyKey(b.ID, 0)}))
			cb.Inputs["Operation"] = op
			d.Regenerate()
			if cb.Err != "" {
				t.Fatalf("%s gap %s: %s", op, gap, cb.Err)
			}
			if len(d.Bodies) != n0-1 {
				t.Errorf("%s gap %s: %d bodies before, %d after (want %d)", op, gap, n0, len(d.Bodies), n0-1)
			}
			found := false
			for _, r := range d.Bodies {
				if r.Owner == c.ID {
					found = true
				}
			}
			if !found {
				t.Errorf("%s gap %s: the third box is gone", op, gap)
			}
		}
	}
}
