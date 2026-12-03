package dyn

import (
	"math"
	"testing"

	"forma/geom"
)

const dt = 1e-3

// ball is a small heavy body (nearly a point mass) at c.
func ball(name string, mass float64, c geom.Vec3) *Body {
	r := 0.01
	i := 0.4 * mass * r * r
	return &Body{Name: name, Mass: mass, COM: c, I: Mat3{{i, 0, 0}, {0, i, 0}, {0, 0, i}}}
}

// rod is a slender rod along X from 0 to l (COM at l/2).
func rod(name string, mass, l float64, at geom.Vec3) *Body {
	i := mass * l * l / 12
	return &Body{Name: name, Mass: mass, COM: at.Add(geom.V3(l/2, 0, 0)), I: Mat3{{1e-9, 0, 0}, {0, i, 0}, {0, 0, i}}}
}

// period times the swing of x(t) by its upward zero crossings.
func period(t *testing.T, m *Model, x func() float64, seconds float64) float64 {
	t.Helper()
	var crossings []float64
	prev := x()
	for m.Time < seconds {
		m.Step(dt)
		v := x()
		if prev < 0 && v >= 0 {
			// interpolate the crossing
			crossings = append(crossings, m.Time-dt*v/(v-prev))
		}
		prev = v
	}
	if len(crossings) < 2 {
		t.Fatalf("only %d crossings", len(crossings))
	}
	return (crossings[len(crossings)-1] - crossings[0]) / float64(len(crossings)-1)
}

func TestPendulumPeriod(t *testing.T) {
	// a 1 kg ball 1 m below a horizontal axis (Y), let go at 5°
	m := &Model{Bodies: []*Body{ball("bob", 1, geom.V3(0, 0, -1))},
		Joints: []*Joint{{Name: "pivot", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.YAxis}}}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	// built hanging (0°), then let go from 5°
	m.Joints[0].Coords[0].Q = 5 * math.Pi / 180
	m.kinematics(nil, nil, 0)
	I := 1.0 + 0.4*1e-4
	want := 2 * math.Pi * math.Sqrt(I/(1*9.81*1))
	got := period(t, m, func() float64 { return m.Joints[0].Coords[0].Q }, 10)
	// small-angle period, corrected for the 5° swing (+0.05 %)
	want *= 1 + (5*math.Pi/180)*(5*math.Pi/180)/16
	if math.Abs(got-want) > 0.003*want {
		t.Fatalf("period %.4f s, want %.4f", got, want)
	}
	// the swing is kept: the bob is still near 5° after 10 s
	ke, pe := m.Energy()
	e0 := 9.81 * (1 - math.Cos(5*math.Pi/180))
	if e := ke + pe + 9.81; math.Abs(e-e0) > 0.05*e0 {
		t.Fatalf("energy %.5f J, want %.5f", e, e0)
	}
}

func TestSpringSliderPeriod(t *testing.T) {
	// 1 kg on a horizontal slider, a 100 N/m spring: 0.628 s
	m := &Model{Bodies: []*Body{ball("mass", 1, geom.V3(0, 0, 0))},
		Joints: []*Joint{{Name: "rail", Kind: Slider, Parent: -1, Child: 0, Axis: geom.XAxis,
			Coords: []Coord{{Stiffness: 100}}}}}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	m.Joints[0].Coords[0].Q = 0.02 // pulled out 20 mm
	want := 2 * math.Pi / 10
	got := period(t, m, func() float64 { return m.Joints[0].Coords[0].Q }, 5)
	if math.Abs(got-want) > 0.002*want {
		t.Fatalf("period %.4f s, want %.4f", got, want)
	}
	// implicit springs lose a little: well under a tenth over 8 periods
	if a := math.Abs(m.Joints[0].Coords[0].Q); a > 0.02 {
		t.Fatalf("amplitude grew to %.4f", a)
	}
}

