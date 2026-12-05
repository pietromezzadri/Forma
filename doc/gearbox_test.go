package doc

import (
	"math"
	"testing"

	"forma/brep"
	"forma/dyn"
	"forma/geom"
)

// bodyNamed is the design's body of that name.
func bodyNamed(d *Document, name string) *BodyRef {
	for _, r := range d.Bodies {
		if r.Name == name {
			return r
		}
	}
	return nil
}

// The gear-lift box builds: every step clean, each piece one valid solid.
func TestGearLiftBoxBuilds(t *testing.T) {
	d := MotionGearLiftBox()
	mustOK(t, d.Features...)
	var names []string
	for _, r := range d.Bodies {
		names = append(names, r.Name)
		if err := brep.Check(r.Body); err != nil {
			t.Errorf("%s: %v", r.Name, err)
		}
	}
	if len(d.Bodies) != 9 {
		t.Fatalf("%d bodies: %v; want base, tray, two lids, four pins, the cards", len(d.Bodies), names)
	}
	// opening turns the right half out to the right
	h := featureNamed(d, "Right hinge")
	lid := bodyNamed(d, "Right lid")
	before := lid.Body.Bounds().Center()
	h.Inputs["Angle"] = "30"
	d.Regenerate()
	after := bodyNamed(d, "Right lid").Body.Bounds().Center()
	if after.X <= before.X+1 || math.Abs(after.Y-before.Y) > 0.01 {
		t.Fatalf("the right half moved from %v to %v opening", before, after)
	}
}

func featureNamed(d *Document, name string) *Feature {
	for _, f := range d.Features {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// Driven open, the right half's gear sectors lift the tray by its racks and
// the racks turn the left half out with it: teeth alone, no links.
func TestGearLiftBoxLifts(t *testing.T) {
	d := MotionGearLiftBox()
	mustOK(t, d.Features...)
	for _, f := range d.Features {
		if f.Kind == KLink {
			t.Fatalf("a link: %s", f.Name)
		}
	}
	right, left := featureNamed(d, "Right hinge"), featureNamed(d, "Left hinge")
	slide := featureNamed(d, "Tray slide")
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Warn) > 0 {
		t.Fatalf("warnings: %v", mo.Warn)
	}
	rp := 12.0 // pitch radius, mm
	worst, worstL := 0.0, 0.0
	for mo.Time() < 2.5 {
		mo.Run(0.01)
		v := mo.JointValues()
		worst = math.Max(worst, math.Abs(v[slide.ID]-rp*v[right.ID]*math.Pi/180))
		worstL = math.Max(worstL, math.Abs(v[left.ID]-v[right.ID]))
		if int(mo.Time()*100)%50 == 0 {
			t.Logf("t %.2f: right %.1f°, left %.1f°, tray %.2f mm", mo.Time(), v[right.ID], v[left.ID], v[slide.ID])
		}
	}
	v := mo.JointValues()
	if a := v[right.ID]; math.Abs(a-100) > 1 {
		t.Fatalf("the right half stopped at %.1f°, want 100", a)
	}
	if want := rp * 100 * math.Pi / 180; math.Abs(v[slide.ID]-want) > 0.5 {
		t.Fatalf("the tray rose %.2f mm, want %.2f", v[slide.ID], want)
	}
	if worst > 0.6 || worstL > 3 {
		t.Fatalf("the tray strayed %.2f mm from the gears', the left half %.1f° from the right", worst, worstL)
	}
	// closed again, everything comes back down
	cr, ok := mo.coordOf(right.ID, "Angle")
	if !ok {
		t.Fatal("the right hinge isn't in the study")
	}
	mo.Model.Joints[cr.Joint].Coords[cr.Coord].Drive.Target = 0
	for mo.Time() < 5 {
		mo.Run(0.01)
	}
	v = mo.JointValues()
	if v[right.ID] > 1 || v[left.ID] > 3 || v[slide.ID] > 0.5 {
		t.Fatalf("closed: right %.1f°, left %.1f°, tray %.2f mm", v[right.ID], v[left.ID], v[slide.ID])
	}
}

// The hinged box builds as three printed pieces and the cards; driven open
// past upright it stays open; let go short of upright the lid falls shut.
func TestHingedMagnetBox(t *testing.T) {
	d := MotionHingedMagnetBox()
	mustOK(t, d.Features...)
	var names []string
	for _, r := range d.Bodies {
		names = append(names, r.Name)
		if err := brep.Check(r.Body); err != nil {
			t.Errorf("%s: %v", r.Name, err)
		}
	}
	if len(d.Bodies) != 4 {
		t.Fatalf("%d bodies: %v; want base, lid, pin, cards", len(d.Bodies), names)
	}
	h := featureNamed(d, "Lid hinge")
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Warn) > 0 {
		t.Fatalf("warnings: %v", mo.Warn)
	}
	for mo.Time() < 2.5 {
		mo.Run(0.01)
	}
	if a := mo.JointValues()[h.ID]; math.Abs(a-105) > 1 {
		t.Fatalf("the lid stopped at %.1f°, want 105", a)
	}
	c, _ := mo.coordOf(h.ID, "Angle")
	co := &mo.Model.Joints[c.Joint].Coords[c.Coord]
	q105, keep := co.Q, co.Drive
	co.Drive = dyn.Drive{}
	for mo.Time() < 3.5 {
		mo.Run(0.01)
	}
	if a := mo.JointValues()[h.ID]; a < 100 {
		t.Fatalf("let go past upright, the lid fell to %.1f°", a)
	}
	// pushed back short of upright and let go, it falls shut
	keep.Target = q105 * 60 / 105
	co.Drive = keep
	for mo.Time() < 4.5 {
		mo.Run(0.01)
	}
	co.Drive = dyn.Drive{}
	for mo.Time() < 6 {
		mo.Run(0.01)
	}
	if a := mo.JointValues()[h.ID]; a > 1 {
		t.Fatalf("let go at 60°, the lid stopped at %.1f°", a)
	}
}

