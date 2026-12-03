package dyn

import (
	"math"
	"testing"

	"forma/geom"
)

// boxMesh is a closed, outward-facing box.
func boxMesh(lo, hi geom.Vec3) ([]geom.Vec3, [][3]int) {
	p := []geom.Vec3{}
	for i := 0; i < 8; i++ {
		p = append(p, geom.V3(pick(i&1, lo.X, hi.X), pick(i&2, lo.Y, hi.Y), pick(i&4, lo.Z, hi.Z)))
	}
	// faces as quads (outward by the right hand), split in two
	quads := [][4]int{
		{0, 2, 3, 1}, // z lo
		{4, 5, 7, 6}, // z hi
		{0, 1, 5, 4}, // y lo
		{2, 6, 7, 3}, // y hi
		{0, 4, 6, 2}, // x lo
		{1, 3, 7, 5}, // x hi
	}
	var t [][3]int
	for _, q := range quads {
		t = append(t, [3]int{q[0], q[1], q[2]}, [3]int{q[0], q[2], q[3]})
	}
	return p, t
}

// cupMesh is an open box: walls and a floor of thickness w, as one closed
// solid (the inside a pocket open at the top).
func cupMesh(lo, hi geom.Vec3, w float64) ([]geom.Vec3, [][3]int) {
	var pos []geom.Vec3
	var tris [][3]int
	add := func(l, h geom.Vec3) {
		p, t := boxMesh(l, h)
		o := len(pos)
		pos = append(pos, p...)
		for _, x := range t {
			tris = append(tris, [3]int{x[0] + o, x[1] + o, x[2] + o})
		}
	}
	// a floor and four walls, overlapping at the corners: the field takes
	// the union (the column counts would not, so they must not overlap)
	add(lo, geom.V3(hi.X, hi.Y, lo.Z+w))
	add(geom.V3(lo.X, lo.Y, lo.Z+w), geom.V3(lo.X+w, hi.Y, hi.Z))
	add(geom.V3(hi.X-w, lo.Y, lo.Z+w), geom.V3(hi.X, hi.Y, hi.Z))
	add(geom.V3(lo.X+w, lo.Y, lo.Z+w), geom.V3(hi.X-w, lo.Y+w, hi.Z))
	add(geom.V3(lo.X+w, hi.Y-w, lo.Z+w), geom.V3(hi.X-w, hi.Y, hi.Z))
	return pos, tris
}

// cube is a free cube of side s (m) with its COM at c.
func cube(name string, s, density float64, c geom.Vec3) *Body {
	h := s / 2
	pos, tris := boxMesh(c.Sub(geom.V3(h, h, h)), c.Add(geom.V3(h, h, h)))
	m := density * s * s * s
	i := m * s * s / 6
	return &Body{Name: name, Mass: m, COM: c, I: Mat3{{i, 0, 0}, {0, i, 0}, {0, 0, i}},
		Collision: NewShape(pos, tris, s/10, s/10)}
}

func TestShapeField(t *testing.T) {
	pos, tris := boxMesh(geom.V3(0, 0, 0), geom.V3(0.04, 0.02, 0.01))
	s := NewShape(pos, tris, 0.001, 0.001)
	for _, c := range []struct {
		p    geom.Vec3
		want float64
	}{
		{geom.V3(0.02, 0.01, 0.0085), -0.0015}, // 1.5 mm under the top
		{geom.V3(0.02, 0.01, 0.012), 0.002},    // 2 mm over the top
		{geom.V3(0.001, 0.01, 0.005), -0.001},
		{geom.V3(-0.0015, 0.01, 0.005), 0.0015},
	} {
		if d := s.Sample(c.p); math.Abs(d-c.want) > 0.0003 {
			t.Errorf("at %v: %.4f, want %.4f", c.p, d, c.want)
		}
	}
	// deep inside, the field is held at the band's depth: still inside
	if d := s.Sample(geom.V3(0.02, 0.01, 0.005)); d > -0.0025 {
		t.Errorf("the middle reads %.4f", d)
	}
	if n := s.Normal(geom.V3(0.02, 0.01, 0.0095)); n.Dot(geom.ZAxis) < 0.95 {
		t.Errorf("top normal %v", n)
	}
	if len(s.Points) < 50 {
		t.Errorf("%d skin points", len(s.Points))
	}
}

func TestCubeSettlesOnFloor(t *testing.T) {
	// a 40 mm PLA cube dropped from 10 mm up comes to rest on the floor
	b := cube("cube", 0.04, 1240, geom.V3(0, 0, 0.03))
	m := &Model{Bodies: []*Body{b}, Joints: []*Joint{{Name: "free", Kind: Free, Child: 0}}, HasFloor: true}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	for m.Time < 1.5 {
		m.Step(dt)
	}
	p, r := m.Joints[0].FreePose()
	if math.Abs(p.Z-0.02) > 0.0008 {
		t.Fatalf("rests with its middle at %.4f m, want 0.020", p.Z)
	}
	if up := r.Dir(geom.ZAxis); up.Z < 0.999 {
		t.Fatalf("tipped: up is %v", up)
	}
	if v := b.V.Len(); v > 0.005 {
		t.Fatalf("still moving at %.4f m/s", v)
	}
	push := 0.0
	for _, c := range m.Touches() {
		push += c.Push
	}
	if w := b.Mass * 9.81; math.Abs(push-w) > 0.05*w {
		t.Fatalf("the floor pushes %.4f N, the cube weighs %.4f", push, w)
	}
}

