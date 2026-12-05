package dyn

import (
	"math"

	"forma/geom"
)

// Teeth: gears and racks touch by their involute flanks. A body's sampled
// field (contact.go) is far too coarse for teeth a module or two across,
// so where two bodies' teeth mesh their contacts come from the teeth's own
// geometry: two involutes (or an involute and a rack's straight flank)
// touch on the line of action — tangent to the base circles, or square to
// the rack's flank — and how far apart two flanks are along that line is
// exact. Each step, for each line of action of each meshing pair, the
// facing flanks' gap gives a contact pushing along the line (one-sided, as
// teeth push), at a tooth that is really there (a sector gear, a rack's
// ends), where both teeth reach (their tip and form circles). The force
// goes on the bodies at the contact, so it turns the gears and loads their
// bearings as teeth do; two gears placed out of mesh never touch.

// Teeth is a gear or a rack, in its body's start frame (metres, radians).
// A gear: O its centre on its first face, Z its axis (the teeth go from O to
// O + Width·Z), angles counted from X toward Y = Z × X. A rack: O the start
// of its pitch line, X along it, Y the way its teeth point, Z across (the
// teeth go from O − Width/2·Z to O + Width/2·Z); tooth k's middle is at
// O + (k + ½)·π·Module·X.
type Teeth struct {
	Rack       bool
	O, X, Y, Z geom.Vec3
	Module     float64 // m
	Pressure   float64 // rad (20° if 0)
	Backlash   float64 // m taken off each tooth at the pitch circle (line)
	Count      int     // a gear's teeth all round; a rack's teeth
	Phase      float64 // a gear's first tooth's middle (rad from X)
	Sector     int     // the gear's teeth there are (from the first; 0: Count)
	Width      float64 // m
}

func (t *Teeth) alpha() float64 {
	if t.Pressure > 0 {
		return t.Pressure
	}
	return 20 * math.Pi / 180
}

func (t *Teeth) pitchR() float64 { return t.Module * float64(t.Count) / 2 }

// Zone says whether p (start frame) is in the teeth: the ring from just
// below the roots to past the tips, over the sector that has teeth (a
// rack's strip along its teeth), where the sampled field doesn't count
// against a body these teeth mesh with. What the teeth stand on (a lid
// round a sector gear, a rack's ends) still touches as anything does.
func (t *Teeth) Zone(p geom.Vec3) bool {
	m := t.Module
	q := p.Sub(t.O)
	if t.Rack {
		x, h, a := q.Dot(t.X), q.Dot(t.Y), q.Dot(t.Z)
		L := math.Pi * m * float64(t.Count)
		return x > 0.01*m && x < L-0.01*m && h > -1.35*m && h < 1.3*m && math.Abs(a) < t.Width/2+0.01*m
	}
	a := q.Dot(t.Z)
	if a < -0.01*m || a > t.Width+0.01*m {
		return false
	}
	v := q.Sub(t.Z.Scale(a))
	r := v.Len()
	rp := t.pitchR()
	if r < rp-1.35*m || r > rp+1.3*m {
		return false
	}
	n := t.Sector
	if n <= 0 || n >= t.Count {
		return true
	}
	// within the sector: from half a pitch before its first tooth to half
	// a pitch past its last
	pitch := 2 * math.Pi / float64(t.Count)
	ang := math.Atan2(v.Dot(t.Y), v.Dot(t.X)) - (t.Phase - pitch/2)
	ang = math.Mod(ang, 2*math.Pi)
	if ang < 0 {
		ang += 2 * math.Pi
	}
	return ang < float64(n)*pitch
}

// toothWorld is a body's teeth placed in the world.
type toothWorld struct {
	t          *Teeth
	o, x, y, z geom.Vec3
}

func placeTeeth(b *Body, t *Teeth) toothWorld {
	return toothWorld{t: t, o: b.X.Pt(t.O), x: b.X.Dir(t.X).Norm(), y: b.X.Dir(t.Y).Norm(), z: b.X.Dir(t.Z).Norm()}
}

