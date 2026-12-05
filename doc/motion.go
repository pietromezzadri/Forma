package doc

// Motion studies (M17): the design's parts as rigid bodies under gravity,
// joined by its joints with their springs, friction and drives, touching
// each other and the floor, the circuit's motors and servos turning them
// and feeling what they turn. The parts are what move together: a
// component, or a body of the design's own (by ExplodeGroup); the
// simulation is package dyn's.

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"forma/brep"
	"forma/dyn"
	"forma/elec"
	"forma/geom"
)

// MotionSettings are a design's motion-study settings. The zero value is
// the default: gravity, a floor under the design, PLA, loose parts fixed.
type MotionSettings struct {
	NoGravity bool    `json:"noGravity,omitempty"`
	NoFloor   bool    `json:"noFloor,omitempty"`
	Density   float64 `json:"density,omitempty"`  // g/cm³ (0: 1.24, PLA)
	Friction  float64 `json:"friction,omitempty"` // between parts (0: 0.5)
	// LooseFall: a part joined to nothing and not grounded falls (a car on
	// its wheels); otherwise it stays where it is.
	LooseFall bool `json:"looseFall,omitempty"`
	// NoContact: parts pass through each other (only the floor and wheels).
	NoContact bool `json:"noContact,omitempty"`
}

// Settings are the design's motion settings (a fresh default set if none).
func (d *Document) MotionSettings() MotionSettings {
	if d.Motion == nil {
		return MotionSettings{}
	}
	return *d.Motion
}

func (s MotionSettings) density() float64 {
	if s.Density > 0 {
		return s.Density
	}
	return 1.24
}

// Motion is a running motion study.
type Motion struct {
	Model *dyn.Model
	// Parts are the bodies of the model in order: which part (ExplodeGroup)
	// each is, its name and whether it is fixed.
	Parts []MotionPart
	// Study is the circuit's (nil without one): its board and parts run in
	// step with the mechanism.
	Study *Study
	// Warn lists what the study had to leave out or work round.
	Warn []string

	joints []motionJoint
	drives []motionDrive
	left   float64

	keyed          []keyedJoint   // driven from the keys (motion_keys.go)
	springs        []motionSpring // spring steps, drawn stretching (motion_links.go)
	throttle, turn float64
}

// MotionPart is a part of the study.
type MotionPart struct {
	Group int
	Name  string
	Fixed bool
	Mass  float64 // kg
}

type motionJoint struct {
	feature int // the joint feature
	joint   int // dyn joint
	input   string
	angular bool
	centre  geom.Vec3 // the moving part's middle (mm), where the design has it
}

// motionDrive couples a circuit part to a joint coordinate: q = (φ − zero)
// · ratio, in the joint's units (° or mm) per shaft degree.
type motionDrive struct {
	part  elec.Part
	joint int // dyn joint
	ratio float64
	zero  float64
	// per shaft radian: the joint's SI units (rad or m)
	per float64
}

// MotionStep is the step the mechanism (and the circuit with it) is run in.
const MotionStep = 0.001