func TestCubeSlidesToAStop(t *testing.T) {
	// sliding at 0.5 m/s with μ = √(0.5·0.7): it stops in v²/(2μg)
	b := cube("cube", 0.04, 1240, geom.V3(0, 0, 0.02))
	m := &Model{Bodies: []*Body{b}, Joints: []*Joint{{Name: "free", Kind: Free, Child: 0}}, HasFloor: true}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	m.Joints[0].SetFree(b.COM, geom.Identity, geom.V3(0.5, 0, 0), geom.Vec3{})
	for m.Time < 1 {
		m.Step(dt)
	}
	p, _ := m.Joints[0].FreePose()
	mu := math.Sqrt(0.5 * 0.7)
	want := 0.25 / (2 * mu * 9.81)
	if math.Abs(p.X-want) > 0.08*want {
		t.Fatalf("slid %.4f m, want %.4f", p.X, want)
	}
	if p.Z < 0.019 || p.Z > 0.021 {
		t.Fatalf("height %.4f", p.Z)
	}
}

func TestCubeRestsOnCube(t *testing.T) {
	// a cube dropped on a fixed one rests on its top, 40 mm up
	base := cube("base", 0.04, 1240, geom.V3(0, 0, 0.02))
	base.Fixed = true
	top := cube("top", 0.03, 1240, geom.V3(0.005, 0, 0.06))
	m := &Model{Bodies: []*Body{base, top}, Joints: []*Joint{{Name: "free", Kind: Free, Child: 1}}, HasFloor: true}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	for m.Time < 1.5 {
		m.Step(dt)
	}
	p, _ := m.Joints[0].FreePose()
	if math.Abs(p.Z-0.055) > 0.001 {
		t.Fatalf("top cube's middle at %.4f m, want 0.055", p.Z)
	}
}

func TestCubeFallsIntoCup(t *testing.T) {
	// a hollow part: a 20 mm cube dropped into a fixed cup lands on the
	// cup's inner floor (5 mm thick), not on its rim
	pos, tris := cupMesh(geom.V3(-0.03, -0.03, 0), geom.V3(0.03, 0.03, 0.04), 0.005)
	cup := &Body{Name: "cup", Fixed: true, Collision: NewShape(pos, tris, 0.002, 0.002)}
	if d := cup.Collision.Sample(geom.V3(0, 0, 0.02)); d < 0.004 {
		t.Fatalf("the cup's pocket reads %.4f (should be outside the solid)", d)
	}
	c := cube("cube", 0.02, 1240, geom.V3(0, 0, 0.05))
	m := &Model{Bodies: []*Body{cup, c}, Joints: []*Joint{{Name: "free", Kind: Free, Child: 1}}, HasFloor: true}
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	for m.Time < 1.5 {
		m.Step(dt)
	}
	p, _ := m.Joints[0].FreePose()
	if math.Abs(p.Z-0.015) > 0.001 {
		t.Fatalf("cube's middle at %.4f m, want 0.015 (on the inner floor)", p.Z)
	}
}

// cart is a chassis on four wheels (radius r) on the floor.
func cart(r float64) *Model {
	chassis := cube("chassis", 0.1, 300, geom.V3(0, 0, 0.06)) // 0.3 kg
	chassis.Collision = nil
	m := &Model{Bodies: []*Body{chassis}, Joints: []*Joint{{Name: "free", Kind: Free, Child: 0}}, HasFloor: true}
	for i, at := range []geom.Vec3{{X: 0.05, Y: 0.06, Z: r}, {X: 0.05, Y: -0.06, Z: r}, {X: -0.05, Y: 0.06, Z: r}, {X: -0.05, Y: -0.06, Z: r}} {
		mass := 0.02
		iz := mass * r * r / 2
		w := &Body{Name: "wheel", Mass: mass, COM: at, I: Mat3{{iz / 2, 0, 0}, {0, iz, 0}, {0, 0, iz / 2}}}
		m.Bodies = append(m.Bodies, w)
		m.Joints = append(m.Joints, &Joint{Name: "axle", Kind: Revolute, Parent: 0, Child: i + 1,
			Origin: at, Axis: geom.YAxis, Wheel: &Wheel{Center: at, Radius: r}})
	}
	return m
}

func TestCartRollsWhenPushed(t *testing.T) {
	// a 0.38 kg cart pushed by 0.2 N: a = F / (m + Σ I/r²)
	r := 0.03
	m := cart(r)
	if err := m.Build(); err != nil {
		t.Fatal(err)
	}
	// settle on its wheels
	for m.Time < 0.3 {
		m.Step(dt)
	}
	p0, _ := m.Joints[0].FreePose()
	if math.Abs(p0.Z-0.06) > 0.001 {
		t.Fatalf("chassis at %.4f m, want 0.06 (on its wheels)", p0.Z)
	}
	t0 := m.Time
	for m.Time < t0+1 {
		m.Bodies[0].F = geom.V3(0.2, 0, 0)
		m.Step(dt)
	}
	p, _ := m.Joints[0].FreePose()
	mass := 0.3 + 4*0.02
	eff := mass + 4*(0.02*r*r/2)/(r*r)
	want := 0.5 * 0.2 / eff
	if got := p.X - p0.X; math.Abs(got-want) > 0.03*want {
		t.Fatalf("rolled %.4f m, want %.4f", got, want)
	}
	if math.Abs(p.Y-p0.Y) > 0.001 {
		t.Fatalf("drifted sideways %.4f m", p.Y-p0.Y)
	}
	// the wheels turn as they roll: no slip
	spin := m.Joints[1].Coords[0].Q * r
	if math.Abs(spin-(p.X-p0.X)) > 0.01*want {
		t.Fatalf("wheels turned %.4f m of tread for %.4f m rolled", spin, p.X-p0.X)
	}
}
