package doc

// Links (M23): one joint's motion driving another's. A gear pair turns
// the follower by the teeth's ratio; a rack and pinion slides the rack by
// the pinion's pitch radius times its angle; a cam pushes a flat follower
// out as far as the cam's outline reaches toward it as it turns. The
// follower's motion input is written from the driver's before each
// regeneration (so a joint's slider, Play and a motion study all carry
// through), and in a motion study the link is a constraint between the two
// joints' coordinates.

import (
	"fmt"
	"math"
	"strings"

	"forma/brep"
	"forma/geom"
)

// Link types (input "Type").
var LinkTypes = []string{"Gears", "Rack and pinion", "Cam"}

// LinkInputs: the type; the ratio ("auto": from the gears on the joints'
// axes), in the follower's units (° or mm) per the driver's; the offset,
// the follower's value with the driver at 0 (set when the link is made, so
// nothing jumps).
var LinkInputs = [][2]string{{"Type", "Gears"}, {"Ratio", "auto"}, {"Offset", ""}}

// NewLink links follower's motion to driver's.
func NewLink(driver, follower *Feature) *Feature {
	f := withInputs(&Feature{Kind: KLink, Sources: []int{driver.ID, follower.ID}}, LinkInputs)
	f.Inputs["Type"] = "Gears"
	if MotionInput(driver) != MotionInput(follower) {
		f.Inputs["Type"] = "Rack and pinion"
	}
	return f
}

// linkInfo is what a link works out (kept on the feature for the UI and the
// motion study).
type linkInfo struct {
	ratio  float64 // follower units per driver unit (gears, rack)
	offset float64
	cam    *camTable
	sign   float64 // a cam: which way the follower goes as the cam's reach grows
	note   string
}

// camTable is a cam's reach toward its follower over a turn: reach[i] at
// 360·i/len degrees from its zero (the driver at 0), mm.
type camTable struct {
	reach []float64
}

func (c *camTable) at(deg float64) (float64, float64) {
	n := len(c.reach)
	x := math.Mod(deg/360*float64(n), float64(n))
	if x < 0 {
		x += float64(n)
	}
	i := int(x)
	t := x - float64(i)
	a, b := c.reach[i%n], c.reach[(i+1)%n]
	return a + (b-a)*t, (b - a) * float64(n) / 360 // mm, mm/°
}

// linkEnds are a link's two joints.
func (d *Document) linkEnds(f *Feature) (*Feature, *Feature, error) {
	if len(f.Sources) != 2 {
		return nil, nil, fmt.Errorf("a link joins two joints")
	}
	dj, fj := d.Feature(f.Sources[0]), d.Feature(f.Sources[1])
	if dj == nil || fj == nil || dj.Kind != KJoint || fj.Kind != KJoint {
		return nil, nil, fmt.Errorf("a joint it links is gone")
	}
	if MotionInput(dj) == "" || MotionInput(fj) == "" {
		return nil, nil, fmt.Errorf("a rigid joint can't be linked")
	}
	if dj == fj {
		return nil, nil, fmt.Errorf("it links a joint to itself")
	}
	return dj, fj, nil
}

// jointValue is a joint's motion input's value, held within its limits.
func (d *Document) jointValue(j *Feature) (float64, error) {
	in := MotionInput(j)
	v, err := d.input(j, in)
	if err != nil {
		return 0, err
	}
	if lo, hi, ok := d.Limits(j, in); ok {
		v = math.Max(lo, math.Min(hi, v))
	}
	return v, nil
}

// partCentre is the middle of the bodies a joint end moves (as last built).
func (d *Document) partCentre(j JointRef) (geom.Vec3, bool) {
	var b geom.Box
	for _, i := range refBodies(d.Bodies, j) {
		b.Union(d.Bodies[i].Body.Bounds())
	}
	if b.Empty() {
		return geom.Vec3{}, false
	}
	return b.Center(), true
}

// movingEnd is a joint's moving end (the one it moved).
func movingEnd(j *Feature) JointRef {
	if len(j.Joint) == 2 && j.Joint[0].Feature == j.Moved && j.Joint[1].Feature != j.Moved {
		return j.Joint[0]
	}
	return j.Joint[1]
}

