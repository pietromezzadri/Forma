// Package dyn simulates a mechanism's rigid-body dynamics: its parts as
// rigid bodies with mass and inertia, joined by the assembly's joints,
// under gravity, springs, dampers, friction, motors and servos, stopped by
// joint limits and by contact with each other and the floor.
//
// It works in joint coordinates (reduced coordinates): a revolute joint is
// its angle, a slider its distance, a body joined to nothing a free body
// (position and orientation). The assembly is a tree of joints, as Forma
// builds it, so joints never come apart and the state is exactly what the
// design's joint inputs hold. Each step builds the mass matrix of the whole
// mechanism, solves the equations of motion with the joints' springs and
// dampers taken implicitly (stable at any stiffness), then the limits,
// friction, drives and contacts as impulses (projected Gauss–Seidel).
//
// Units are SI: metres, kilograms, seconds, radians. Z is up.
package dyn

import (
	"fmt"

	"forma/geom"
)

// Kind is a joint's kind.
type Kind int

const (
	Revolute    Kind = iota // turns about its axis: one coordinate, the angle
	Slider                  // slides along its axis: the distance
	Cylindrical             // both: the angle, then the distance
	Rigid                   // welded: no coordinate
	Free                    // a body joined to nothing: six degrees of freedom
)

// Dofs is how many coordinates a joint of this kind has (a free joint's
// velocity: linear then angular).
func (k Kind) Dofs() int {
	switch k {
	case Revolute, Slider:
		return 1
	case Cylindrical:
		return 2
	case Free:
		return 6
	}
	return 0
}

// Body is a rigid part. Its mass properties are given in the start frame:
// the configuration the model was built in, which is where every body's
// coordinates are measured from.
type Body struct {
	Name string
	Mass float64   // kg
	COM  geom.Vec3 // m, start frame
	I    Mat3      // kg·m² about the COM, start frame
	// Fixed: the body is the ground (it never moves).
	Fixed bool

	// Collision, when set, is what the body touches with (contact.go).
	Collision *Shape
	Friction  float64 // its share of the contact friction coefficient (0.5 if 0)
	// Teeth are the gears and racks it carries: where two bodies' teeth
	// mesh they push each other by their flanks (teeth.go), not by Collision.
	Teeth []Teeth

	// F and T are a force through the COM and a torque (world, N and N·m)
	// put on the body this step (springs between bodies, a hand).
	F, T geom.Vec3

	// the state, set by the model each step
	X     geom.Xform // start frame → now
	C     geom.Vec3  // COM now
	W     geom.Vec3  // angular velocity (world)
	V     geom.Vec3  // COM velocity (world)
	joint int        // the joint whose child it is (−1: fixed)
	jv    []geom.Vec3
	jw    []geom.Vec3
	iw    Mat3 // inertia now (world)
}

// Coord is one coordinate of a joint: its value and the forces on it.
type Coord struct {
	Q, Qd float64 // value (rad or m) and rate

	// Limits: the coordinate stays within [Lo, Hi] when HasLo / HasHi.
	Lo, Hi       float64
	HasLo, HasHi bool

	// A spring on the coordinate: Stiffness (N/m, N·m/rad) toward Rest,
	// and a damper (N·s/m, N·m·s/rad).
	Stiffness, Rest, Damping float64
	// Friction is Coulomb friction (N, N·m): the most force the joint's
	// bearing resists motion with.
	Friction float64

	// Force is a force (N, N·m) applied on the coordinate this step (a
	// motor's torque); Slope is how much it falls per unit of rate (a DC
	// motor's back EMF), taken implicitly; Armature is inertia added on the
	// coordinate (a motor's rotor through its gearbox, kg·m² or kg).
	Force, Slope, Armature float64

	// Drive holds the coordinate to a speed or a position with a bounded
	// force: a servo, or a hand turning a crank.
	Drive Drive

	// what the last step did: the force the limits, friction and drive
	// put on it (N, N·m)
	Reaction float64
}

// DriveMode is what a drive holds.
type DriveMode int

const (
	NoDrive  DriveMode = iota
	Speed              // the rate held at Target (rad/s, m/s)
	Position           // the value moved to Target at up to MaxSpeed
)

