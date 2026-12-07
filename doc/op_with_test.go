package doc

import "testing"

// A Join or Cut limited to the bodies picked (With) leaves the others alone,
// though the tool touches them too.
func TestOperationWithOnly(t *testing.T) {
	for _, op := range []string{"Join", "Cut"} {
		for _, limit := range []bool{false, true} {
			d := New()
			box := func(x, w string) *Feature {
				f := d.Insert(NewPrim(KBox))
				f.Inputs["X"], f.Inputs["Width"] = x, w
				return f
			}
			a, b := box("0", "10"), box("10", "10") // side by side, touching
			tool := box("5", "10")                  // across the two
			tool.Inputs["Operation"] = op
			if limit {
				tool.With = []int{BodyKey(a.ID, 0)}
			}
			d.Regenerate()
			if tool.Err != "" {
				t.Fatalf("%s limit=%v: %s", op, limit, tool.Err)
			}
			has := func(f *Feature) bool {
				for _, r := range d.Bodies {
					if r.Owner == f.ID {
						return true
					}
				}
				return false
			}
			want := 1 // joined: one body; cut: two pieces
			if op == "Cut" {
				want = 2
			}
			if !limit && len(d.Bodies) != want {
				t.Fatalf("%s on all it touches: %d bodies, want %d", op, len(d.Bodies), want)
			}
			if limit {
				if len(d.Bodies) != 2 || !has(b) {
					t.Fatalf("%s with the first box only: %d bodies, the second one there %v", op, len(d.Bodies), has(b))
				}
				for _, r := range d.Bodies {
					if r.Owner == b.ID {
						if v := volume(t, r.Body); v < 5999 || v > 6001 {
							t.Fatalf("%s with the first box only: the second has volume %.1f, want 6000", op, v)
						}
					}
				}
			}
		}
	}
}

// A body inside a ring's hole meets the ring's box but not the ring: a Join
// keeps it a body of its own, an Intersect leaves the ring alone.
func TestOperationNeedsContact(t *testing.T) {
	for _, op := range []string{"Join", "Intersect"} {
		d := New()
		ring := d.Insert(NewPrim(KCylinder))
		ring.Inputs["Radius"], ring.Inputs["Height"] = "10", "10"
		hole := d.Insert(NewPrim(KCylinder))
		hole.Inputs["Radius"], hole.Inputs["Height"], hole.Inputs["Z"] = "8", "20", "-5"
		hole.Inputs["Operation"] = "Cut"
		pin := d.Insert(NewPrim(KBox))
		pin.Inputs["X"], pin.Inputs["Y"], pin.Inputs["Z"] = "-2", "-2", "2"
		pin.Inputs["Width"], pin.Inputs["Depth"], pin.Inputs["Height"] = "4", "4", "4"
		pin.Inputs["Operation"] = op
		d.Regenerate()
		switch op {
		case "Join":
			if pin.Err != "" || len(d.Bodies) != 2 {
				t.Fatalf("join apart: %d bodies (%s), want the ring and the pin", len(d.Bodies), pin.Err)
			}
		case "Intersect":
			if len(d.Bodies) != 1 || d.Bodies[0].Owner != ring.ID {
				t.Fatalf("intersect apart: %d bodies, want the ring left as it is", len(d.Bodies))
			}
		}
	}
}
