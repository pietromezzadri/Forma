package doc

// Teeth in a motion study (M23): every gear and rack step gives the part it
// ended up in (on its own, or joined into a lid, a tray…) its teeth, so
// two parts whose teeth are placed in mesh drive each other by them
// (dyn/teeth.go) — no link needed, and none happens out of mesh.

import (
	"fmt"
	"math"

	"forma/dyn"
	"forma/geom"
)

// teethOf is a gear or rack step's teeth as it was built (mm and degrees
// made metres and radians), with points in its solid (mm): inside its first
// tooth, and deeper in (a rack's base, a gear's hub), where a coarse
// distance field still finds it.
func (d *Document) teethOf(f *Feature) (dyn.Teeth, []geom.Vec3, error) {
	in := func(k string) float64 {
		v, err := d.input(f, k)
		if err != nil {
			return math.NaN()
		}
		return v
	}
	var t dyn.Teeth
	switch f.Kind {
	case KGear:
		g, err := d.GearSpecOf(f)
		if err != nil {
			return t, nil, err
		}
		fr, err := d.GearAxis(f)
		if err != nil {
			return t, nil, err
		}
		w := in("Thickness")
		n := 0
		if g.Segment > 0 && g.Segment < 360 {
			n = max(1, int(math.Round(g.Segment/360*float64(g.Teeth))))
		}
		t = dyn.Teeth{O: fr.O.Scale(1e-3), X: fr.X, Y: fr.Y, Z: fr.Z, Module: g.Module * 1e-3,
			Pressure: g.Pressure * math.Pi / 180, Backlash: g.Backlash * 1e-3, Count: g.Teeth,
			Phase: g.Phase * math.Pi / 180, Sector: n, Width: w * 1e-3}
		at := func(r float64) geom.Vec3 {
			return fr.O.Add(fr.X.Scale(math.Cos(t.Phase) * r)).Add(fr.Y.Scale(math.Sin(t.Phase) * r)).Add(fr.Z.Scale(w / 2))
		}
		return t, []geom.Vec3{at(g.Pitch()), at(g.Pitch() - 1.6*g.Module)}, nil
	case KRack:
		along, ok1 := ParseDir(f.Inputs["Along"])
		toward, ok2 := ParseDir(f.Inputs["Teeth toward"])
		if !ok1 || !ok2 {
			return t, nil, fmt.Errorf("no direction")
		}
		o := geom.V3(in("X"), in("Y"), in("Z"))
		m := in("Module")
		t = dyn.Teeth{Rack: true, O: o.Scale(1e-3), X: along, Y: toward, Z: along.Cross(toward), Module: m * 1e-3,
			Pressure: in("Pressure angle") * math.Pi / 180, Backlash: in("Backlash") * 1e-3,
			Count: int(math.Round(in("Teeth"))), Width: in("Width") * 1e-3}
		if t.Pressure == 0 || math.IsNaN(t.Pressure) {
			t.Pressure = 20 * math.Pi / 180
		}
		// inside the first tooth, a little under its pitch line, and in the
		// middle of the base under it
		first := o.Add(along.Scale(math.Pi * m / 2))
		return t, []geom.Vec3{first.Sub(toward.Scale(0.3 * m)), first.Sub(toward.Scale(1.25*m + in("Base")/2))}, nil
	}
	return t, nil, fmt.Errorf("not a gear or rack")
}

// addTeeth puts each gear and rack on the study's part it is in now: the
// part whose solid holds a point of its first tooth, carried where the
// design's joints have moved that part (BodyRef.Moved). bodyOf is the
// study's body for a design body.
func (mo *Motion) addTeeth(d *Document, bodyOf func(r *BodyRef) (int, bool)) {
	m := mo.Model
	for _, f := range d.Features {
		if (f.Kind != KGear && f.Kind != KRack) || !f.Active || f.Err != "" {
			continue
		}
		t, pts, err := d.teethOf(f)
		if err != nil || t.Count < 1 || t.Module <= 0 {
			continue
		}
		best, bestD := -1, 0.0
		var move geom.Xform
		for _, r := range d.Bodies {
			bi, ok := bodyOf(r)
			if !ok || m.Bodies[bi].Collision == nil {
				continue
			}
			x := geom.Identity
			if r.Moved != nil {
				x = *r.Moved
			}
			for _, pt := range pts {
				q := x.Pt(pt)
				if !r.Body.Bounds().Contains(q) {
					continue
				}
				if s := m.Bodies[bi].Collision.Sample(q.Scale(1e-3)); s < -1e-6 && (best < 0 || s < bestD) {
					best, bestD, move = bi, s, x
				}
			}
		}
		if best < 0 {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s isn't on any moving part's solid: its teeth are left out", f.Name))
			continue
		}
		t.O = move.Pt(t.O.Scale(1e3)).Scale(1e-3)
		t.X, t.Y, t.Z = move.Dir(t.X).Norm(), move.Dir(t.Y).Norm(), move.Dir(t.Z).Norm()
		m.Bodies[best].Teeth = append(m.Bodies[best].Teeth, t)
	}
}

// weldedApart keeps a joint's two parts, and whatever is welded to each,
// from touching: a pin welded to a lid turns in its hole in the box the
// lid is hinged on.
func (mo *Motion) weldedApart() {
	m := mo.Model
	seen := map[[2]int]bool{}
	for _, j := range m.Joints {
		if j.Kind == dyn.Rigid || j.Kind == dyn.Free || j.Parent < 0 {
			continue
		}
		for _, a := range rigidCluster(m, j.Parent) {
			for _, b := range rigidCluster(m, j.Child) {
				if a == b {
					continue
				}
				k := [2]int{min(a, b), max(a, b)}
				if !seen[k] {
					seen[k] = true
					m.NoContact = append(m.NoContact, k)
				}
			}
		}
	}
}
