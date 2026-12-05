package ops

import (
	"math"
	"testing"

	"forma/geom"
	"forma/sketch"
)

// gearOutline samples a region's outer loop finely.
func gearOutline(r sketch.Region) []geom.Vec2 {
	var pts []geom.Vec2
	for _, s := range r.Outer {
		p := sketch.SegPoints(s, 0.002)
		if !s.Arc && s.Ctrl == nil { // a line: points along it too
			n := int(math.Ceil(s.A.Dist(s.B) / 0.005))
			p = p[:0]
			for i := 0; i <= n; i++ {
				p = append(p, s.A.Add(s.B.Sub(s.A).Scale(float64(i)/float64(n))))
			}
		}
		pts = append(pts, p[:len(p)-1]...)
	}
	return pts
}

func polyArea(p []geom.Vec2) float64 {
	a := 0.0
	for i := range p {
		a += p[i].Cross(p[(i+1)%len(p)]) / 2
	}
	return a
}

func inside(p geom.Vec2, poly []geom.Vec2) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

func moved(p []geom.Vec2, ang float64, by geom.Vec2) []geom.Vec2 {
	out := make([]geom.Vec2, len(p))
	c, s := math.Cos(ang), math.Sin(ang)
	for i, q := range p {
		out[i] = geom.V2(c*q.X-s*q.Y, s*q.X+c*q.Y).Add(by)
	}
	return out
}

// The flanks are the involute: every sampled point of a Bézier flank lies
// on it (by its radius, its angle is the involute's) to a micron.
func TestGearFlanksAreInvolutes(t *testing.T) {
	g := GearSpec{Module: 2, Teeth: 17, Backlash: 0.1}
	reg, err := g.Profile()
	if err != nil {
		t.Fatal(err)
	}
	worst, n := 0.0, 0
	pitch := 2 * math.Pi / float64(g.Teeth)
	for _, s := range reg.Outer {
		if s.Ctrl == nil {
			continue
		}
		n++
		for _, p := range sketch.SegPoints(s, 0.0005) {
			rho := p.Len()
			ang := math.Atan2(p.Y, p.X)
			// the nearest tooth's middle, and which side the point is on
			k := math.Round(ang / pitch)
			off := ang - k*pitch
			want := g.halfAngle(rho)
			err := math.Abs(math.Abs(off)-want) * rho
			worst = math.Max(worst, err)
		}
	}
	if n != 8*g.Teeth { // two flanks a tooth, four pieces a flank
		t.Fatalf("%d Bézier pieces, want %d", n, 8*g.Teeth)
	}
	if worst > 0.0015 {
		t.Fatalf("a flank is %.4f mm off the involute", worst)
	}
}

func TestGearSolid(t *testing.T) {
	g := GearSpec{Module: 1.5, Teeth: 20, Backlash: 0.1, Bore: 5}
	b, err := Gear("gear", g, geom.World, 6)
	if err != nil {
		t.Fatal(err)
	}
	v := checkSolid(t, b)
	reg, _ := g.Profile()
	want := (polyArea(gearOutline(reg)) - math.Pi*2.5*2.5) * 6
	if math.Abs(v-want) > 1e-3*want {
		t.Fatalf("volume %.3f mm³, want %.3f", v, want)
	}
	// a sector: a quarter of the teeth
	g.Segment = 90
	reg, err = g.Profile()
	if err != nil {
		t.Fatal(err)
	}
	tips := 0
	for _, s := range reg.Outer {
		if s.Arc && math.Abs(s.R-g.Tip()) < 1e-6 {
			tips++
		}
	}
	if tips != 5 {
		t.Fatalf("a 90° sector of a 20-tooth gear has %d teeth, want 5", tips)
	}
	if _, err := Gear("sector", g, geom.World, 6); err != nil {
		t.Fatal(err)
	}
}

// Two gears at their centre distance turn together without their teeth
// ever overlapping, and without more play than the backlash: the involute
// profiles are conjugate.
func TestGearsMesh(t *testing.T) {
	a := GearSpec{Module: 1, Teeth: 12, Backlash: 0.05}
	b := GearSpec{Module: 1, Teeth: 30, Backlash: 0.05}
	// b's tooth gap faces a's tooth at the start
	b.Phase = 180 + 180/float64(b.Teeth)
	ra, _ := a.Profile()
	rb, _ := b.Profile()
	pa, pb := gearOutline(ra), gearOutline(rb)
	c := a.Pitch() + b.Pitch()
	for step := 0; step < 24; step++ {
		th := float64(step) / 24 * 2 * math.Pi / float64(a.Teeth) // through one tooth
		A := moved(pa, th, geom.Vec2{})
		B := moved(pb, -th*float64(a.Teeth)/float64(b.Teeth), geom.V2(c, 0))
		gap := math.Inf(1)
		for _, p := range A {
			if p.Dist(geom.V2(c, 0)) > b.Tip()+0.01 {
				continue
			}
			if inside(p, B) {
				t.Fatalf("at %.2f°: a's tooth is inside b's at %v", th*180/math.Pi, p)
			}
			for _, q := range B {
				gap = math.Min(gap, p.Dist(q))
			}
		}
		if gap > 0.08 {
			t.Fatalf("at %.2f°: %.3f mm between the teeth (play past the backlash)", th*180/math.Pi, gap)
		}
	}
}

// A pinion on a rack: the rack moves its pitch radius × the angle.
func TestRackMeshesPinion(t *testing.T) {
	g := GearSpec{Module: 1, Teeth: 16, Backlash: 0.05}
	r := RackSpec{Module: 1, Teeth: 10, Backlash: 0.05, Base: 3}
	rr, err := r.Profile()
	if err != nil {
		t.Fatal(err)
	}
	b, err := Rack("rack", r, geom.World, 5)
	if err != nil {
		t.Fatal(err)
	}
	checkSolid(t, b)
	// the pinion above the rack, its pitch circle on the rack's pitch line,
	// a tooth pointing down into a gap (the gaps are at x = k·p)
	g.Phase = -90
	rg, _ := g.Profile()
	pg, pr := gearOutline(rg), gearOutline(rr)
	p := math.Pi * g.Module
	centre := geom.V2(5*p, g.Pitch())
	for step := 0; step < 24; step++ {
		th := float64(step) / 24 * 2 * math.Pi / float64(g.Teeth)
		// turning clockwise (−θ) rolls it to the right: the rack, held, sees
		// the pinion's centre move r·θ
		G := moved(pg, -th, centre.Add(geom.V2(g.Pitch()*th, 0)))
		gap := math.Inf(1)
		for _, q := range G {
			if q.Y > g.Module+0.01 {
				continue
			}
			if inside(q, pr) {
				t.Fatalf("at %.2f°: the pinion is inside the rack at %v", th*180/math.Pi, q)
			}
			for _, s := range pr {
				gap = math.Min(gap, q.Dist(s))
			}
		}
		if gap > 0.08 {
			t.Fatalf("at %.2f°: %.3f mm of play", th*180/math.Pi, gap)
		}
	}
}