func TestFreeFall(t *testing.T) {
	m := &Model{Bodies: []*Body{ball("drop", 0.2, geom.V3(0, 0, 1))},
		Joints: []*Joint{{Name: "free", Kind: Free, Child: 0}}}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	for m.Time < 0.5-1e-9 {
		m.Step(dt)
	}
	p, _ := m.Joints[0].FreePose()
	want := 1 - 0.5*9.81*0.25
	if math.Abs(p.Z-want) > 0.003 {
		t.Fatalf("fell to %.4f m, want %.4f", p.Z, want)
	}
	if c := m.Bodies[0].C; math.Abs(c.Z-p.Z) > 1e-9 {
		t.Fatalf("body COM %.4f, joint %.4f", c.Z, p.Z)
	}
}

func TestLimitStopsSwing(t *testing.T) {
	// a rod dropping from level about Y stops at its −30° limit (it swings
	// down: the angle about +Y grows as the far end drops)
	m := &Model{Bodies: []*Body{rod("arm", 0.1, 0.2, geom.Vec3{})},
		Joints: []*Joint{{Name: "hinge", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.YAxis,
			Coords: []Coord{{Hi: 30 * math.Pi / 180, HasHi: true}}}}}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	for m.Time < 1 {
		m.Step(dt)
	}
	q := m.Joints[0].Coords[0].Q * 180 / math.Pi
	if math.Abs(q-30) > 0.2 {
		t.Fatalf("held at %.2f°, want 30°", q)
	}
	// resting on the limit: it carries the rod's weight moment
	want := 0.1 * 9.81 * 0.1 * math.Cos(30*math.Pi/180)
	if r := -m.Joints[0].Coords[0].Reaction; math.Abs(r-want) > 0.05*want {
		t.Fatalf("limit moment %.4f N·m, want %.4f", r, want)
	}
	// the far end is below the axis
	if z := m.Bodies[0].X.Pt(geom.V3(0.2, 0, 0)).Z; z > -0.09 {
		t.Fatalf("far end at %.3f m", z)
	}
}

func TestDoublePendulumEnergy(t *testing.T) {
	// two rods, chaotic: energy is the check on the coupling terms
	a := rod("upper", 0.3, 0.3, geom.Vec3{})
	b := rod("lower", 0.2, 0.25, geom.V3(0.3, 0, 0))
	m := &Model{Bodies: []*Body{a, b}, Joints: []*Joint{
		{Name: "shoulder", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.YAxis},
		{Name: "elbow", Kind: Revolute, Parent: 0, Child: 1, Origin: geom.V3(0.3, 0, 0), Axis: geom.YAxis},
	}}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	k0, p0 := m.Energy()
	e0 := k0 + p0
	drop := 0.0
	for m.Time < 3 {
		m.Step(dt)
		k, p := m.Energy()
		drop = math.Max(drop, math.Abs(k+p-e0))
	}
	// scale: the potential it falls through
	scale := 9.81 * (0.3*0.15 + 0.2*(0.3+0.125))
	if drop > 0.001*scale {
		t.Fatalf("energy wandered %.4f J of %.4f", drop, scale)
	}
}

func TestDriveSpinsUpAtItsTorque(t *testing.T) {
	// a flywheel (I = 0.01 about Z) driven to 10 rad/s with 0.05 N·m: it
	// spins up at 5 rad/s², reaches it in 2 s, and holds it
	i := 0.01
	m := &Model{Bodies: []*Body{{Name: "flywheel", Mass: 1, I: Mat3{{i / 2, 0, 0}, {0, i / 2, 0}, {0, 0, i}}}},
		Joints: []*Joint{{Name: "axle", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.ZAxis,
			Coords: []Coord{{Drive: Drive{Mode: Speed, Target: 10, MaxForce: 0.05}}}}}}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	for m.Time < 1-1e-9 {
		m.Step(dt)
	}
	if w := m.Joints[0].Coords[0].Qd; math.Abs(w-5) > 0.02 {
		t.Fatalf("after 1 s at %.3f rad/s, want 5", w)
	}
	for m.Time < 3 {
		m.Step(dt)
	}
	if w := m.Joints[0].Coords[0].Qd; math.Abs(w-10) > 1e-6 {
		t.Fatalf("held at %.4f rad/s, want 10", w)
	}
}