// meshPlane is the plane two meshing teeth turn in: 2-D coordinates along
// e1, e2, square to n.
type meshPlane struct{ e1, e2, n geom.Vec3 }

func (pl meshPlane) p2(v geom.Vec3) geom.Vec2 { return geom.V2(v.Dot(pl.e1), v.Dot(pl.e2)) }
func (pl meshPlane) v3(v geom.Vec2, along float64) geom.Vec3 {
	return pl.e1.Scale(v.X).Add(pl.e2.Scale(v.Y)).Add(pl.n.Scale(along))
}

// slab is where along n the teeth are.
func (tw toothWorld) slab(n geom.Vec3) (float64, float64) {
	o := tw.o.Dot(n)
	if tw.t.Rack {
		return o - tw.t.Width/2, o + tw.t.Width/2
	}
	e := o + tw.t.Width*tw.z.Dot(n)
	return math.Min(o, e), math.Max(o, e)
}

// gear2 is a gear in the mesh plane.
type gear2 struct {
	c                 geom.Vec2
	rb, ra, form, pb  float64
	psib, theta0, dir float64 // half a tooth at the base circle; tooth 0's angle; +1 / −1 the way teeth count
	z, n              int
}

func (tw toothWorld) gear(pl meshPlane) gear2 {
	t := tw.t
	a := t.alpha()
	rp := t.pitchR()
	rb := rp * math.Cos(a)
	s := math.Pi*t.Module/2 - t.Backlash
	n := t.Sector
	if n <= 0 || n > t.Count {
		n = t.Count
	}
	d0 := tw.x.Scale(math.Cos(t.Phase)).Add(tw.y.Scale(math.Sin(t.Phase)))
	dir := 1.0
	if tw.z.Dot(pl.n) < 0 {
		dir = -1
	}
	return gear2{c: pl.p2(tw.o), rb: rb, ra: rp + t.Module, form: math.Max(rb, rp-1.25*t.Module),
		pb: 2 * math.Pi * rb / float64(t.Count), psib: s/(2*rp) + math.Tan(a) - a,
		theta0: pl.p2(d0).Angle(), dir: dir, z: t.Count, n: n}
}

// flanks is one body's flanks along a line of action: one at S0 and every
// pitch from it, its material behind them (−1: at smaller S) or ahead
// (+1); its teeth reach along the line from lo to hi; tooth says whether a
// tooth is there for a flank at S.
type flanks struct {
	s0, pitch, lo, hi float64
	side              float64
	tooth             func(s float64) bool
}

// gearFlanks: the gear's flanks along the line q + S·d, the line tangent to
// its base circle, the mesh lying on the zeta side of the tangent point.
func (g gear2) flanks(q, d geom.Vec2, zeta float64) flanks {
	sT := g.c.Sub(q).Dot(d)
	tp := q.Add(d.Scale(sT)) // the tangent point
	gamma := tp.Sub(g.c).Angle()
	tang := geom.V2(-math.Sin(gamma), math.Cos(gamma))
	sigma := math.Copysign(1, d.Dot(tang))
	lam := sigma * zeta // the side of the tangent point in the gear's own s
	// the flanks on that side: base angle β = θ + ψb (λ > 0) or θ − ψb, at
	// s = rb·(β − γ) along the tangent
	beta0 := g.theta0 + lam*g.psib
	s0 := g.rb * (beta0 - gamma)
	lo := math.Sqrt(math.Max(0, g.form*g.form-g.rb*g.rb))
	hi := math.Sqrt(math.Max(0, g.ra*g.ra-g.rb*g.rb))
	a, b := sT+zeta*lo, sT+zeta*hi
	tooth := func(S float64) bool {
		if g.n >= g.z {
			return true
		}
		s := sigma * (S - sT)
		theta := gamma + s/g.rb - lam*g.psib
		k := math.Round((theta - g.theta0) * g.dir * float64(g.z) / (2 * math.Pi))
		ki := int(k) % g.z
		if ki < 0 {
			ki += g.z
		}
		return ki < g.n
	}
	return flanks{s0: sT + sigma*s0, pitch: g.pb, lo: math.Min(a, b), hi: math.Max(a, b), side: -zeta, tooth: tooth}
}

