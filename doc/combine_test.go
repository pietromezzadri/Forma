package doc

import (
	"math"
	"testing"
)

// Combine: two overlapping boxes joined, cut and intersected; the tool is
// used up unless kept, and the step survives a save.
func TestCombine(t *testing.T) {
	cases := []struct {
		op   string
		want float64
	}{{"Join", 8000 + 8000 - 4000}, {"Cut", 8000 - 4000}, {"Intersect", 4000}}
	for _, c := range cases {
		for _, keep := range []string{"0", "1"} {
			d := New()
			a := d.Insert(NewPrim(KBox))
			a.Inputs["Width"], a.Inputs["Depth"], a.Inputs["Height"] = "20", "20", "20"
			b := d.Insert(NewPrim(KBox))
			b.Inputs["Width"], b.Inputs["Depth"], b.Inputs["Height"], b.Inputs["X"] = "20", "20", "20", "10"
			d.Regenerate()
			cb := d.Insert(NewCombine(BodyKey(a.ID, 0), []int{BodyKey(b.ID, 0)}))
			cb.Inputs["Operation"], cb.Inputs["Keep tools"] = c.op, keep
			d.Regenerate()
			if cb.Err != "" {
				t.Fatalf("%s: %s", c.op, cb.Err)
			}
			wantN := 1
			if keep == "1" {
				wantN = 2
			}
			if len(d.Bodies) != wantN {
				t.Fatalf("%s keep=%s: %d bodies, want %d", c.op, keep, len(d.Bodies), wantN)
			}
			if v := volume(t, d.Bodies[0].Body); math.Abs(v-c.want) > 1e-6*c.want {
				t.Fatalf("%s: volume %.3f, want %.0f", c.op, v, c.want)
			}
			d2, err := Unmarshal(d.Marshal())
			if err != nil {
				t.Fatal(err)
			}
			if len(d2.Bodies) != wantN {
				t.Fatalf("%s reloaded: %d bodies", c.op, len(d2.Bodies))
			}
		}
	}
	// apart: nothing in common says so
	d := New()
	a := d.Insert(NewPrim(KBox))
	b := d.Insert(NewPrim(KBox))
	b.Inputs["X"] = "500"
	d.Regenerate()
	cb := d.Insert(NewCombine(BodyKey(a.ID, 0), []int{BodyKey(b.ID, 0)}))
	cb.Inputs["Operation"] = "Intersect"
	d.Regenerate()
	if cb.Err == "" {
		t.Fatal("intersecting bodies apart should fail")
	}
}

// Cut with two tools in one Combine: a drawer chest's two slots through its
// front, a 2.4 mm shelf between them (cutting the second slot failed with
// "edge ... is not used both ways").
func TestCombineTwoSlots(t *testing.T) {
	d := New()
	box := func(x, y, z, w, dp, h string) *Feature {
		f := d.Insert(NewPrim(KBox))
		f.Inputs["X"], f.Inputs["Y"], f.Inputs["Z"] = x, y, z
		f.Inputs["Width"], f.Inputs["Depth"], f.Inputs["Height"] = w, dp, h
		return f
	}
	shell := box("-40.3", "0", "0", "80.6", "106.8", "101")
	lower := box("-37.9", "-1", "2.4", "75.8", "104.6", "27.4")
	upper := box("-37.9", "-1", "32.2", "75.8", "104.6", "66.4")
	d.Regenerate()
	cb := d.Insert(NewCombine(BodyKey(shell.ID, 0), []int{BodyKey(lower.ID, 0), BodyKey(upper.ID, 0)}))
	cb.Inputs["Operation"] = "Cut"
	d.Regenerate()
	if cb.Err != "" {
		t.Fatal(cb.Err)
	}
	if len(d.Bodies) != 1 {
		t.Fatalf("%d bodies, want 1", len(d.Bodies))
	}
	want := 80.6*106.8*101 - 75.8*103.6*(27.4+66.4)
	if v := volume(t, d.Bodies[0].Body); math.Abs(v-want) > 1e-6*want {
		t.Fatalf("volume %.3f, want %.3f", v, want)
	}
}