// linkRatio works out a link's ratio and its cam (from the design as last
// built); ok is false when it can't yet (the joints not placed).
func (d *Document) linkRatio(f *Feature, dj, fj *Feature) (linkInfo, bool, error) {
	var li linkInfo
	if dj.JointAxis.Z == (geom.Vec3{}) || fj.JointAxis.Z == (geom.Vec3{}) {
		return li, false, nil
	}
	da, fa := dj.JointAxis, fj.JointAxis
	typ := f.Inputs["Type"]
	auto := strings.TrimSpace(f.Inputs["Ratio"]) == "" || strings.EqualFold(strings.TrimSpace(f.Inputs["Ratio"]), "auto")
	if typ != "Cam" && !auto {
		r, err := d.Eval(f.Inputs["Ratio"])
		if err != nil {
			return li, true, fmt.Errorf("ratio: %v", err)
		}
		li.ratio = r
		return li, true, nil
	}
	switch typ {
	case "Gears":
		if MotionInput(dj) != "Angle" || MotionInput(fj) != "Angle" {
			return li, true, fmt.Errorf("gears link two revolute joints")
		}
		_, gd, ok1 := d.gearOnAxis(da)
		_, gf, ok2 := d.gearOnAxis(fa)
		if !ok1 || !ok2 {
			return li, true, fmt.Errorf("no gear on each joint's axis: give the ratio")
		}
		if math.Abs(da.Z.Cross(fa.Z).Len()) > 1e-3 {
			return li, true, fmt.Errorf("the gears' axes aren't parallel")
		}
		// meshing outside each other they turn opposite ways (as seen along
		// one axis)
		li.ratio = -float64(gd.Teeth) / float64(gf.Teeth) * math.Copysign(1, da.Z.Dot(fa.Z))
		li.note = fmt.Sprintf("%d : %d teeth", gd.Teeth, gf.Teeth)
	case "Rack and pinion":
		rev, sl := dj, fj
		if MotionInput(dj) == "Distance" {
			rev, sl = fj, dj
		}
		if MotionInput(rev) != "Angle" || MotionInput(sl) != "Distance" {
			return li, true, fmt.Errorf("a rack and pinion links a revolute joint and a slider")
		}
		ax := rev.JointAxis
		_, g, ok := d.gearOnAxis(ax)
		if !ok {
			return li, true, fmt.Errorf("no gear on the revolute joint's axis: give the ratio (mm per degree)")
		}
		// the pitch point on the side of the rack: turning by +1° moves it
		// along a × n by r·π/180; the rack slides along its joint's axis
		c, ok := d.partCentre(movingEnd(sl))
		if !ok {
			return li, false, nil
		}
		n := c.Sub(ax.O)
		n = n.Sub(ax.Z.Scale(n.Dot(ax.Z)))
		if n.Len() < 1e-9 {
			return li, true, fmt.Errorf("the rack is on the pinion's axis")
		}
		sign := math.Copysign(1, ax.Z.Cross(n.Norm()).Dot(sl.JointAxis.Z))
		mmPerDeg := sign * g.Pitch() * math.Pi / 180
		li.ratio = mmPerDeg
		if rev == fj {
			li.ratio = 1 / mmPerDeg
		}
		li.note = fmt.Sprintf("%.3f mm a degree (a %.2f mm pitch radius)", math.Abs(mmPerDeg), g.Pitch())
	case "Cam":
		if MotionInput(dj) != "Angle" || MotionInput(fj) != "Distance" {
			return li, true, fmt.Errorf("a cam turns on a revolute joint and pushes a slider")
		}
		cam, sign, err := d.camOf(dj, fj)
		if err != nil {
			return li, true, err
		}
		if cam == nil {
			return li, false, nil
		}
		li.cam, li.sign = cam, sign
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, r := range cam.reach {
			lo, hi = math.Min(lo, r), math.Max(hi, r)
		}
		li.note = fmt.Sprintf("a %.2f mm lift", hi-lo)
	default:
		return li, true, fmt.Errorf("no link type %q", typ)
	}
	return li, true, nil
}