// Drive is a speed or position controller with a force limit.
type Drive struct {
	Mode     DriveMode
	Target   float64
	MaxSpeed float64 // Position: the fastest it moves (0: as fast as it can)
	MaxForce float64 // the most force it has (N, N·m); 0: unlimited
}

// CoordRef is a joint's coordinate: the joint's index in Model.Joints and
// the coordinate's in its Coords.
type CoordRef struct{ Joint, Coord int }

// Couple ties a follower coordinate to a driver's: the follower's value is
// Fn of the driver's (SI units), and Fn's slope is how fast it follows. A
// gear pair is a line through the origin (the ratio), a rack and pinion
// too; a cam is its lift over the turn. Held by a constraint between the
// two coordinates, so the force goes both ways: the follower's load slows
// the driver as much as the driver pushes it. A OneSided couple only
// pushes (a cam on a follower that can lift off it): Sign·(follower −
// Fn(driver)) ≥ 0.
type Couple struct {
	Name             string
	Driver, Follower CoordRef
	Fn               func(q float64) (value, slope float64)
	OneSided         bool
	Sign             float64 // OneSided: which way the follower may leave (±1)

	// Reaction is the force the couple put on the follower last step (N,
	// N·m).
	Reaction float64
}

// Linear is a couple's function for a fixed ratio: value = offset + ratio·q.
func Linear(ratio, offset float64) func(float64) (float64, float64) {
	return func(q float64) (float64, float64) { return offset + ratio*q, ratio }
}

// Joint joins a child body to its parent (Parent −1: the world).
type Joint struct {
	Name          string
	Kind          Kind
	Parent, Child int
	// Origin and Axis are in the parent's start frame (the axis a unit
	// vector): the child turns about it and slides along it.
	Origin, Axis geom.Vec3
	// Coords: one per coordinate (none for a rigid or free joint). Their
	// values are absolute (the design's angle and distance); Q0 is what they
	// were in the start frame.
	Coords []Coord
	Q0     [2]float64

	// Wheel makes the child a wheel rolling on the floor (wheel.go).
	Wheel *Wheel

	// a free joint's pose: the child's COM and rotation (start → now)
	pos  geom.Vec3
	rot  geom.Xform
	vel  [6]float64
	base int // index of its first velocity coordinate
}

// Model is a mechanism.
type Model struct {
	Bodies    []*Body
	Joints    []*Joint
	Gravity   geom.Vec3 // m/s² (default −9.81 Z)
	NoGravity bool      // none at all

	// Floor: a plane at FloorZ the bodies' collision shapes and wheels rest
	// on, when HasFloor.
	HasFloor bool
	FloorZ   float64
	// FloorFriction is the floor's share of the contact friction (0.7 if 0).
	FloorFriction float64

	// NoContact: pairs of bodies that never touch (besides a joint's own
	// two, which don't).
	NoContact [][2]int

	// Couples tie joints' coordinates together: gears, racks, cams.
	Couples []*Couple

	Time  float64
	Iters int // constraint solver iterations a step (default 30)

	lastContacts []contact

	order []int // joints, parents before children
	n     int   // velocity coordinates
	ws    work
}

