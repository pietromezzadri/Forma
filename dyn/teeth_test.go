package dyn

import (
	"math"
	"testing"

	"forma/geom"
)

// spur is a gear's teeth centred at c (on its first face), axis Z.
func spur(m float64, z int, c geom.Vec3, phase float64) Teeth {
	return Teeth{O: c, X: geom.XAxis, Y: geom.YAxis, Z: geom.ZAxis, Module: m, Count: z, Phase: phase, Width: 0.004}
}

// gapsAt is the gaps on the lines of action of two teeth on bodies a and b.
func gapsAt(t *testing.T, a, b *Body) []float64 {
	t.Helper()
	cs, _, _, ok := meshes(placeTeeth(a, &a.Teeth[0]), placeTeeth(b, &b.Teeth[0]))
	if !ok {
		t.Fatal("not meshing")
	}
	var out []float64
	for _, c := range cs {
		out = append(out, c.gap)
	}
	return out
}

// Two gears with no backlash at their centre distance touch on both lines
// of action at every angle, the wheel turning at the ratio.
func TestTeethGearPairTouch(t *testing.T) {
	const m = 0.001
	c2 := geom.V3(0.025, 0, 0)
	a := &Body{Teeth: []Teeth{spur(m, 20, geom.Vec3{}, 0)}}
	// a gap of the wheel faces the pinion's tooth 0
	b := &Body{Teeth: []Teeth{spur(m, 30, c2, math.Pi+math.Pi/30)}}
	for i := 0; i <= 40; i++ {
		th := float64(i) * 0.05
		a.X = geom.Rotate(geom.Vec3{}, geom.ZAxis, th)
		b.X = geom.Rotate(c2, geom.ZAxis, -th*20/30)
		gs := gapsAt(t, a, b)
		if len(gs) == 0 {
			t.Fatalf("at %.2f rad: no contact", th)
		}
		for _, g := range gs {
			if math.Abs(g) > 1e-9 {
				t.Fatalf("at %.2f rad: a gap of %.2e m", th, g)
			}
		}
	}
	// the wheel turned a little on: one side opens, the other overlaps
	a.X = geom.Identity
	b.X = geom.Rotate(c2, geom.ZAxis, 0.01)
	gs := gapsAt(t, a, b)
	if len(gs) != 2 || gs[0]*gs[1] >= 0 {
		t.Fatalf("turned on: gaps %v, want one open and one closed", gs)
	}
	// with backlash, both open by it
	a.X, b.X = geom.Identity, geom.Identity
	a.Teeth[0].Backlash, b.Teeth[0].Backlash = 0.0001, 0.0001
	for _, g := range gapsAt(t, a, b) {
		want := 0.0002 * math.Cos(20*math.Pi/180) / 2
		if math.Abs(g-want) > 1e-9 {
			t.Fatalf("backlash: a gap of %.3e, want %.3e", g, want)
		}
	}
}

// A pinion over a rack: as it turns the rack moves its pitch radius a
// radian, touching on both flanks.
func TestTeethRackTouch(t *testing.T) {
	const m = 0.001
	rp := 0.01
	pin := &Body{Teeth: []Teeth{spur(m, 20, geom.V3(0, rp, 0), -math.Pi/2+math.Pi/20)}}
	p := math.Pi * m
	// rack along X, teeth up, tooth 5 under the pinion
	rack := &Body{Teeth: []Teeth{{Rack: true, O: geom.V3(-5.5*p, 0, 0.002), X: geom.XAxis, Y: geom.YAxis, Z: geom.ZAxis,
		Module: m, Count: 11, Width: 0.004}}}
	for i := 0; i <= 30; i++ {
		th := float64(i)*0.05 - 0.75
		pin.X = geom.Rotate(geom.V3(0, rp, 0), geom.ZAxis, th)
		rack.X = geom.Translate(geom.V3(rp*th, 0, 0))
		gs := gapsAt(t, pin, rack)
		if len(gs) == 0 {
			t.Fatalf("at %.2f rad: no contact", th)
		}
		for _, g := range gs {
			if math.Abs(g) > 1e-9 {
				t.Fatalf("at %.2f rad: a gap of %.2e m", th, g)
			}
		}
	}
	// past the rack's end: no teeth to touch
	pin.X = geom.Identity
	rack.X = geom.Translate(geom.V3(-0.03, 0, 0))
	if cs, _, _, _ := meshes(placeTeeth(pin, &pin.Teeth[0]), placeTeeth(rack, &rack.Teeth[0])); len(cs) != 0 {
		t.Fatalf("off the rack's end: %d contacts", len(cs))
	}
}

// gearModel: a pinion driven at a speed and a wheel free on its shaft
// (with a little friction), apart by dist; their teeth do the rest.
func gearModel(dist float64) *Model {
	const m = 0.001
	c2 := geom.V3(dist, 0, 0)
	pin := disk("pinion", 0.01, 1e-6, geom.Vec3{})
	pin.Teeth = []Teeth{spur(m, 20, geom.Vec3{}, 0)}
	pin.Teeth[0].Backlash = 0.00005
	wheel := disk("wheel", 0.03, 5e-6, c2)
	wheel.Teeth = []Teeth{spur(m, 30, c2, math.Pi+math.Pi/30)}
	wheel.Teeth[0].Backlash = 0.00005
	mo := &Model{NoGravity: true,
		Bodies: []*Body{pin, wheel},
		Joints: []*Joint{
			{Name: "a", Kind: Revolute, Parent: -1, Child: 0, Axis: geom.ZAxis},
			{Name: "b", Kind: Revolute, Parent: -1, Child: 1, Origin: c2, Axis: geom.ZAxis},
		},
	}
	return mo
}

