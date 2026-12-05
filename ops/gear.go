package ops

import (
	"fmt"
	"math"

	"forma/brep"
	"forma/geom"
	"forma/sketch"
)

// Gears (M23): involute spur gears and racks by their module, as profiles
// extruded into solids. A tooth's flanks are involutes of the base circle,
// each drawn as cubic Béziers; its tip is an arc of the addendum circle, its root an arc
// of the dedendum circle (1.25 modules in) joined to the flank by a radial
// line where the base circle is outside it. (Four Béziers a flank keep it
// within a micron or two of the true involute.)

// GearSpec is a spur gear.
type GearSpec struct {
	Module   float64 // mm: pitch diameter / teeth
	Teeth    int
	Pressure float64 // degrees (20)
	Backlash float64 // mm taken off each tooth at the pitch circle (a printing clearance)
	// Segment is how much of the round has teeth (degrees; 360 or 0: all
	// of it): a sector gear, the rest at the root circle.
	Segment float64
	Phase   float64 // degrees: the first tooth's middle from the X axis
	Bore    float64 // mm: the shaft hole's diameter (0: none)
}

// Pitch, Base, Tip and Root are its circles' radii.
func (g GearSpec) Pitch() float64 { return g.Module * float64(g.Teeth) / 2 }
func (g GearSpec) Base() float64  { return g.Pitch() * math.Cos(g.alpha()) }
func (g GearSpec) Tip() float64   { return g.Pitch() + g.Module }
func (g GearSpec) Root() float64  { return g.Pitch() - 1.25*g.Module }

func (g GearSpec) alpha() float64 {
	if g.Pressure <= 0 {
		return 20 * math.Pi / 180
	}
	return g.Pressure * math.Pi / 180
}

func inv(a float64) float64 { return math.Tan(a) - a }

// halfAngle is half a tooth's angular width at radius rho.
func (g GearSpec) halfAngle(rho float64) float64 {
	r, rb := g.Pitch(), g.Base()
	s := math.Pi*g.Module/2 - g.Backlash
	psiP := s / (2 * r)
	ar := 0.0
	if rho > rb {
		ar = math.Acos(rb / rho)
	}
	return psiP + inv(g.alpha()) - inv(ar)
}

func (g GearSpec) check() error {
	switch {
	case g.Module <= 0:
		return fmt.Errorf("the module must be more than 0")
	case g.Teeth < 4:
		return fmt.Errorf("a gear needs 4 teeth or more")
	case g.Teeth > 400:
		return fmt.Errorf("%d teeth: too many (400 at most)", g.Teeth)
	case g.Pressure != 0 && (g.Pressure < 10 || g.Pressure > 35):
		return fmt.Errorf("a pressure angle of %g°: 10–35°", g.Pressure)
	case g.Backlash < 0 || g.Backlash >= math.Pi*g.Module/4:
		return fmt.Errorf("a backlash of %g mm: 0 to a quarter of the tooth", g.Backlash)
	case g.Bore > 0 && g.Bore/2 >= g.Root()-0.2*g.Module:
		return fmt.Errorf("a %g mm bore leaves no rim under the teeth (the root circle is %.2f mm across)", g.Bore, 2*g.Root())
	}
	return nil
}