// camOf is the cam's reach over a turn toward the follower: the driver's
// part as last built, turned back to the driver's 0.
func (d *Document) camOf(dj, fj *Feature) (*camTable, float64, error) {
	ax := dj.JointAxis
	s := fj.JointAxis.Z
	if math.Abs(s.Dot(ax.Z)) > 0.999 {
		return nil, 0, fmt.Errorf("the follower slides along the cam's axis")
	}
	idx := refBodies(d.Bodies, movingEnd(dj))
	if len(idx) == 0 {
		return nil, 0, nil
	}
	c, ok := d.partCentre(movingEnd(fj))
	if !ok {
		return nil, 0, nil
	}
	// the follower's side of the cam, along its slide
	sign := math.Copysign(1, c.Sub(ax.O).Dot(s))
	dir := s.Scale(sign)
	dir = dir.Sub(ax.Z.Scale(dir.Dot(ax.Z))).Norm()
	theta, err := d.jointValue(dj)
	if err != nil {
		return nil, 0, err
	}
	var pts []geom.Vec3
	for _, i := range idx {
		b := d.Bodies[i].Body
		m := brep.Tessellate(b, brep.DefaultMeshOptions(b))
		for _, p := range m.Pos {
			// back to the driver's 0
			pts = append(pts, geom.Rotate(ax.O, ax.Z, -theta*math.Pi/180).Pt(p).Sub(ax.O))
		}
	}
	const n = 720
	t := &camTable{reach: make([]float64, n)}
	for i := 0; i < n; i++ {
		r := geom.Rotate(geom.Vec3{}, ax.Z, float64(i)/n*2*math.Pi)
		best := math.Inf(-1)
		for _, p := range pts {
			best = math.Max(best, r.Pt(p).Dot(dir))
		}
		t.reach[i] = best
	}
	return t, sign, nil
}

// follow is a link's follower's value for the driver's v.
func (li linkInfo) follow(v float64) float64 {
	if li.cam != nil {
		r, _ := li.cam.at(v)
		return li.offset + li.sign*r
	}
	return li.offset + li.ratio*v
}

// applyLinks writes the linked joints' values from their drivers before a
// regeneration; it says whether a link couldn't be worked out yet (the
// joints not placed: one more regeneration does it).
func (d *Document) applyLinks() bool {
	pending := false
	active := d.ActiveCount()
	for i, f := range d.Features {
		if f.Kind != KLink || i >= active || f.Off {
			continue
		}
		f.link = nil
		dj, fj, err := d.linkEnds(f)
		if err != nil {
			continue
		}
		li, ok, err := d.linkRatio(f, dj, fj)
		if err != nil || !ok {
			pending = pending || (!ok && err == nil)
			continue
		}
		dv, err := d.jointValue(dj)
		if err != nil {
			continue
		}
		if strings.TrimSpace(f.Inputs["Offset"]) == "" {
			// made now: the follower stays where it is
			fv, err := d.jointValue(fj)
			if err != nil {
				continue
			}
			li.offset = 0
			f.Inputs["Offset"] = num(math.Round((fv-li.follow(dv))*1e6) / 1e6)
		}
		off, err := d.Eval(f.Inputs["Offset"])
		if err != nil {
			continue
		}
		li.offset = off
		f.link = &li
		in := MotionInput(fj)
		v := li.follow(dv)
		if lo, hi, ok := d.Limits(fj, in); ok {
			v = math.Max(lo, math.Min(hi, v))
		}
		if s := num(math.Round(v*1e6) / 1e6); fj.Inputs[in] != s {
			fj.Inputs[in] = s
		}
	}
	return pending
}

// buildLink checks a link (it makes no bodies).
func (d *Document) buildLink(f *Feature) error {
	dj, fj, err := d.linkEnds(f)
	if err != nil {
		return err
	}
	if d.Index(f.ID) < d.Index(dj.ID) || d.Index(f.ID) < d.Index(fj.ID) {
		return fmt.Errorf("a link comes after the joints it links")
	}
	li, ok, err := d.linkRatio(f, dj, fj)
	if err != nil {
		return err
	}
	if ok && li.note != "" {
		f.Warn = li.note
	}
	return nil
}

// LinkedBy is the link driving a joint, if any.
func (d *Document) LinkedBy(joint int) *Feature {
	for _, f := range d.Features {
		if f.Kind == KLink && f.Active && len(f.Sources) == 2 && f.Sources[1] == joint {
			return f
		}
	}
	return nil
}

// LinkRatio is a link's ratio as last worked out (follower units per
// driver unit; a cam's slope at the driver's 0), and whether it is a cam.
func (f *Feature) LinkRatio() (float64, bool) {
	if f.link == nil {
		return 0, false
	}
	if f.link.cam != nil {
		_, s := f.link.cam.at(0)
		return s, true
	}
	return f.link.ratio, false
}
