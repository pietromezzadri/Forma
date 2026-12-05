package dyn

import (
	"math"
	"testing"

	"forma/geom"
)

// disk is a flywheel turning about Z at c, with inertia i about it.
func disk(name string, mass, i float64, c geom.Vec3) *Body {
	return &Body{Name: name, Mass: mass, COM: c, I: Mat3{{i / 2, 0, 0}, {0, i / 2, 0}, {0, 0, i}}}
}

// A gear pair: the follower turns at the ratio, and a torque on the driver
// spins up both, through the inertia the follower adds (I₁ + r²·I₂).
func TestCoupleGears(t *testing.T) {
	m := &Model{NoGravity: true,
		Bodies: []*Body{disk("pinion", 0.1, 0.001, geom.V3(0, 0, 0)), disk("wheel", 0.4, 0.004, geom.V3(0.1, 0, 0))},
		Joints: []*Joint{
			{Name: "a", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.ZAxis},
			{Name: "b", Kind: Revolute, Parent: -1, Child: 1, Origin: geom.V3(0.1, 0, 0), Axis: geom.ZAxis},
		},
		Couples: []*Couple{{Name: "mesh", Driver: CoordRef{0, 0}, Follower: CoordRef{1, 0}, Fn: Linear(-0.5, 0)}},
	}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	m.Joints[0].Coords[0].Force = 0.1 // N·m
	for m.Time < 1-1e-9 {
		m.Step(dt)
	}
	a, b := m.Joints[0].Coords[0], m.Joints[1].Coords[0]
	want := 0.1 / (0.001 + 0.25*0.004) // rad/s after 1 s
	if math.Abs(a.Qd-want) > 0.01*want {
		t.Fatalf("driver at %.3f rad/s, want %.3f", a.Qd, want)
	}
	if math.Abs(b.Qd+0.5*a.Qd) > 1e-3*want {
		t.Fatalf("follower at %.4f rad/s, want %.4f", b.Qd, -0.5*a.Qd)
	}
	if math.Abs(b.Q+0.5*a.Q) > 1e-4 {
		t.Fatalf("follower at %.5f rad, want %.5f", b.Q, -0.5*a.Q)
	}
	// the mesh pushes the wheel with I₂·α₂
	if r := m.Couples[0].Reaction; math.Abs(math.Abs(r)-0.004*0.5*want) > 0.05*0.004*0.5*want {
		t.Fatalf("mesh torque %.5f N·m, want %.5f", r, -0.004*0.5*want)
	}
}

// A rack and pinion: the pinion's torque moves the rack's mass, which the
// pinion feels as m·r² more inertia.
func TestCoupleRack(t *testing.T) {
	const r = 0.01 // m a radian: a 10 mm pitch radius
	m := &Model{NoGravity: true,
		Bodies: []*Body{disk("pinion", 0.05, 1e-5, geom.V3(0, 0, 0)), ball("rack", 2, geom.V3(0, 0.01, 0))},
		Joints: []*Joint{
			{Name: "a", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.ZAxis},
			{Name: "b", Kind: Slider, Parent: -1, Child: 1, Axis: geom.XAxis},
		},
		Couples: []*Couple{{Name: "rack", Driver: CoordRef{0, 0}, Follower: CoordRef{1, 0}, Fn: Linear(r, 0)}},
	}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	m.Joints[0].Coords[0].Force = 0.02
	for m.Time < 0.5-1e-9 {
		m.Step(dt)
	}
	alpha := 0.02 / (1e-5 + 2*r*r)
	if got := m.Joints[0].Coords[0].Qd; math.Abs(got-alpha*0.5) > 0.01*alpha*0.5 {
		t.Fatalf("pinion at %.3f rad/s, want %.3f", got, alpha*0.5)
	}
	if got := m.Joints[1].Coords[0].Q; math.Abs(got-r*m.Joints[0].Coords[0].Q) > 1e-5 {
		t.Fatalf("rack at %.5f m, want %.5f", got, r*m.Joints[0].Coords[0].Q)
	}
}

// A cam turned slowly under a follower held down by gravity: the follower
// rides its outline, never sinking into it; turned fast it is thrown off
// over the top and comes down onto it again.
func TestCoupleCam(t *testing.T) {
	lift := func(q float64) (float64, float64) { return 0.01 * (1 - math.Cos(q)), 0.01 * math.Sin(q) }
	build := func(speed float64) *Model {
		m := &Model{
			Bodies: []*Body{disk("cam", 0.1, 1e-4, geom.V3(0, 0, 0)), ball("follower", 0.2, geom.V3(0, 0, 0.03))},
			Joints: []*Joint{
				{Name: "a", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.YAxis,
					Coords: []Coord{{Drive: Drive{Mode: Speed, Target: speed}}}},
				{Name: "b", Kind: Slider, Parent: -1, Child: 1, Axis: geom.ZAxis},
			},
			Couples: []*Couple{{Name: "cam", Driver: CoordRef{0, 0}, Follower: CoordRef{1, 0}, Fn: lift, OneSided: true, Sign: 1}},
		}
		if err := m.Build(); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := build(1)
	worst := 0.0
	for m.Time < 6.3 {
		m.Step(dt)
		v, _ := lift(m.Joints[0].Coords[0].Q)
		worst = math.Max(worst, math.Abs(m.Joints[1].Coords[0].Q-v))
	}
	if worst > 2e-4 {
		t.Fatalf("slow: the follower strayed %.5f m from the cam", worst)
	}
	// at 60 rad/s the top's 0.01·60² = 36 m/s² is past gravity: it flies
	m = build(60)
	off, sunk := 0.0, 0.0
	for m.Time < 1 {
		m.Step(dt)
		v, _ := lift(m.Joints[0].Coords[0].Q)
		d := m.Joints[1].Coords[0].Q - v
		off, sunk = math.Max(off, d), math.Min(sunk, d)
	}
	if off < 1e-3 {
		t.Fatalf("fast: the follower never left the cam (%.5f m)", off)
	}
	if sunk < -5e-4 {
		t.Fatalf("fast: the follower sank %.5f m into the cam", -sunk)
	}
}