// Build checks the model and orders it: every body not fixed must be the
// child of exactly one joint, and the joints must form a tree over the
// fixed bodies and the world.
func (m *Model) Build() error {
	if m.NoGravity {
		m.Gravity = geom.Vec3{}
	} else if m.Gravity == (geom.Vec3{}) {
		m.Gravity = geom.V3(0, 0, -9.81)
	}
	if m.Iters == 0 {
		m.Iters = 30
	}
	for _, b := range m.Bodies {
		b.joint = -1
		b.X = geom.Identity
	}
	for i, j := range m.Joints {
		if j.Kind == Free {
			j.Parent = -1
		}
		if j.Child < 0 || j.Child >= len(m.Bodies) {
			return fmt.Errorf("joint %s: no child body", j.Name)
		}
		if j.Parent >= len(m.Bodies) || j.Parent == j.Child {
			return fmt.Errorf("joint %s: bad parent", j.Name)
		}
		c := m.Bodies[j.Child]
		if c.Fixed {
			return fmt.Errorf("joint %s moves %s, which is fixed", j.Name, c.Name)
		}
		if c.joint >= 0 {
			return fmt.Errorf("%s is moved by both %s and %s", c.Name, m.Joints[c.joint].Name, j.Name)
		}
		c.joint = i
		if j.Kind == Free {
			j.Parent = -1
		}
		want := 0
		switch j.Kind {
		case Revolute, Slider:
			want = 1
		case Cylindrical:
			want = 2
		}
		for len(j.Coords) < want {
			j.Coords = append(j.Coords, Coord{})
		}
		j.Coords = j.Coords[:want]
		if j.Kind != Free && j.Kind != Rigid {
			if j.Axis.Len() < 1e-12 {
				return fmt.Errorf("joint %s has no axis", j.Name)
			}
			j.Axis = j.Axis.Norm()
		}
		for k := range j.Coords {
			if k < 2 {
				j.Q0[k] = j.Coords[k].Q
			}
		}
		if j.Kind == Free {
			j.pos, j.rot = m.Bodies[j.Child].COM, geom.Identity
		}
	}
	for _, b := range m.Bodies {
		if !b.Fixed && b.joint < 0 {
			return fmt.Errorf("%s is neither fixed nor joined to anything", b.Name)
		}
	}
	// order: a joint after the joint of its parent
	m.order = m.order[:0]
	placed := make([]bool, len(m.Joints))
	for len(m.order) < len(m.Joints) {
		progress := false
		for i, j := range m.Joints {
			if placed[i] {
				continue
			}
			if j.Parent >= 0 {
				p := m.Bodies[j.Parent]
				if !p.Fixed && !placed[p.joint] {
					continue
				}
			}
			placed[i], progress = true, true
			m.order = append(m.order, i)
		}
		if !progress {
			return fmt.Errorf("the joints go round in a loop")
		}
	}
	for _, cp := range m.Couples {
		for _, r := range []CoordRef{cp.Driver, cp.Follower} {
			if r.Joint < 0 || r.Joint >= len(m.Joints) || r.Coord < 0 || r.Coord >= len(m.Joints[r.Joint].Coords) {
				return fmt.Errorf("couple %s: no such coordinate", cp.Name)
			}
		}
		if cp.Driver == cp.Follower {
			return fmt.Errorf("couple %s ties a coordinate to itself", cp.Name)
		}
		if cp.Fn == nil {
			return fmt.Errorf("couple %s has no function", cp.Name)
		}
		if cp.Sign == 0 {
			cp.Sign = 1
		}
	}
	m.n = 0
	for _, i := range m.order {
		j := m.Joints[i]
		j.base = m.n
		m.n += j.Kind.Dofs()
	}
	m.ws = work{}
	m.kinematics(nil, nil, 0)
	return nil
}

// Dofs is the model's number of degrees of freedom.
func (m *Model) Dofs() int { return m.n }

// Pose is where a body is now: the transform from the start frame.
func (m *Model) Pose(body int) geom.Xform { return m.Bodies[body].X }

// SetFree sets a free joint's pose (COM position, rotation from the start
// frame) and its velocity (COM, angular).
func (j *Joint) SetFree(pos geom.Vec3, r geom.Xform, v, w geom.Vec3) {
	j.pos, j.rot = pos, r
	j.vel = [6]float64{v.X, v.Y, v.Z, w.X, w.Y, w.Z}
}

// FreePose is a free joint's COM position and rotation.
func (j *Joint) FreePose() (geom.Vec3, geom.Xform) { return j.pos, j.rot }

// Energy is the mechanism's kinetic and potential energy (gravity and the
// joint springs), J: a check that a step conserves what it should.
func (m *Model) Energy() (kinetic, potential float64) {
	for _, b := range m.Bodies {
		if b.Fixed {
			continue
		}
		kinetic += 0.5*b.Mass*b.V.Dot(b.V) + 0.5*b.W.Dot(b.iw.mul(b.W))
		potential -= b.Mass * m.Gravity.Dot(b.C)
	}
	for _, j := range m.Joints {
		for _, c := range j.Coords {
			d := c.Q - c.Rest
			potential += 0.5 * c.Stiffness * d * d
		}
	}
	return
}