// rack2 is a rack in the mesh plane.
type rack2 struct {
	o, u, w    geom.Vec2 // pitch line start; along; the teeth's way
	m, p, s, a float64
	count      int
}

func (tw toothWorld) rack(pl meshPlane) rack2 {
	t := tw.t
	p := math.Pi * t.Module
	return rack2{o: pl.p2(tw.o), u: pl.p2(tw.x).Norm(), w: pl.p2(tw.y).Norm(), m: t.Module, p: p,
		s: p/2 - t.Backlash, a: t.alpha(), count: t.Count}
}

// normal is the outward normal of the rack's flanks facing eps·u.
func (r rack2) normal(eps float64) geom.Vec2 {
	return r.u.Scale(eps * math.Cos(r.a)).Add(r.w.Scale(math.Sin(r.a)))
}

// flanks: the rack's flanks facing eps·u along q + S·d, d their normal.
func (r rack2) flanks(q, d geom.Vec2, eps float64) flanks {
	f0 := r.o.Add(r.u.Scale(0.5*r.p + eps*r.s/2))
	hq := q.Sub(r.o).Dot(r.w)
	sa := math.Sin(r.a)
	tooth := func(S float64) bool {
		pt := q.Add(d.Scale(S)).Sub(r.o)
		h, x := pt.Dot(r.w), pt.Dot(r.u)
		mid := x - eps*(r.s/2-h*math.Tan(r.a))
		k := math.Round(mid/r.p - 0.5)
		return k >= 0 && int(k) < r.count
	}
	return flanks{s0: f0.Sub(q).Dot(d), pitch: r.p * math.Cos(r.a),
		lo: (-1.25*r.m - hq) / sa, hi: (r.m - hq) / sa, side: -1, tooth: tooth}
}

// meshContact is a contact two flanks make: behind is the body whose
// material lies at smaller S (pushed toward −d), ahead the other.
type meshContact struct {
	p      geom.Vec2
	d      geom.Vec2
	gap    float64
	behind int // 0: the first body, 1: the second
}

// meet finds where a body's flanks (f, material behind) and another's (g,
// material ahead) face each other within reach of both: the gap between
// them and the contact nearest the middle of the stretch both teeth reach.
func meet(q, d geom.Vec2, f, g flanks) (meshContact, bool) {
	lo, hi := math.Max(f.lo, g.lo), math.Min(f.hi, g.hi)
	if hi <= lo {
		return meshContact{}, false
	}
	pb := f.pitch
	gap := g.s0 - f.s0
	gap -= pb * math.Round(gap/pb)
	mid := (lo + hi) / 2
	// the flank of f nearest the middle, then any others in reach
	base := f.s0 + pb*math.Round((mid-gap/2-f.s0)/pb)
	best, found := 0.0, false
	for k := -2; k <= 2; k++ {
		s := base + float64(k)*pb + gap/2
		if s < lo || s > hi || !f.tooth(s-gap/2) || !g.tooth(s+gap/2) {
			continue
		}
		if !found || math.Abs(s-mid) < math.Abs(best-mid) {
			best, found = s, true
		}
	}
	if !found {
		return meshContact{}, false
	}
	return meshContact{p: q.Add(d.Scale(best)), d: d, gap: gap}, true
}