// NewMotion builds a motion study of the design as it stands.
func (d *Document) NewMotion() (*Motion, error) {
	set := d.MotionSettings()
	mo := &Motion{Model: &dyn.Model{}}
	m := mo.Model
	m.NoGravity = set.NoGravity

	// the parts
	type part struct {
		group  int
		name   string
		bodies []*brep.Body
		comp   *Feature
	}
	var parts []*part
	byGroup := map[int]*part{}
	var all geom.Box
	for _, r := range d.Bodies {
		if d.isSpringBody(r) {
			continue
		}
		g := ExplodeGroup(r.Comp, r.Key)
		p := byGroup[g]
		if p == nil {
			p = &part{group: g, name: r.Name}
			if r.Comp != 0 {
				p.comp = d.Feature(r.Comp)
				if p.comp != nil {
					p.name = p.comp.Name
				}
			}
			byGroup[g] = p
			parts = append(parts, p)
		}
		p.bodies = append(p.bodies, r.Body)
		all.Union(r.Body.Bounds())
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("the design has no parts")
	}
	groupOf := func(j JointRef) int {
		for _, r := range d.Bodies {
			if r.Comp != 0 && r.Comp == j.Feature {
				return r.Comp
			}
		}
		return -j.Key
	}

	// which joint moves which part (the last active one: as the design
	// places it)
	type jinfo struct {
		f             *Feature
		parent, child int // groups
		index         int // in the timeline
	}
	moved := map[int]*jinfo{}
	for i, f := range d.Features {
		if f.Kind != KJoint || !f.Active || f.Err != "" || f.Moved == 0 || len(f.Joint) != 2 {
			continue
		}
		mi := 1
		if f.Joint[0].Feature == f.Moved && f.Joint[1].Feature != f.Moved {
			mi = 0
		}
		child, parent := groupOf(f.Joint[mi]), groupOf(f.Joint[1-mi])
		if byGroup[child] == nil || byGroup[parent] == nil || child == parent {
			continue
		}
		if was := moved[child]; was != nil {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s is moved by both %s and %s: %s is used", byGroup[child].name, was.f.Name, f.Name, f.Name))
		}
		moved[child] = &jinfo{f: f, parent: parent, child: child, index: i}
	}
	// a joint whose parent is moved by a later joint: the design doesn't
	// carry the child with it, so neither can the study
	for g, ji := range moved {
		if pj := moved[ji.parent]; pj != nil && pj.index > ji.index {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s comes before %s, which moves the part it is on: put it after", ji.f.Name, pj.f.Name))
			delete(moved, g)
		}
	}
	// a loop of joints (a part joined back to one of its own children)
	for g := range moved {
		seen := map[int]bool{}
		for c := g; moved[c] != nil; c = moved[c].parent {
			if seen[c] {
				mo.Warn = append(mo.Warn, fmt.Sprintf("the joints round %s go in a loop: %s left out", byGroup[g].name, moved[g].f.Name))
				delete(moved, g)
				break
			}
			seen[c] = true
		}
	}

	rho := set.density() * 1e-6 // kg/mm³
	index := map[int]int{}
	for _, p := range parts {
		b := &dyn.Body{Name: p.name}
		grounded := p.comp != nil && Grounded(p.comp)
		_, isMoved := moved[p.group]
		b.Fixed = grounded || (!isMoved && !set.LooseFall)
		if !b.Fixed {
			dens := rho
			if p.comp != nil {
				if s := strings.TrimSpace(p.comp.Inputs["Density"]); s != "" {
					if v, err := d.Eval(s); err == nil && v > 0 {
						dens = v * 1e-6
					}
				}
			}
			mass, com, inertia := partMass(p.bodies, dens)
			if mass <= 0 {
				mo.Warn = append(mo.Warn, fmt.Sprintf("%s has no volume: left fixed", p.name))
				b.Fixed = true
			} else {
				b.Mass, b.COM, b.I = mass, com, dyn.Mat3(inertia)
			}
		}
		if !set.NoContact || !b.Fixed {
			b.Collision = partShape(p.bodies)
		}
		index[p.group] = len(m.Bodies)
		m.Bodies = append(m.Bodies, b)
		mo.Parts = append(mo.Parts, MotionPart{Group: p.group, Name: p.name, Fixed: b.Fixed, Mass: b.Mass})
	}
	if set.NoContact {
		// only the floor and wheels: each part against nothing but the floor
		for i := range m.Bodies {
			for j := i + 1; j < len(m.Bodies); j++ {
				m.NoContact = append(m.NoContact, [2]int{i, j})
			}
		}
	}

	// the joints
	for _, p := range parts {
		ji := moved[p.group]
		bi := index[p.group]
		if m.Bodies[bi].Fixed {
			continue
		}
		if ji == nil {
			m.Joints = append(m.Joints, &dyn.Joint{Name: p.name, Kind: dyn.Free, Child: bi})
			continue
		}
		j, mj, err := d.motionJoint(ji.f, index[ji.parent], bi, p.bodies)
		if err != nil {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s: %v", ji.f.Name, err))
			m.Joints = append(m.Joints, &dyn.Joint{Name: ji.f.Name, Kind: dyn.Rigid, Parent: index[ji.parent], Child: bi})
			continue
		}
		mj.joint = len(m.Joints)
		m.Joints = append(m.Joints, j)
		mo.joints = append(mo.joints, mj)
	}

	// the floor: under the lowest part
	if !set.NoFloor {
		m.HasFloor = true
		m.FloorZ = all.Min.Z * 1e-3
	}
	if f := set.Friction; f > 0 {
		for _, b := range m.Bodies {
			b.Friction = f
		}
	}
	mo.addTeeth(d, func(r *BodyRef) (int, bool) {
		if d.isSpringBody(r) {
			return 0, false
		}
		i, ok := index[ExplodeGroup(r.Comp, r.Key)]
		return i, ok
	})
	mo.weldedApart()
	mo.addLinks(d)
	mo.addSprings(d)
	if err := m.Build(); err != nil {
		return nil, err
	}
	mo.setupKeys(d)
	mo.dropLinkedKeys()
	// a car whose body is held where it is can't go anywhere
	if !set.LooseFall {
		for _, mj := range mo.joints {
			j := m.Joints[mj.joint]
			if j.Wheel != nil && j.Parent >= 0 && m.Bodies[j.Parent].Fixed {
				mo.Warn = append(mo.Warn, fmt.Sprintf("%s is on a part held in place: tick Loose parts fall to let the car drive", j.Name))
				break
			}
		}
	}

	// the circuit
	if c := d.circuitFeature(); c != nil {
		st, err := d.NewStudy(c)
		if err != nil {
			mo.Warn = append(mo.Warn, "electronics: "+err.Error())
		} else {
			mo.Study = st
			mo.couple(st)
		}
	}
	return mo, nil
}

