package doc

// Links and springs in a motion study (M23). A link is a dyn.Couple
// between its two joints' coordinates: the follower moves with the driver
// at the gears' or the rack's ratio, or rides the cam's outline (one-sided:
// it can lift off and fall back). A spring step adds its rate to its
// slider's coordinate, free at the distance its free length gives, and is
// drawn stretching with the joint (Poses).

import (
	"fmt"
	"math"

	"forma/dyn"
	"forma/geom"
)

// motionSpring is a spring step drawn in the study.
type motionSpring struct {
	group  int // its body's ExplodeGroup
	coord  dyn.CoordRef
	base   geom.Vec3 // mm: its foot, and its axis toward its top
	axis   geom.Vec3
	length float64 // mm, as built
	start  float64 // length = end + distance − start
	end    float64
}

// siOf is how many SI units (rad, m) one of a joint input's units is.
func siOf(input string) float64 {
	if input == "Angle" {
		return math.Pi / 180
	}
	return 1e-3
}

// coordOf is the dyn coordinate a joint feature's input is in the study
// (ok false: the joint isn't in it).
func (mo *Motion) coordOf(feature int, input string) (dyn.CoordRef, bool) {
	for _, mj := range mo.joints {
		if mj.feature != feature {
			continue
		}
		j := mo.Model.Joints[mj.joint]
		k := 0
		if j.Kind == dyn.Cylindrical && input == "Distance" {
			k = 1
		}
		if k >= len(j.Coords) {
			return dyn.CoordRef{}, false
		}
		return dyn.CoordRef{Joint: mj.joint, Coord: k}, true
	}
	return dyn.CoordRef{}, false
}

// addLinks turns the design's links into couples (before the model is
// built). The follower's own drive is dropped: the link drives it.
func (mo *Motion) addLinks(d *Document) {
	for _, f := range d.Features {
		if f.Kind != KLink || !f.Active || f.Err != "" {
			continue
		}
		dj, fj, err := d.linkEnds(f)
		if err != nil {
			continue
		}
		if f.link == nil {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s: its ratio isn't worked out yet: left out", f.Name))
			continue
		}
		din, fin := MotionInput(dj), MotionInput(fj)
		dc, ok1 := mo.coordOf(dj.ID, din)
		fc, ok2 := mo.coordOf(fj.ID, fin)
		if !ok1 || !ok2 {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s: a joint it links isn't in the study: left out", f.Name))
			continue
		}
		li := *f.link
		sd, sf := siOf(din), siOf(fin)
		cp := &dyn.Couple{Name: f.Name, Driver: dc, Follower: fc}
		if li.cam != nil {
			cam := li.cam
			cp.Fn = func(q float64) (float64, float64) {
				r, s := cam.at(q / sd)
				return (li.offset + li.sign*r) * sf, li.sign * s * sf / sd
			}
			cp.OneSided, cp.Sign = true, li.sign
		} else {
			cp.Fn = dyn.Linear(li.ratio*sf/sd, li.offset*sf)
		}
		fol := &mo.Model.Joints[fc.Joint].Coords[fc.Coord]
		if fol.Drive.Mode != dyn.NoDrive {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s is driven by %s: its own drive is left out", fj.Name, f.Name))
			fol.Drive = dyn.Drive{}
		}
		mo.Model.Couples = append(mo.Model.Couples, cp)
		// the link stands for their teeth (or the cam's face): the parts
		// welded to its two joints' moving parts don't touch each other
		a := rigidCluster(mo.Model, mo.Model.Joints[dc.Joint].Child)
		b := rigidCluster(mo.Model, mo.Model.Joints[fc.Joint].Child)
		for _, i := range a {
			for _, k := range b {
				if i != k {
					mo.Model.NoContact = append(mo.Model.NoContact, [2]int{i, k})
				}
			}
		}
	}
}

// rigidCluster is a body and every body welded to it by rigid joints.
func rigidCluster(m *dyn.Model, body int) []int {
	in := map[int]bool{body: true}
	for grew := true; grew; {
		grew = false
		for _, j := range m.Joints {
			if j.Kind != dyn.Rigid || j.Parent < 0 {
				continue
			}
			if in[j.Parent] != in[j.Child] {
				in[j.Parent], in[j.Child], grew = true, true, true
			}
		}
	}
	out := make([]int, 0, len(in))
	for i := range in {
		out = append(out, i)
	}
	return out
}

// dropLinkedKeys takes the keys off joints a link drives (after setupKeys).
func (mo *Motion) dropLinkedKeys() {
	keyed := mo.keyed[:0]
	for _, k := range mo.keyed {
		linked := false
		for _, cp := range mo.Model.Couples {
			if cp.Follower.Joint == k.joint {
				linked = true
			}
		}
		if linked {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s is driven by a link: its keys are left out", mo.Model.Joints[k.joint].Name))
			continue
		}
		keyed = append(keyed, k)
	}
	mo.keyed = keyed
}

// isSpringBody: a body a spring step made (not a part of the study: it is
// drawn stretching instead).
func (d *Document) isSpringBody(r *BodyRef) bool {
	if r.Comp != 0 {
		return false
	}
	f := d.Feature(r.Owner)
	return f != nil && f.Kind == KSpring
}

// addSprings puts each spring's rate on its joint (before the model is
// built), with the joint's own spring if it has one.
func (mo *Motion) addSprings(d *Document) {
	for _, f := range d.Features {
		if f.Kind != KSpring || !f.Active || f.Err != "" {
			continue
		}
		s, err := d.springOf(f)
		if err != nil {
			continue
		}
		rate, rest, _ := d.SpringOn(f)
		c, ok := mo.coordOf(s.joint.ID, "Distance")
		if !ok {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s: its joint isn't in the study: left out", f.Name))
			continue
		}
		co := &mo.Model.Joints[c.Joint].Coords[c.Coord]
		k := rate * 1e3 // N/mm → N/m
		r := rest * 1e-3
		if tot := co.Stiffness + k; tot > 0 {
			co.Rest = (co.Stiffness*co.Rest + k*r) / tot
			co.Stiffness = tot
		}
		ms := motionSpring{coord: c, base: s.base, axis: s.axis, length: s.length, start: s.start, end: s.end}
		ms.group = -1 << 30
		for _, br := range d.Bodies {
			if br.Owner == f.ID && br.Comp == 0 {
				ms.group = ExplodeGroup(0, br.Key)
			}
		}
		mo.springs = append(mo.springs, ms)
	}
}

// springPose is how a spring is drawn now: stretched along its axis about
// its foot to its length, carried with the part its foot is on.
func (mo *Motion) springPose(s motionSpring) geom.Xform {
	j := mo.Model.Joints[s.coord.Joint]
	dist := j.Coords[s.coord.Coord].Q * 1e3
	l := math.Abs(s.end + dist - s.start)
	k := 1.0
	if s.length > 1e-9 {
		k = math.Max(0.02, l/s.length)
	}
	a := s.axis
	var x geom.Xform
	for i, e := range []geom.Vec3{geom.XAxis, geom.YAxis, geom.ZAxis} {
		x.R[i] = e.Add(a.Scale(a.Dot(e) * (k - 1)))
	}
	x.T = s.base.Sub(x.Dir(s.base))
	if j.Parent >= 0 && !mo.Model.Bodies[j.Parent].Fixed {
		p := mo.Model.Bodies[j.Parent].X
		x = x.Then(geom.Xform{R: p.R, T: p.T.Scale(1e3)})
	}
	return x
}