func TestDriveAgainstFriction(t *testing.T) {
	// a 0.1 N·m drive against a 0.05 N·m bearing spins up at the
	// difference; against 0.2 N·m it doesn't move at all (not backwards)
	for _, c := range []struct{ drive, fric, want float64 }{{0.1, 0.05, 5}, {0.05, 0.2, 0}} {
		i := 0.01
		m := &Model{Bodies: []*Body{{Name: "flywheel", Mass: 1, I: Mat3{{i / 2, 0, 0}, {0, i / 2, 0}, {0, 0, i}}}},
			Joints: []*Joint{{Name: "axle", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.ZAxis,
				Coords: []Coord{{Friction: c.fric, Drive: Drive{Mode: Speed, Target: 10, MaxForce: c.drive}}}}}}
		if err := m.Build(); err != nil {
			t.Fatal(err)
		}
		for m.Time < 1-1e-9 {
			m.Step(dt)
		}
		if w := m.Joints[0].Coords[0].Qd; math.Abs(w-c.want) > 0.02 {
			t.Fatalf("drive %.2f, friction %.2f: %.3f rad/s after 1 s, want %.1f", c.drive, c.fric, w, c.want)
		}
	}
}

func TestPositionDriveHoldsAgainstGravity(t *testing.T) {
	// a servo holding a rod level, then turning it to −45° at 60°/s
	m := &Model{Bodies: []*Body{rod("horn", 0.05, 0.1, geom.Vec3{})},
		Joints: []*Joint{{Name: "servo", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.YAxis,
			Coords: []Coord{{Drive: Drive{Mode: Position, Target: 0, MaxSpeed: math.Pi / 3, MaxForce: 0.18}}}}}}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	for m.Time < 0.5 {
		m.Step(dt)
	}
	if q := m.Joints[0].Coords[0].Q; math.Abs(q) > 1e-3 {
		t.Fatalf("sagged to %.4f rad", q)
	}
	m.Joints[0].Coords[0].Drive.Target = -math.Pi / 4
	t0 := m.Time
	for m.Joints[0].Coords[0].Q > -math.Pi/4+1e-4 && m.Time < t0+2 {
		m.Step(dt)
	}
	if took := m.Time - t0; math.Abs(took-0.75) > 0.02 {
		t.Fatalf("took %.3f s to turn 45°, want 0.75", took)
	}
}

func TestTorqueFreeSpinKeepsMomentum(t *testing.T) {
	// a free brick spun about an axis off its principal ones tumbles but
	// keeps its energy and angular momentum (no gravity)
	b := &Body{Name: "brick", Mass: 1, COM: geom.V3(0, 0, 0), I: Mat3{{0.01, 0, 0}, {0, 0.02, 0}, {0, 0, 0.03}}}
	m := &Model{Bodies: []*Body{b}, Joints: []*Joint{{Name: "free", Kind: Free, Child: 0}},
		NoGravity: true}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	m.Joints[0].SetFree(geom.Vec3{}, geom.Identity, geom.Vec3{}, geom.V3(1, 0.1, 5))
	m.kinematics(nil, nil, 0)
	L0 := b.iw.mul(b.W)
	k0, _ := m.Energy()
	for m.Time < 2 {
		m.Step(dt)
	}
	L := b.iw.mul(b.W)
	k, _ := m.Energy()
	if d := L.Dist(L0); d > 0.01*L0.Len() {
		t.Fatalf("angular momentum moved %.5f of %.5f", d, L0.Len())
	}
	if math.Abs(k-k0) > 0.01*k0 {
		t.Fatalf("energy %.5f J, want %.5f", k, k0)
	}
}
