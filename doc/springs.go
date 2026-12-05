package doc

// Springs (M23): a helical compression spring on a slider joint, built
// between a point on the fixed part (Start, along the joint's axis from
// its origin) and one on the moving part (End, along it with the joint at
// 0), so it stretches and squashes as the joint moves. Its rate comes from
// its wire, coil and material (k = G·d⁴ / 8·D³·n); in a motion study it
// acts on the joint like the joint's own spring, and is drawn stretching.

import (
	"fmt"
	"math"

	"forma/brep"
	"forma/geom"
	"forma/ops"
)

// SpringInputs: wire and outer diameters, total coils, where it starts and
// ends, its free length, its material, closed (ground) ends.
var SpringInputs = [][2]string{{"Wire", "1"}, {"Diameter", "10"}, {"Coils", "8"}, {"Start", "0"}, {"End", "20"},
	{"Free length", "30"}, {"Material", "Steel"}, {"Ground ends", "1"}}

// SpringMaterials and their shear moduli (MPa).
var SpringMaterials = map[string]float64{"Steel": 79300, "Stainless": 69000, "PLA": 1300, "PETG": 1100}

// SpringMaterialNames in the order the UI lists them.
var SpringMaterialNames = []string{"Steel", "Stainless", "PLA", "PETG"}

// NewSpring is a spring on slider joint j.
func NewSpring(j *Feature) *Feature {
	return withInputs(&Feature{Kind: KSpring, Ref: j.ID}, SpringInputs)
}

// springGeom is a spring's shape as the design has it.
type springGeom struct {
	joint            *Feature
	base, axis       geom.Vec3 // its foot and its axis (from the foot to its top)
	x, y             geom.Vec3 // across it
	length, distance float64   // now, and the joint's distance it was built at
	wire, mean       float64
	coils            float64
	ground           bool
	start, end, free float64
	rate             float64 // N/mm
}

func (d *Document) springOf(f *Feature) (springGeom, error) {
	var s springGeom
	j := d.Feature(f.Ref)
	if j == nil || j.Kind != KJoint {
		return s, fmt.Errorf("its joint is gone")
	}
	if MotionInput(j) != "Distance" && j.Inputs["Type"] != "Cylindrical" {
		return s, fmt.Errorf("a spring goes on a slider joint")
	}
	if j.JointAxis.Z == (geom.Vec3{}) {
		return s, fmt.Errorf("its joint isn't placed")
	}
	num := map[string]*float64{"Wire": &s.wire, "Diameter": &s.mean, "Coils": &s.coils, "Start": &s.start, "End": &s.end, "Free length": &s.free}
	for k, p := range num {
		v, err := d.input(f, k)
		if err != nil {
			return s, err
		}
		*p = v
	}
	s.ground = f.Inputs["Ground ends"] != "0"
	dist, err := d.input(j, "Distance")
	if err != nil {
		return s, err
	}
	if lo, hi, ok := d.Limits(j, "Distance"); ok {
		dist = math.Max(lo, math.Min(hi, dist))
	}
	s.distance = dist
	s.mean -= s.wire // outer diameter → mean
	switch {
	case s.wire <= 0:
		return s, fmt.Errorf("the wire must be more than 0")
	case s.mean <= s.wire:
		return s, fmt.Errorf("the diameter must be more than twice the wire")
	case s.coils < 2:
		return s, fmt.Errorf("a spring needs 2 coils or more")
	case s.coils > 200:
		return s, fmt.Errorf("%g coils: too many", s.coils)
	}
	ax := j.JointAxis
	s.joint = j
	s.axis = ax.Z
	s.x, s.y = ax.X, ax.Y
	s.base = ax.O.Add(ax.Z.Scale(s.start))
	s.length = s.end + dist - s.start
	if s.length < 0 {
		s.axis, s.length = s.axis.Neg(), -s.length
		s.x = s.x.Neg()
	}
	if solid := s.coils * s.wire * 1.02; s.length < solid {
		return s, fmt.Errorf("squashed to %.2f mm, under its solid height %.2f mm", s.length, solid)
	}
	g := SpringMaterials[f.Inputs["Material"]]
	if g == 0 {
		g = SpringMaterials["Steel"]
	}
	active := s.coils
	if s.ground {
		active -= 2
	}
	if active < 0.5 {
		return s, fmt.Errorf("too few coils to spring (two are its closed ends)")
	}
	s.rate = g * math.Pow(s.wire, 4) / (8 * math.Pow(s.mean, 3) * active)
	return s, nil
}