// circuitFeature is the design's circuit, if any.
func (d *Document) circuitFeature() *Feature {
	for _, f := range d.Features {
		if f.Kind == KCircuit && f.Active && f.Circuit != nil {
			return f
		}
	}
	return nil
}

// optIn is a joint's setting, its default when it has none.
func (d *Document) optIn(f *Feature, name string, def float64) float64 {
	s := strings.TrimSpace(f.Inputs[name])
	if s == "" {
		return def
	}
	v, err := d.Eval(s)
	if err != nil {
		return def
	}
	return v
}

// motionJoint turns a joint feature into a dyn joint.
func (d *Document) motionJoint(f *Feature, parent, child int, bodies []*brep.Body) (*dyn.Joint, motionJoint, error) {
	mj := motionJoint{feature: f.ID, input: MotionInput(f)}
	var box geom.Box
	for _, b := range bodies {
		box.Union(b.Bounds())
	}
	mj.centre = box.Center()
	ax := f.JointAxis
	j := &dyn.Joint{Name: f.Name, Parent: parent, Child: child,
		Origin: ax.O.Scale(1e-3), Axis: ax.Z}
	switch f.Inputs["Type"] {
	case "Revolute":
		j.Kind = dyn.Revolute
	case "Slider":
		j.Kind = dyn.Slider
	case "Cylindrical":
		j.Kind = dyn.Cylindrical
	default:
		j.Kind = dyn.Rigid
		return j, mj, nil
	}
	ang, err := d.limited(f, "Angle")
	if err != nil {
		return nil, mj, err
	}
	dist, err := d.limited(f, "Distance")
	if err != nil {
		return nil, mj, err
	}
	coord := func(input string, value float64) dyn.Coord {
		si := 1e-3 // mm → m
		if input == "Angle" {
			si = math.Pi / 180
		}
		c := dyn.Coord{Q: value * si}
		if lo, hi, ok := d.Limits(f, input); ok {
			if !math.IsInf(lo, -1) {
				c.Lo, c.HasLo = lo*si, true
			}
			if !math.IsInf(hi, 1) {
				c.Hi, c.HasHi = hi*si, true
			}
		}
		if input != mj.input {
			return c
		}
		// the joint's own settings: forces in N, N·mm; rates in its units
		force := 1.0 // N or N·mm → N or N·m
		if input == "Angle" {
			force = 1e-3
		}
		c.Stiffness = d.optIn(f, "Spring", 0) * force / si
		c.Rest = d.optIn(f, "Spring free", value) * si
		c.Damping = d.optIn(f, "Damping", 0) * force / si
		c.Friction = d.optIn(f, "Friction", 0) * force
		switch f.Inputs["Drive"] {
		case "Speed":
			c.Drive = dyn.Drive{Mode: dyn.Speed, Target: d.optIn(f, "Drive value", 0) * si,
				MaxForce: d.optIn(f, "Drive force", 0) * force}
		case "Position":
			c.Drive = dyn.Drive{Mode: dyn.Position, Target: d.optIn(f, "Drive value", value) * si,
				MaxSpeed: d.optIn(f, "Drive speed", 0) * si, MaxForce: d.optIn(f, "Drive force", 0) * force}
		}
		// driven from the keys (motion_keys.go sets the targets)
		switch f.Inputs["Keys"] {
		case KeysDrive:
			c.Drive = dyn.Drive{Mode: dyn.Speed, MaxForce: d.optIn(f, "Drive force", 0) * force}
		case KeysSteer:
			c.Drive = dyn.Drive{Mode: dyn.Position, MaxSpeed: d.optIn(f, "Drive speed", 120) * si,
				MaxForce: d.optIn(f, "Drive force", 0) * force}
		}
		return c
	}
	switch j.Kind {
	case dyn.Revolute:
		j.Coords = []dyn.Coord{coord("Angle", ang)}
		mj.angular = true
	case dyn.Slider:
		j.Coords = []dyn.Coord{coord("Distance", dist)}
	case dyn.Cylindrical:
		j.Coords = []dyn.Coord{coord("Angle", ang), coord("Distance", dist)}
		mj.angular = true
	}
	if j.Kind == dyn.Revolute && f.Inputs["Wheel"] == "1" {
		w, err := wheelOf(ax, bodies)
		if err != nil {
			return nil, mj, err
		}
		w.Grip = d.optIn(f, "Grip", 0.9)
		j.Wheel = w
	}
	return j, mj, nil
}