// meshes are the contacts of two teeth now: none unless their axes are
// parallel, their widths overlap and they reach each other.
func meshes(A, B toothWorld) ([]meshContact, meshPlane, float64, bool) {
	if A.t.Rack && B.t.Rack {
		return nil, meshPlane{}, 0, false
	}
	if A.t.Rack { // the gear first
		cs, pl, along, ok := meshes(B, A)
		for i := range cs {
			cs[i].behind = 1 - cs[i].behind
		}
		return cs, pl, along, ok
	}
	n := A.z
	if math.Abs(n.Dot(B.z)) < 0.9998 {
		return nil, meshPlane{}, 0, false
	}
	a0, a1 := A.slab(n)
	b0, b1 := B.slab(n)
	z0, z1 := math.Max(a0, b0), math.Min(a1, b1)
	if z1 <= z0 {
		return nil, meshPlane{}, 0, false
	}
	e1 := n.AnyPerp().Norm()
	pl := meshPlane{e1: e1, e2: n.Cross(e1), n: n}
	along := (z0 + z1) / 2
	ga := A.gear(pl)
	var out []meshContact
	if B.t.Rack {
		r := B.rack(pl)
		hc := ga.c.Sub(r.o).Dot(r.w)
		if hc < 0 || hc > ga.ra+1.25*r.m+0.01*r.m {
			return nil, pl, 0, false
		}
		p0 := ga.c.Sub(r.w.Scale(hc)) // under the gear on the pitch line
		for _, eps := range []float64{1, -1} {
			d := r.normal(eps)
			perp := d.Perp()
			// the tangent line through the side nearer the pitch point
			t1, t2 := ga.c.Add(perp.Scale(ga.rb)), ga.c.Sub(perp.Scale(ga.rb))
			q := t1
			if math.Abs(p0.Sub(t2).Dot(perp)) < math.Abs(p0.Sub(t1).Dot(perp)) {
				q = t2
			}
			rf := r.flanks(q, d, eps)
			gf := ga.flanks(q, d, -1)
			if c, ok := meet(q, d, rf, gf); ok {
				c.behind = 1 // the rack is behind its flank
				out = append(out, c)
			}
		}
		return out, pl, along, true
	}
	gb := B.gear(pl)
	C := gb.c.Dist(ga.c)
	if C <= ga.rb+gb.rb || C >= ga.ra+gb.ra {
		return nil, pl, 0, false
	}
	u := gb.c.Sub(ga.c).Scale(1 / C)
	q := ga.c.Add(u.Scale(C * ga.rb / (ga.rb + gb.rb)))
	th := math.Asin((ga.rb + gb.rb) / C)
	for _, sgn := range []float64{1, -1} {
		c, s := math.Cos(sgn*th), math.Sin(sgn*th)
		d := geom.V2(u.X*c-u.Y*s, u.X*s+u.Y*c)
		if gb.c.Sub(ga.c).Dot(d) < 0 { // from A's tangent point toward B's
			d = d.Scale(-1)
		}
		fa := ga.flanks(q, d, 1)
		fb := gb.flanks(q, d, -1)
		if cm, ok := meet(q, d, fa, fb); ok {
			cm.behind = 0
			out = append(out, cm)
		}
	}
	return out, pl, along, true
}

// toothFriction is the friction coefficient between teeth.
const toothFriction = 0.15

// toothContacts are the contacts of bodies ai and bi's meshing teeth, and
// whether any of their teeth mesh (so their fields leave the teeth alone).
func (m *Model) toothContacts(ai, bi int) ([]contact, bool) {
	A, B := m.Bodies[ai], m.Bodies[bi]
	if len(A.Teeth) == 0 || len(B.Teeth) == 0 {
		return nil, false
	}
	var out []contact
	any := false
	for i := range A.Teeth {
		ta := placeTeeth(A, &A.Teeth[i])
		for j := range B.Teeth {
			tb := placeTeeth(B, &B.Teeth[j])
			cs, pl, along, ok := meshes(ta, tb)
			if !ok {
				continue
			}
			any = true
			for _, c := range cs {
				if c.gap > contactMargin {
					continue
				}
				p := pl.v3(c.p, along)
				d := pl.v3(c.d, 0)
				// n points out of b toward a: the body behind is pushed
				// toward −d
				a, b := ai, bi
				if c.behind == 1 {
					a, b = bi, ai
				}
				out = append(out, contact{a: a, b: b, p: p, n: d.Neg(), depth: -c.gap, mu: toothFriction})
			}
		}
	}
	return out, any
}

// inTeeth says whether a body's point (start frame) is in any of its
// teeth's bands.
func (b *Body) inTeeth(p geom.Vec3) bool {
	for i := range b.Teeth {
		if b.Teeth[i].Zone(p) {
			return true
		}
	}
	return false
}