// Profile is the gear's outline in its plane (centre at the origin), the
// bore its hole.
func (g GearSpec) Profile() (sketch.Region, error) {
	if err := g.check(); err != nil {
		return sketch.Region{}, err
	}
	z := g.Teeth
	ra, rf, rb := g.Tip(), g.Root(), g.Base()
	// a tip that would come to a point is cut back to where the flanks meet
	for g.halfAngle(ra) < 0.02/float64(z) && ra > g.Pitch() {
		ra -= 0.01 * g.Module
	}
	rho0 := math.Max(rb, rf)
	pitch := 2 * math.Pi / float64(z)
	phase := g.Phase * math.Pi / 180
	n := z
	if g.Segment > 0 && g.Segment < 360 {
		n = max(1, int(math.Round(g.Segment/360*float64(z))))
	}
	polar := func(r, a float64) geom.Vec2 { return geom.V2(r*math.Cos(a), r*math.Sin(a)) }
	var segs []sketch.Seg
	line := func(a, b geom.Vec2) {
		if a.Dist(b) > 1e-9 {
			segs = append(segs, sketch.Seg{A: a, B: b})
		}
	}
	arc := func(r, a0, a1 float64) {
		if a1-a0 > 1e-9 {
			segs = append(segs, sketch.Seg{Arc: true, A: polar(r, a0), B: polar(r, a1), C: geom.Vec2{}, R: r, CCW: true})
		}
	}
	// a flank: the involute from rho0 to ra on one side of the tooth whose
	// middle is at angle mid (side −1: the lower, traced outward; +1: the
	// upper, traced inward)
	flank := func(mid float64, side float64) {
		tOf := func(rho float64) float64 {
			if rho <= rb {
				return 0
			}
			return math.Sqrt(rho*rho/(rb*rb) - 1)
		}
		// t is the involute's roll angle; the pieces are Hermite cubics in
		// u = t²/2 (its arc length / rb), whose derivative never vanishes
		t0, t1 := tOf(rho0), tOf(ra)
		// the involute's start on the base circle, for this flank: unwound
		// toward the tooth's middle (counter-clockwise on the lower flank,
		// clockwise on the upper)
		beta := mid + side*g.halfAngle(rb)
		pt := func(u float64) (geom.Vec2, geom.Vec2) {
			t := math.Sqrt(2 * u)
			a := beta - side*t
			p := geom.V2(rb*(math.Cos(a)-side*t*math.Sin(a)), rb*(math.Sin(a)+side*t*math.Cos(a)))
			d := geom.V2(rb*math.Cos(a), rb*math.Sin(a)) // dP/du, outward
			return p, d
		}
		pieces := 4
		var bz [][4]geom.Vec2
		for k := 0; k < pieces; k++ {
			// even in t, not u: the pieces short near the base circle, where
			// the involute curls tightest
			ta := t0 + (t1-t0)*float64(k)/float64(pieces)
			tb := t0 + (t1-t0)*float64(k+1)/float64(pieces)
			ua, ub := ta*ta/2, tb*tb/2
			pa, da := pt(ua)
			pb, db := pt(ub)
			h := (ub - ua) / 3
			bz = append(bz, [4]geom.Vec2{pa, pa.Add(da.Scale(h)), pb.Sub(db.Scale(h)), pb})
		}
		if side > 0 { // traced inward: reverse
			for i, j := 0, len(bz)-1; i < j; i, j = i+1, j-1 {
				bz[i], bz[j] = bz[j], bz[i]
			}
			for i := range bz {
				bz[i] = [4]geom.Vec2{bz[i][3], bz[i][2], bz[i][1], bz[i][0]}
			}
		}
		for _, c := range bz {
			segs = append(segs, sketch.Seg{A: c[0], B: c[3], Ctrl: []geom.Vec2{c[0], c[1], c[2], c[3]}})
		}
	}
	h0, ha := g.halfAngle(rho0), g.halfAngle(ra)
	for k := 0; k < n; k++ {
		mid := phase + float64(k)*pitch
		lo, hi := mid-h0, mid+h0
		// up the lower side: root to the flank's foot, the flank, the tip
		line(polar(rf, lo), polar(rho0, lo))
		flank(mid, -1)
		arc(ra, mid-ha, mid+ha)
		flank(mid, +1)
		line(polar(rho0, hi), polar(rf, hi))
		// the root to the next tooth (or round the toothless part)
		next := phase + float64(k+1)*pitch - h0
		if k == n-1 {
			next = phase + 2*math.Pi - h0
		}
		arc(rf, hi, next)
	}
	reg := sketch.Region{Outer: segs}
	if g.Bore > 0 {
		r := g.Bore / 2
		// clockwise, in two halves
		reg.Holes = [][]sketch.Seg{{
			{Arc: true, A: polar(r, 0), B: polar(r, -math.Pi), R: r, CCW: false},
			{Arc: true, A: polar(r, -math.Pi), B: polar(r, -2*math.Pi), R: r, CCW: false},
		}}
	}
	return reg, nil
}