// wheelOf is a wheel's tyre: its middle on the axis and its radius, the
// furthest its part reaches from the axis.
func wheelOf(ax geom.Frame, bodies []*brep.Body) (*dyn.Wheel, error) {
	r := 0.0
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, b := range bodies {
		m := brep.Tessellate(b, brep.DefaultMeshOptions(b))
		for _, p := range m.Pos {
			v := p.Sub(ax.O)
			along := v.Dot(ax.Z)
			r = math.Max(r, v.Sub(ax.Z.Scale(along)).Len())
			lo, hi = math.Min(lo, along), math.Max(hi, along)
		}
	}
	if r == 0 {
		return nil, fmt.Errorf("the wheel has no size")
	}
	c := ax.O.Add(ax.Z.Scale((lo + hi) / 2))
	return &dyn.Wheel{Center: c.Scale(1e-3), Radius: r * 1e-3}, nil
}

// partMass is a part's mass (kg), COM (m) and inertia about it (kg·m²) at
// density rho (kg/mm³).
func partMass(bodies []*brep.Body, rho float64) (float64, geom.Vec3, [3][3]float64) {
	var vol float64
	var c geom.Vec3
	var props []brep.MassProps
	for _, b := range bodies {
		mp := brep.Mass(b, 1e-3)
		if mp.Volume <= 0 {
			continue
		}
		props = append(props, mp)
		vol += mp.Volume
		c = c.Add(mp.Centroid.Scale(mp.Volume))
	}
	if vol <= 0 {
		return 0, geom.Vec3{}, [3][3]float64{}
	}
	c = c.Scale(1 / vol)
	// the bodies' inertias moved to the part's centroid (parallel axes)
	var I [3][3]float64
	for _, mp := range props {
		d := mp.Centroid.Sub(c)
		dv := [3]float64{d.X, d.Y, d.Z}
		dd := d.Dot(d)
		for i := 0; i < 3; i++ {
			for k := 0; k < 3; k++ {
				shift := -dv[i] * dv[k]
				if i == k {
					shift += dd
				}
				I[i][k] += mp.Inertia[i][k] + mp.Volume*shift
			}
		}
	}
	// mm⁵ × kg/mm³ = kg·mm² → kg·m²
	for i := 0; i < 3; i++ {
		for k := 0; k < 3; k++ {
			I[i][k] *= rho * 1e-6
		}
	}
	return vol * rho, c.Scale(1e-3), I
}