// Both deck boxes print: every printed part one valid solid, none of them
// overlapping another closed up, each laid flat on a face of its own and
// set out on the bed apart; the cards aren't printed.
func TestDeckBoxesPrint(t *testing.T) {
	for _, d := range []*Document{MotionGearLiftBox(), MotionHingedMagnetBox()} {
		refs := d.Printed()
		for _, r := range refs {
			if r.Name == "Cards" {
				t.Fatalf("the cards are printed")
			}
			if n := len(r.Body.Shells); n != 1 {
				t.Errorf("%s: %d shells", r.Name, n)
			}
		}
		printed := map[*BodyRef]bool{}
		for _, r := range refs {
			printed[r] = true
		}
		for _, c := range d.Interference(func(r *BodyRef) bool { return printed[r] }) {
			if c.Err != nil || c.Volume > 0.01 {
				t.Errorf("%s and %s overlap by %.3f mm³ (%v)", c.A.Name, c.B.Name, c.Volume, c.Err)
			}
		}
		parts, err := PrintLayout(refs, 250, 5)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range parts {
			bb := p.Body.Bounds()
			if p.Base <= 0 || math.Abs(bb.Min.Z) > 1e-6 {
				t.Errorf("%s: standing on %.1f mm², its bottom at %.3f", p.Ref.Name, p.Base, bb.Min.Z)
			}
			if err := brep.Check(p.Body); err != nil {
				t.Errorf("%s laid flat: %v", p.Ref.Name, err)
			}
			for _, q := range parts[:i] {
				ob := q.Body.Bounds()
				if bb.Min.X < ob.Max.X && ob.Min.X < bb.Max.X && bb.Min.Y < ob.Max.Y && ob.Min.Y < bb.Max.Y {
					t.Errorf("%s and %s on top of each other on the bed", p.Ref.Name, q.Ref.Name)
				}
			}
			t.Logf("%s: on %.0f mm², %.1f × %.1f × %.1f mm at (%.0f, %.0f)", p.Ref.Name, p.Base,
				bb.Max.X-bb.Min.X, bb.Max.Y-bb.Min.Y, bb.Max.Z-bb.Min.Z, bb.Min.X, bb.Min.Y)
		}
	}
}

// A part's distance field is negative inside it even where the field's grid
// columns fall on its vertices: the old geared box's rack (on whole
// millimetres, a grid 0.3 mm from 3 mm outside it) came out inside out
// along whole columns, so its teeth were "on no part's solid".
func TestFieldSignOnGridColumns(t *testing.T) {
	mo, err := MotionGearedDeckBox().NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range mo.Model.Bodies {
		if b.Name != "Rack" {
			continue
		}
		for _, z := range []float64{13, 20, 30, 40} {
			for _, y := range []float64{57, 58.25, 59.5} {
				if s := b.Collision.Sample(geom.V3(43, y, z).Scale(1e-3)); s >= 0 {
					t.Fatalf("inside the rack's base at (43, %g, %g): %.2f mm", y, z, s*1e3)
				}
			}
		}
		return
	}
	t.Fatal("no rack in the study")
}