// Gear is the gear as a solid: its profile in the plane through f.O
// across f.Z, extruded thickness along f.Z.
func Gear(name string, g GearSpec, f geom.Frame, thickness float64) (*brep.Body, error) {
	if thickness <= 0 {
		return nil, fmt.Errorf("the thickness must be more than 0")
	}
	reg, err := g.Profile()
	if err != nil {
		return nil, err
	}
	return Extrude(name, reg, f, 0, thickness)
}

// RackSpec is a straight rack meshing with GearSpec gears of its module.
type RackSpec struct {
	Module   float64
	Teeth    int
	Pressure float64 // degrees (20)
	Backlash float64 // mm off each tooth at the pitch line
	Base     float64 // mm of solid under the teeth's roots
}

// Length is the rack's length: a pitch a tooth.
func (r RackSpec) Length() float64 { return math.Pi * r.Module * float64(r.Teeth) }

// Profile is the rack's outline: along X from 0 to its length, the pitch
// line at y = 0, the teeth up to y = m, the roots at −1.25 m and its base
// under them.
func (r RackSpec) Profile() (sketch.Region, error) {
	m := r.Module
	switch {
	case m <= 0:
		return sketch.Region{}, fmt.Errorf("the module must be more than 0")
	case r.Teeth < 1 || r.Teeth > 1000:
		return sketch.Region{}, fmt.Errorf("%d teeth: 1 to 1000", r.Teeth)
	case r.Base <= 0:
		return sketch.Region{}, fmt.Errorf("the base must be more than 0")
	}
	a := 20 * math.Pi / 180
	if r.Pressure > 0 {
		a = r.Pressure * math.Pi / 180
	}
	p := math.Pi * m
	s := p/2 - r.Backlash
	if s <= 0 {
		return sketch.Region{}, fmt.Errorf("a backlash of %g mm leaves no tooth", r.Backlash)
	}
	tip := s/2 - m*math.Tan(a)
	root := s/2 + 1.25*m*math.Tan(a)
	if tip < 0.05*m || root > p/2 {
		return sketch.Region{}, fmt.Errorf("a pressure angle of %g° doesn't fit", r.Pressure)
	}
	L := r.Length()
	yr, ya := -1.25*m, m
	bottom := yr - r.Base
	// the top, left to right
	top := []geom.Vec2{geom.V2(0, yr)}
	for k := 0; k < r.Teeth; k++ {
		x := (float64(k) + 0.5) * p
		top = append(top, geom.V2(x-root, yr), geom.V2(x-tip, ya), geom.V2(x+tip, ya), geom.V2(x+root, yr))
	}
	top = append(top, geom.V2(L, yr))
	pts := []geom.Vec2{geom.V2(0, bottom), geom.V2(L, bottom)}
	for i := len(top) - 1; i >= 0; i-- {
		pts = append(pts, top[i])
	}
	var segs []sketch.Seg
	for i := range pts {
		a, b := pts[i], pts[(i+1)%len(pts)]
		if a.Dist(b) > 1e-9 {
			segs = append(segs, sketch.Seg{A: a, B: b})
		}
	}
	return sketch.Region{Outer: segs}, nil
}

// Rack is the rack as a solid: its profile in f's XY plane (along f.X, the
// teeth toward f.Y), extruded width across, centred on f.O.
func Rack(name string, r RackSpec, f geom.Frame, width float64) (*brep.Body, error) {
	if width <= 0 {
		return nil, fmt.Errorf("the width must be more than 0")
	}
	reg, err := r.Profile()
	if err != nil {
		return nil, err
	}
	return Extrude(name, reg, f, -width/2, width/2)
}
