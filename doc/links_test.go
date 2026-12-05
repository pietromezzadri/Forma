package doc

import (
	"math"
	"testing"

	"forma/geom"
)

// Two gears on revolute joints, 20 and 40 teeth, linked: the ratio comes
// from their teeth (opposite ways), the design's follower turns with the
// driver's angle, and in a study the driven gear turns the other at half
// its speed.
func TestLinkGearPair(t *testing.T) {
	d := New()
	base := exBox(d, "Base", -20, -25, 0, 80, 50, 4, "")
	gear := func(name string, teeth int, x float64) *Feature {
		g := d.Insert(NewPrim(KGear))
		g.Name = name
		g.Inputs["Teeth"] = num(float64(teeth))
		g.Inputs["X"], g.Inputs["Y"], g.Inputs["Z"] = num(x), "0", "6"
		return g
	}
	a, b := gear("Small", 20, 0), gear("Big", 40, 30)
	d.Regenerate()
	ja := frameJoint(d, base, a, "Revolute", geom.V3(0, 0, 6), geom.ZAxis, geom.XAxis)
	jb := frameJoint(d, base, b, "Revolute", geom.V3(30, 0, 6), geom.ZAxis, geom.XAxis)
	ja.Name, jb.Name = "Small shaft", "Big shaft"
	d.Regenerate()
	ln := d.Insert(NewLink(ja, jb))
	ln.Name = "Mesh"
	d.Regenerate()
	mustOK(t, d.Features...)
	if ln.Inputs["Type"] != "Gears" {
		t.Fatalf("a link between two revolute joints is %q", ln.Inputs["Type"])
	}
	if r, cam := ln.LinkRatio(); cam || math.Abs(r+0.5) > 1e-9 {
		t.Fatalf("ratio %g, want −0.5", r)
	}
	ja.Inputs["Angle"] = "30"
	d.Regenerate()
	if got, _ := d.Eval(jb.Inputs["Angle"]); math.Abs(got+15) > 1e-6 {
		t.Fatalf("the big gear at %g°, want −15", got)
	}
	ja.Inputs["Angle"] = "0"
	ja.Inputs["Drive"], ja.Inputs["Drive value"], ja.Inputs["Drive force"] = "Speed", "90", "50"
	d.Regenerate()
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Warn) > 0 {
		t.Fatalf("warnings: %v", mo.Warn)
	}
	for mo.Time() < 1 {
		mo.Run(0.01)
	}
	v := mo.JointValues()
	if math.Abs(v[ja.ID]-90) > 2 || math.Abs(v[jb.ID]+v[ja.ID]/2) > 0.05 {
		t.Fatalf("after 1 s: small %.2f°, big %.2f°; want 90 and −45", v[ja.ID], v[jb.ID])
	}
}