// Driven, the pinion turns the wheel by its teeth alone, at the ratio and
// against the wheel's bearing friction; moved out of mesh, it doesn't.
func TestTeethDriveWheel(t *testing.T) {
	m := gearModel(0.025)
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	a, b := &m.Joints[0].Coords[0], &m.Joints[1].Coords[0]
	b.Friction = 0.002 // N·m
	a.Drive = Drive{Mode: Speed, Target: 3, MaxForce: 0.05}
	for m.Time < 1-1e-9 {
		m.Step(dt)
	}
	if math.Abs(a.Q-3) > 0.1 {
		t.Fatalf("pinion at %.3f rad, want 3", a.Q)
	}
	// the backlash lets the wheel lag by a hair
	if want := -a.Q * 20 / 30; math.Abs(b.Q-want) > 0.01 {
		t.Fatalf("wheel at %.4f rad, want %.4f", b.Q, want)
	}
	if math.Abs(b.Qd+2) > 0.05 {
		t.Fatalf("wheel at %.3f rad/s, want −2", b.Qd)
	}
	// driven back the other way, the other flanks take it
	a.Drive.Target = -3
	for m.Time < 2-1e-9 {
		m.Step(dt)
	}
	if want := -a.Q * 20 / 30; math.Abs(b.Q-want) > 0.01 {
		t.Fatalf("back: wheel at %.4f rad, want %.4f (pinion %.3f)", b.Q, want, a.Q)
	}

	far := gearModel(0.03) // 5 mm too far apart
	if err := far.Build(); err != nil {
		t.Fatal(err)
	}
	far.Joints[0].Coords[0].Drive = Drive{Mode: Speed, Target: 3, MaxForce: 0.05}
	for far.Time < 0.5-1e-9 {
		far.Step(dt)
	}
	if q := far.Joints[1].Coords[0].Q; math.Abs(q) > 1e-6 {
		t.Fatalf("out of mesh, the wheel turned %.4f rad", q)
	}
}

// A pinion lifting a rack against gravity: the rack rises its pitch radius
// a radian; let go of, the rack's weight turns the pinion back.
func TestTeethLiftRack(t *testing.T) {
	const m = 0.001
	rp := 0.01
	p := math.Pi * m
	pin := disk("pinion", 0.01, 1e-6, geom.Vec3{})
	// the pinion beside the rack, its axis along Y; the rack goes up Z with
	// its teeth toward +X, the pinion at x = rp
	pin.Teeth = []Teeth{{O: geom.V3(rp, 0, 0), X: geom.ZAxis, Y: geom.XAxis, Z: geom.YAxis, Module: m, Count: 20,
		Phase: 3*math.Pi/2 + math.Pi/20, Width: 0.004, Backlash: 0.00005}}
	pin.COM = geom.V3(rp, 0, 0)
	rack := ball("rack", 0.2, geom.Vec3{})
	rack.Teeth = []Teeth{{Rack: true, O: geom.V3(0, 0.002, -5.5*p), X: geom.ZAxis, Y: geom.XAxis, Z: geom.YAxis,
		Module: m, Count: 11, Width: 0.004, Backlash: 0.00005}}
	mo := &Model{Bodies: []*Body{pin, rack},
		Joints: []*Joint{
			{Name: "shaft", Kind: Revolute, Parent: -1, Child: 0, Origin: geom.V3(rp, 0, 0), Axis: geom.YAxis},
			{Name: "guide", Kind: Slider, Parent: -1, Child: 1, Axis: geom.ZAxis},
		},
	}
	if err := mo.Build(); err != nil {
		t.Fatal(err)
	}
	a, r := &mo.Joints[0].Coords[0], &mo.Joints[1].Coords[0]
	// turning about +Y, the side toward −X goes up: z = x·sin… on the left
	a.Drive = Drive{Mode: Position, Target: 1, MaxSpeed: 2, MaxForce: 0.1}
	for mo.Time < 1.5-1e-9 {
		mo.Step(dt)
	}
	if math.Abs(a.Q-1) > 0.01 {
		t.Fatalf("pinion at %.3f rad, want 1", a.Q)
	}
	// its weight sits it on the lower flanks: as low as the backlash lets it
	// (0.1 mm between the two)
	if d := rp*a.Q - r.Q; d < 0 || d > 1.5e-4 {
		t.Fatalf("rack at %.2f mm, want %.2f", r.Q*1e3, rp*a.Q*1e3)
	}
	a.Drive = Drive{}
	for mo.Time < 2.5-1e-9 {
		mo.Step(dt)
	}
	if r.Q > 0.2*rp {
		t.Fatalf("let go, the rack stayed at %.2f mm", r.Q*1e3)
	}
}