// buildSpring makes the spring's body: a coil of round wire round the
// joint's axis, closed at its ends when ground.
func (d *Document) buildSpring(f *Feature) error {
	s, err := d.springOf(f)
	if err != nil {
		return err
	}
	pos, tris := springMesh(s)
	b, err := ops.MeshSolid(f.Name, pos, tris)
	if err != nil {
		return err
	}
	f.Bodies = []*brep.Body{b}
	f.Warn = fmt.Sprintf("%s N/mm; free at %s mm (now %s mm)", num(math.Round(s.rate*1000)/1000), num(s.free), num(math.Round(s.length*100)/100))
	return nil
}

// springMesh is the coil as a closed mesh: a tube of 8 sides round a helix
// of 24 steps a turn, its ends capped.
func springMesh(s springGeom) ([]geom.Vec3, [][3]int) {
	const per, sides = 24, 8
	r, rw := s.mean/2, s.wire/2
	n := int(math.Ceil(s.coils * per))
	z0, z1 := rw, s.length-rw
	closed := s.wire * 1.05
	// the height of the centre line at turn t
	height := func(t float64) float64 {
		if !s.ground || s.coils < 3 {
			return z0 + (z1-z0)*t/s.coils
		}
		mid := (z1 - z0 - 2*closed) / (s.coils - 2)
		switch {
		case t <= 1:
			return z0 + closed*t
		case t >= s.coils-1:
			return z1 - closed*(s.coils-t)
		}
		return z0 + closed + mid*(t-1)
	}
	at := func(t float64) geom.Vec3 {
		a := t * 2 * math.Pi
		return s.base.Add(s.x.Scale(r * math.Cos(a))).Add(s.y.Scale(r * math.Sin(a))).Add(s.axis.Scale(height(t)))
	}
	var pos []geom.Vec3
	for i := 0; i <= n; i++ {
		t := s.coils * float64(i) / float64(n)
		c := at(t)
		dt := 1e-4
		tan := at(math.Min(s.coils, t+dt)).Sub(at(math.Max(0, t-dt))).Norm()
		in := s.base.Add(s.axis.Scale(s.axis.Dot(c.Sub(s.base)))).Sub(c) // toward the axis
		nrm := in.Sub(tan.Scale(in.Dot(tan))).Norm()
		bin := tan.Cross(nrm)
		for k := 0; k < sides; k++ {
			a := float64(k) / sides * 2 * math.Pi
			pos = append(pos, c.Add(nrm.Scale(rw*math.Cos(a))).Add(bin.Scale(rw*math.Sin(a))))
		}
	}
	var tris [][3]int
	ring := func(i, k int) int { return i*sides + (k+sides)%sides }
	for i := 0; i < n; i++ {
		for k := 0; k < sides; k++ {
			a, b, c, e := ring(i, k), ring(i, k+1), ring(i+1, k+1), ring(i+1, k)
			tris = append(tris, [3]int{a, c, b}, [3]int{a, e, c})
		}
	}
	// caps
	c0, c1 := len(pos), len(pos)+1
	pos = append(pos, at(0), at(s.coils))
	for k := 0; k < sides; k++ {
		tris = append(tris, [3]int{c0, ring(0, k), ring(0, k+1)})
		tris = append(tris, [3]int{c1, ring(n, k+1), ring(n, k)})
	}
	// outward: flip it all if the volume came out negative
	vol := 0.0
	for _, t := range tris {
		vol += pos[t[0]].Dot(pos[t[1]].Cross(pos[t[2]]))
	}
	if vol < 0 {
		for i := range tris {
			tris[i][1], tris[i][2] = tris[i][2], tris[i][1]
		}
	}
	return pos, tris
}

// SpringOn is a spring step's rate (N/mm) and the distance its joint is at
// when it is free (mm), for a motion study.
func (d *Document) SpringOn(f *Feature) (rate, rest float64, ok bool) {
	s, err := d.springOf(f)
	if err != nil {
		return 0, 0, false
	}
	// its length is end + distance − start: free at free − end + start
	return s.rate, s.free - s.end + s.start, true
}