// partShape is what a part touches with: its bodies' skin, in metres. The
// field's cells are set so the grid has about 400 000 of them, between
// 0.3 and 3 mm; the skin points are spread about 2 mm or more apart.
func partShape(bodies []*brep.Body) *dyn.Shape {
	var pos []geom.Vec3
	var tris [][3]int
	var box geom.Box
	area := 0.0
	for _, b := range bodies {
		m := brep.Tessellate(b, brep.DefaultMeshOptions(b))
		o := len(pos)
		for _, p := range m.Pos {
			pos = append(pos, p.Scale(1e-3))
			box.Add(p)
		}
		for _, t := range m.Tris {
			tris = append(tris, [3]int{int(t[0]) + o, int(t[1]) + o, int(t[2]) + o})
			a, b2, c := m.Pos[t[0]], m.Pos[t[1]], m.Pos[t[2]]
			area += b2.Sub(a).Cross(c.Sub(a)).Len() / 2
		}
	}
	if len(tris) == 0 {
		return nil
	}
	size := box.Max.Sub(box.Min).Add(geom.V3(6, 6, 6))
	cell := math.Cbrt(size.X * size.Y * size.Z / 400000)
	cell = math.Max(0.3, math.Min(3, cell))
	spacing := math.Max(2, math.Sqrt(area/3000))
	return dyn.NewShape(pos, tris, cell*1e-3, spacing*1e-3)
}

// couple wires the circuit's driving parts to their joints: a motor's
// shaft speed comes from the mechanism and its torque goes into it; a
// servo drives its joint to where its signal says, as hard as its stall
// torque lets it.
func (mo *Motion) couple(st *Study) {
	for _, dr := range st.drives {
		var dj = -1
		var angular bool
		for _, mj := range mo.joints {
			if mj.feature == dr.joint {
				dj, angular = mj.joint, mj.angular
			}
		}
		if dj < 0 {
			continue
		}
		// a shaft radian is ratio·180/π of the joint's units, × si for SI
		si := 1e-3
		if angular {
			si = math.Pi / 180
		}
		md := motionDrive{part: dr.part, joint: dj, ratio: dr.ratio, zero: dr.zero, per: dr.ratio * 180 / math.Pi * si}
		switch p := dr.part.(type) {
		case *elec.Motor:
			p.Coupled = true
		case *elec.Servo:
			p.Coupled = true
		}
		mo.drives = append(mo.drives, md)
		// the circuit's motor or servo has the joint: its keys (or drive)
		// would hold it against it
		keyed := mo.keyed[:0]
		for _, k := range mo.keyed {
			if k.joint != dj {
				keyed = append(keyed, k)
			}
		}
		if len(keyed) < len(mo.keyed) {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s is driven by the circuit's %s: its keys are left out", mo.Model.Joints[dj].Name, dr.part.Label()))
		}
		mo.keyed = keyed
		mo.Model.Joints[dj].Coords[0].Drive = dyn.Drive{}
	}
	mo.feedBack()
}

// feedBack sets the circuit's shafts from the mechanism.
func (mo *Motion) feedBack() {
	for _, md := range mo.drives {
		c := &mo.Model.Joints[md.joint].Coords[0]
		switch p := md.part.(type) {
		case *elec.Motor:
			p.Omega = c.Qd / md.per
			p.Angle = c.Q/md.per + md.zero*math.Pi/180
		case *elec.Servo:
			p.Angle = c.Q/md.per*180/math.Pi + md.zero
		}
	}
}

