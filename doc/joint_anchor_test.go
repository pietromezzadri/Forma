package doc

import (
	"math"
	"testing"

	"forma/brep"
	"forma/geom"
)

// flatFace is a body's flat face whose outward normal is n.
func flatFace(t *testing.T, d *Document, f *Feature, n geom.Vec3) (int, *brep.Face) {
	t.Helper()
	for _, r := range d.Bodies {
		if r.Owner != f.ID {
			continue
		}
		for _, fc := range r.Body.Faces() {
			if _, ok := fc.Surf.(geom.Plane); ok && FaceFrame(r.Body, fc).Z.Dist(n) < 1e-6 {
				return r.Key, fc
			}
		}
	}
	t.Fatalf("%s has no face facing %v", f.Name, n)
	return 0, nil
}

func bodyCentre(d *Document, f *Feature) geom.Vec3 {
	var b geom.Box
	for _, r := range d.Bodies {
		if r.Owner == f.ID {
			b.Union(r.Body.Bounds())
		}
	}
	return b.Center()
}

// A wheel joined to a box's side goes where the side was picked, not to
// its middle; the face-centre anchor and the offsets move it.
func TestJointAnchorWherePicked(t *testing.T) {
	d := New()
	box := exBox(d, "Chassis", -70, -45, 24, 140, 90, 6, "")
	wheel := d.Insert(NewPrim(KCylinder))
	wheel.Inputs["Radius"], wheel.Inputs["Height"] = "22", "8"
	wheel.Inputs["X"], wheel.Inputs["Y"], wheel.Inputs["Z"] = "200", "0", "0"
	d.Regenerate()
	mustOK(t, d.Features...)

	sk, side := flatFace(t, d, box, geom.YAxis)
	// picked near the rear of the side, a little off a whole mm
	at := SnapAnchor(bodyOf(d, sk).Body, side, geom.V3(-45.3, 45, 27.2), 3)
	if at.Dist(geom.V3(-45, 45, 27)) > 1e-9 {
		t.Fatalf("snapped to %v, want (-45, 45, 27)", at)
	}
	// near a corner it snaps onto the corner
	if c := SnapAnchor(bodyOf(d, sk).Body, side, geom.V3(68.5, 45, 29), 3); c.Dist(geom.V3(70, 45, 30)) > 1e-9 {
		t.Fatalf("near the corner: %v", c)
	}
	ja, err := d.JointRefAt(sk, side, at)
	if err != nil {
		t.Fatal(err)
	}
	wk, bottom := flatFace(t, d, wheel, geom.ZAxis.Neg())
	// a round face snaps to its centre wherever it is picked
	if c := SnapAnchor(bodyOf(d, wk).Body, bottom, geom.V3(212, 9, 0), 3); c.Dist(geom.V3(200, 0, 0)) > 1e-9 {
		t.Fatalf("the wheel's face picked off-centre: %v", c)
	}
	jb, err := d.JointRefFor(wk, bottom, nil, nil, geom.Vec3{})
	if err != nil {
		t.Fatal(err)
	}
	j := d.Insert(NewJoint(ja, jb, "Revolute"))
	d.Regenerate()
	mustOK(t, d.Features...)
	if c := bodyCentre(d, wheel); c.Dist(geom.V3(-45, 49, 27)) > 1e-6 {
		t.Fatalf("the wheel's middle is at %v, want (-45, 49, 27)", c)
	}
	j.Inputs["Offset X"], j.Inputs["Offset Z"] = "-5", "-5"
	d.Regenerate()
	if c := bodyCentre(d, wheel); c.Dist(geom.V3(-50, 49, 22)) > 1e-6 {
		t.Fatalf("offset: the wheel's middle is at %v, want (-50, 49, 22)", c)
	}
	j.Joint[0].Anchor = AnchorCentre
	j.Inputs["Offset X"], j.Inputs["Offset Z"] = "0", "0"
	d.Regenerate()
	if c := bodyCentre(d, wheel); c.Dist(geom.V3(0, 49, 27)) > 1e-6 {
		t.Fatalf("face centre: the wheel's middle is at %v, want (0, 49, 27)", c)
	}
	// saved and opened again, the pick stays
	d2, err := Unmarshal(d.Marshal())
	if err != nil {
		t.Fatal(err)
	}
	if j2 := d2.Feature(j.ID); j2.Joint[0].At == nil || j2.Joint[0].Anchor != AnchorCentre {
		t.Fatalf("the anchor wasn't saved: %+v", j2.Joint[0])
	}
}

// edgeNear is the edge of f's body whose middle is nearest p.
func edgeNear(d *Document, f *Feature, p geom.Vec3) (int, *brep.Edge) {
	var best *brep.Edge
	bd, key := math.Inf(1), 0
	for _, r := range d.Bodies {
		if r.Owner != f.ID {
			continue
		}
		for _, e := range r.Body.Edges() {
			if dd := e.Curve.Eval((e.T0 + e.T1) / 2).Dist(p); dd < bd {
				best, bd, key = e, dd, r.Key
			}
		}
	}
	return key, best
}

func ownerBounds(d *Document, f *Feature) geom.Box {
	var b geom.Box
	for _, r := range d.Bodies {
		if r.Owner == f.ID {
			b.Union(r.Body.Bounds())
		}
	}
	return b
}

// The deck box made as it is in the app, by picking faces and edges: a
// joint between two faces turns the moving part only as far as bringing
// the faces together takes (the cards stay lengthwise in the box), a hinge
// on two edges that already lie together leaves the lid shut, and opened
// by its drive the lid lets the spring lift the deck.
func TestDeckBoxByClicks(t *testing.T) {
	d := New()
	shell := exBox(d, "Box", -37, -49.5, 0, 74, 99, 40, "")
	exBox(d, "Pocket", -34, -46.5, 3, 68, 93, 40, "Cut")
	plat := exBox(d, "Platform", -33, -45.5, 60, 66, 91, 4, "")
	cards := exBox(d, "Cards", -31.5, -44, 90, 63, 88, 16, "")
	lid := exBox(d, "Lid", -37, -49.5, 40, 74, 99, 3, "")
	d.Regenerate()
	mustOK(t, d.Features...)
	end := func(key int, fc *brep.Face) JointRef {
		j, err := d.JointRefFor(key, fc, nil, nil, geom.Vec3{})
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	// the platform slides on the pocket's floor (up, at z 3)
	var floor JointRef
	for _, r := range d.Bodies {
		for _, fc := range r.Body.Faces() {
			if fr := FaceFrame(r.Body, fc); r.Owner == shell.ID && fr.Z.Dist(geom.ZAxis) < 1e-6 && math.Abs(fr.O.Z-3) < 1e-6 {
				floor = end(r.Key, fc)
			}
		}
	}
	lift := d.Insert(NewJoint(floor, end(flatFace(t, d, plat, geom.ZAxis.Neg())), "Slider"))
	lift.Inputs["Distance"] = "17"
	lift.Inputs["Distance min"], lift.Inputs["Distance max"] = "0", "41"
	lift.Inputs["Spring"], lift.Inputs["Spring free"], lift.Inputs["Damping"] = "0.06", "77", "0.003"
	d.Insert(NewJoint(end(flatFace(t, d, plat, geom.ZAxis)), end(flatFace(t, d, cards, geom.ZAxis.Neg())), "Rigid"))
	sk, se := edgeNear(d, shell, geom.V3(0, 49.5, 40))
	lk, le := edgeNear(d, lid, geom.V3(0, 49.5, 40))
	ha, _ := d.JointRefFor(sk, nil, se, nil, geom.V3(0, 49.5, 40))
	hb, _ := d.JointRefFor(lk, nil, le, nil, geom.V3(0, 49.5, 40))
	hinge := d.Insert(NewJoint(ha, hb, "Revolute"))
	hinge.Inputs["Angle min"], hinge.Inputs["Angle max"] = "0", "110"
	hinge.Inputs["Drive"], hinge.Inputs["Drive value"] = "Position", "105"
	hinge.Inputs["Drive speed"], hinge.Inputs["Drive force"] = "60", "400"
	d.Regenerate()
	mustOK(t, d.Features...)
	for _, c := range []struct {
		f      *Feature
		lo, hi geom.Vec3
	}{
		{plat, geom.V3(-33, -45.5, 20), geom.V3(33, 45.5, 24)},
		{cards, geom.V3(-31.5, -44, 24), geom.V3(31.5, 44, 40)},
		{lid, geom.V3(-37, -49.5, 40), geom.V3(37, 49.5, 43)},
	} {
		if b := ownerBounds(d, c.f); b.Min.Dist(c.lo) > 1e-6 || b.Max.Dist(c.hi) > 1e-6 {
			t.Fatalf("%s is at %v, want %v – %v", c.f.Name, b, c.lo, c.hi)
		}
	}
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Warn) > 0 {
		t.Fatalf("warnings: %v", mo.Warn)
	}
	mo.Run(2.5)
	v := mo.JointValues()
	if v[hinge.ID] < 104 || v[lift.ID] < 40.5 {
		t.Fatalf("after 2.5 s the lid is at %.1f° and the platform %.1f mm up", v[hinge.ID], v[lift.ID])
	}
}