// drive puts the circuit's motors and servos on their joints for a step.
func (mo *Motion) drive() {
	for _, md := range mo.drives {
		c := &mo.Model.Joints[md.joint].Coords[0]
		switch p := md.part.(type) {
		case *elec.Motor:
			// τ = k(V − kω)/R at the shaft; on the joint, per = dq/dφ
			k, r := p.Constants()
			c.Force = k * p.Volts / r / md.per
			c.Slope = k * k / r / (md.per * md.per)
			c.Armature = 1e-6 / (md.per * md.per) // the rotor through the gearbox
		case *elec.Servo:
			if p.Unpowered || !p.Attached() {
				c.Drive = dyn.Drive{}
				continue
			}
			target := (p.Target - md.zero) * math.Pi / 180 * md.per
			c.Drive = dyn.Drive{Mode: dyn.Position, Target: target,
				MaxSpeed: math.Abs(p.Speed * math.Pi / 180 * md.per), MaxForce: p.Stall() / math.Abs(md.per)}
		}
	}
}

// Run advances the study by dt seconds, in whole steps.
func (mo *Motion) Run(dt float64) {
	mo.left += dt
	n := int(mo.left/MotionStep + 1e-9)
	for i := 0; i < n; i++ {
		if mo.Study != nil {
			mo.Study.Sim.Step(MotionStep)
			mo.drive()
		}
		mo.Model.Step(MotionStep)
		if mo.Study != nil {
			mo.feedBack()
		}
	}
	mo.left -= float64(n) * MotionStep
}

// Time is how long the study has run (s).
func (mo *Motion) Time() float64 { return mo.Model.Time }

// Poses are where each part is drawn now: the move from where the design
// has it (mm), by ExplodeGroup.
func (mo *Motion) Poses() map[int]geom.Xform {
	out := map[int]geom.Xform{}
	for i, p := range mo.Parts {
		if p.Fixed {
			continue
		}
		x := mo.Model.Bodies[i].X
		out[p.Group] = geom.Xform{R: x.R, T: x.T.Scale(1e3)}
	}
	for _, s := range mo.springs {
		out[s.group] = mo.springPose(s)
	}
	return out
}

// JointValues are the joints' motion inputs now, in their units (° or
// mm), by joint feature.
func (mo *Motion) JointValues() map[int]float64 {
	out := map[int]float64{}
	for _, mj := range mo.joints {
		j := mo.Model.Joints[mj.joint]
		if len(j.Coords) == 0 {
			continue
		}
		c := j.Coords[0]
		q := c.Q
		// a coordinate resting on a limit sits a hair past it
		if c.HasHi {
			q = math.Min(q, c.Hi)
		}
		if c.HasLo {
			q = math.Max(q, c.Lo)
		}
		if mj.input == "Angle" {
			out[mj.feature] = q * 180 / math.Pi
		} else {
			out[mj.feature] = q * 1e3
		}
	}
	return out
}

// Keep writes the joints' values into the design (its joints then hold
// the pose the study reached; free parts go back where they were).
func (mo *Motion) Keep(d *Document) {
	for id, v := range mo.JointValues() {
		f := d.Feature(id)
		if f == nil {
			continue
		}
		if in := MotionInput(f); in != "" {
			f.Inputs[in] = strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
		}
	}
}

// Report is a line on the study's state: time, what touches, the drives.
func (mo *Motion) Report() string {
	s := fmt.Sprintf("t %.2f s", mo.Model.Time)
	if n := len(mo.Model.Touches()); n > 0 {
		s += fmt.Sprintf(" · %d contacts", n)
	}
	if mo.Study != nil {
		s += " · " + strings.TrimPrefix(mo.Study.Sim.Report(), fmt.Sprintf("t %.3f s · ", mo.Study.Sim.T))
	}
	return s
}
