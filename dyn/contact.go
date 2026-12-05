package dyn

import (
	"math"
	"sort"

	"forma/geom"
)

// Contact: each body that touches carries a Shape — a signed distance
// field of its solid on a grid (negative inside) and points spread over its
// skin, both in its start frame. Two bodies touch where the points of one
// lie inside (or within a hair of) the other's field; a body touches the
// floor where its points go below it. That handles any solid, hollow ones
// included: a deck in a box, a lid closing on it.

// Shape is what a body touches with.
type Shape struct {
	// the field: Cells[(z·NY + y)·NX + x] at Min + (x, y, z)·Cell
	Min        geom.Vec3
	Cell       float64
	NX, NY, NZ int
	Dist       []float32
	// Points on the skin (start frame).
	Points []geom.Vec3
	Lo, Hi geom.Vec3 // the points' bounds
}

// NewShape builds a body's shape from its closed, outward-facing triangle
// mesh (start frame, metres). cell is the field's spacing, spacing the
// points' (about that far apart).
func NewShape(pos []geom.Vec3, tris [][3]int, cell, spacing float64) *Shape {
	var lo, hi geom.Vec3
	for i, p := range pos {
		if i == 0 {
			lo, hi = p, p
		}
		lo, hi = lo.Min(p), hi.Max(p)
	}
	s := &Shape{Cell: cell}
	pad := 3 * cell
	s.Min = lo.Sub(geom.V3(pad, pad, pad))
	size := hi.Sub(lo).Add(geom.V3(2*pad, 2*pad, 2*pad))
	s.NX = int(math.Ceil(size.X/cell)) + 1
	s.NY = int(math.Ceil(size.Y/cell)) + 1
	s.NZ = int(math.Ceil(size.Z/cell)) + 1
	s.Dist = make([]float32, s.NX*s.NY*s.NZ)
	s.field(pos, tris)
	s.points(pos, tris, spacing)
	return s
}

func (s *Shape) idx(x, y, z int) int { return (z*s.NY+y)*s.NX + x }

func (s *Shape) at(x, y, z int) geom.Vec3 {
	return s.Min.Add(geom.V3(float64(x), float64(y), float64(z)).Scale(s.Cell))
}

const band = 2.5 // cells either side of the skin where distances are exact

// field fills the distances: exact near the skin, the sign by counting
// the skin's crossings along each grid column.
func (s *Shape) field(pos []geom.Vec3, tris [][3]int) {
	far := float32(math.Inf(1))
	for i := range s.Dist {
		s.Dist[i] = far
	}
	reach := band * s.Cell
	for _, t := range tris {
		a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
		lo := a.Min(b).Min(c).Sub(geom.V3(reach, reach, reach))
		hi := a.Max(b).Max(c).Add(geom.V3(reach, reach, reach))
		x0, y0, z0 := s.cellOf(lo, math.Ceil)
		x1, y1, z1 := s.cellOf(hi, math.Floor)
		for z := z0; z <= z1; z++ {
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					d := float32(closestOnTri(s.at(x, y, z), a, b, c).Dist(s.at(x, y, z)))
					if i := s.idx(x, y, z); d < s.Dist[i] {
						s.Dist[i] = d
					}
				}
			}
		}
	}
	// signs: a column along Z through each (x, y), nudged off the grid so
	// it misses the mesh's edges and corners
	cols := make([][]int, s.NX*s.NY)
	for ti, t := range tris {
		a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
		lo, hi := a.Min(b).Min(c), a.Max(b).Max(c)
		// a column or two either way: one on a vertex's x or y, nudged
		// into the triangle, mustn't be left out of its list by rounding
		x0, y0, _ := s.cellOf(lo, math.Floor)
		x1, y1, _ := s.cellOf(hi, math.Ceil)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				cols[y*s.NX+x] = append(cols[y*s.NX+x], ti)
			}
		}
	}
	nudge := s.Cell * 1.2345e-4
	var zs []float64
	for y := 0; y < s.NY; y++ {
		for x := 0; x < s.NX; x++ {
			p := s.at(x, y, 0)
			px, py := p.X+nudge, p.Y+nudge*0.7071
			zs = zs[:0]
			for _, ti := range cols[y*s.NX+x] {
				t := tris[ti]
				if z, ok := columnHit(px, py, pos[t[0]], pos[t[1]], pos[t[2]]); ok {
					zs = append(zs, z)
				}
			}
			sort.Float64s(zs)
			k := 0
			for z := 0; z < s.NZ; z++ {
				cz := s.Min.Z + float64(z)*s.Cell
				for k < len(zs) && zs[k] < cz {
					k++
				}
				i := s.idx(x, y, z)
				d := s.Dist[i]
				if math.IsInf(float64(d), 1) {
					d = float32(reach + s.Cell)
				}
				if k%2 == 1 {
					d = -d
				}
				s.Dist[i] = d
			}
		}
	}
}

// cellOf is the grid cell of p (rounded by round), clamped to the grid.
func (s *Shape) cellOf(p geom.Vec3, round func(float64) float64) (int, int, int) {
	c := func(v, o float64, n int) int {
		i := int(round((v - o) / s.Cell))
		return max(0, min(n-1, i))
	}
	return c(p.X, s.Min.X, s.NX), c(p.Y, s.Min.Y, s.NY), c(p.Z, s.Min.Z, s.NZ)
}

// columnHit is where the vertical line through (x, y) crosses triangle abc.
func columnHit(x, y float64, a, b, c geom.Vec3) (float64, bool) {
	d := (b.X-a.X)*(c.Y-a.Y) - (c.X-a.X)*(b.Y-a.Y)
	if math.Abs(d) < 1e-300 {
		return 0, false
	}
	u := ((x-a.X)*(c.Y-a.Y) - (c.X-a.X)*(y-a.Y)) / d
	v := ((b.X-a.X)*(y-a.Y) - (x-a.X)*(b.Y-a.Y)) / d
	if u < 0 || v < 0 || u+v > 1 {
		return 0, false
	}
	return a.Z + u*(b.Z-a.Z) + v*(c.Z-a.Z), true
}

// closestOnTri is the point of triangle abc nearest p (Ericson).
func closestOnTri(p, a, b, c geom.Vec3) geom.Vec3 {
	ab, ac, ap := b.Sub(a), c.Sub(a), p.Sub(a)
	d1, d2 := ab.Dot(ap), ac.Dot(ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := p.Sub(b)
	d3, d4 := ab.Dot(bp), ac.Dot(bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		return a.Add(ab.Scale(d1 / (d1 - d3)))
	}
	cp := p.Sub(c)
	d5, d6 := ab.Dot(cp), ac.Dot(cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		return a.Add(ac.Scale(d2 / (d2 - d6)))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return b.Add(c.Sub(b).Scale((d4 - d3) / ((d4 - d3) + (d5 - d6))))
	}
	den := 1 / (va + vb + vc)
	return a.Add(ab.Scale(vb * den)).Add(ac.Scale(vc * den))
}

// points spreads skin points about spacing apart: the mesh's corners and
// points over its triangles, one kept in each cell.
func (s *Shape) points(pos []geom.Vec3, tris [][3]int, spacing float64) {
	seen := map[[3]int]bool{}
	add := func(p geom.Vec3) {
		k := [3]int{int(math.Floor(p.X / spacing)), int(math.Floor(p.Y / spacing)), int(math.Floor(p.Z / spacing))}
		if seen[k] {
			return
		}
		seen[k] = true
		if len(s.Points) == 0 {
			s.Lo, s.Hi = p, p
		}
		s.Points = append(s.Points, p)
		s.Lo, s.Hi = s.Lo.Min(p), s.Hi.Max(p)
	}
	for _, p := range pos {
		add(p)
	}
	for _, t := range tris {
		a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
		l := math.Max(a.Dist(b), math.Max(b.Dist(c), c.Dist(a)))
		k := int(math.Ceil(l / spacing))
		for i := 0; i <= k; i++ {
			for j := 0; i+j <= k; j++ {
				u, v := float64(i)/float64(max(k, 1)), float64(j)/float64(max(k, 1))
				add(a.Add(b.Sub(a).Scale(u)).Add(c.Sub(a).Scale(v)))
			}
		}
	}
}

// Sample is the signed distance at p (start frame): interpolated in the
// grid, and outside it by the distance to the grid's box.
func (s *Shape) Sample(p geom.Vec3) float64 {
	f := p.Sub(s.Min).Scale(1 / s.Cell)
	maxX, maxY, maxZ := float64(s.NX-1), float64(s.NY-1), float64(s.NZ-1)
	if f.X < 0 || f.Y < 0 || f.Z < 0 || f.X > maxX || f.Y > maxY || f.Z > maxZ {
		c := geom.V3(math.Max(0, math.Min(maxX, f.X)), math.Max(0, math.Min(maxY, f.Y)), math.Max(0, math.Min(maxZ, f.Z)))
		return c.Sub(f).Len()*s.Cell + band*s.Cell
	}
	x0, y0, z0 := int(f.X), int(f.Y), int(f.Z)
	x0, y0, z0 = min(x0, s.NX-2), min(y0, s.NY-2), min(z0, s.NZ-2)
	tx, ty, tz := f.X-float64(x0), f.Y-float64(y0), f.Z-float64(z0)
	d := func(x, y, z int) float64 { return float64(s.Dist[s.idx(x0+x, y0+y, z0+z)]) }
	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }
	c00 := lerp(d(0, 0, 0), d(1, 0, 0), tx)
	c10 := lerp(d(0, 1, 0), d(1, 1, 0), tx)
	c01 := lerp(d(0, 0, 1), d(1, 0, 1), tx)
	c11 := lerp(d(0, 1, 1), d(1, 1, 1), tx)
	return lerp(lerp(c00, c10, ty), lerp(c01, c11, ty), tz)
}

// Normal is the field's gradient at p (start frame), out of the solid.
func (s *Shape) Normal(p geom.Vec3) geom.Vec3 {
	h := s.Cell / 2
	g := geom.V3(
		s.Sample(p.Add(geom.V3(h, 0, 0)))-s.Sample(p.Sub(geom.V3(h, 0, 0))),
		s.Sample(p.Add(geom.V3(0, h, 0)))-s.Sample(p.Sub(geom.V3(0, h, 0))),
		s.Sample(p.Add(geom.V3(0, 0, h)))-s.Sample(p.Sub(geom.V3(0, 0, h))),
	)
	if g.Len() < 1e-12 {
		return geom.ZAxis
	}
	return g.Norm()
}

// contact is a point where two bodies (b −1: the floor) touch.
type contact struct {
	a, b  int
	p, n  geom.Vec3 // world; n out of b, toward a
	depth float64   // > 0: overlapping
	mu    float64
	row   int     // its normal row
	push  float64 // the force along n it took (N)
}

// Touch is a contact of the last step.
type Touch struct {
	A, B          int       // bodies (B −1: the floor)
	Point, Normal geom.Vec3 // world; Normal out of B
	Depth         float64   // m of overlap (< 0: a hair apart)
	Push          float64   // N
}

// Touches are the last step's contacts.
func (m *Model) Touches() []Touch {
	out := make([]Touch, len(m.lastContacts))
	for i, c := range m.lastContacts {
		out[i] = Touch{A: c.a, B: c.b, Point: c.p, Normal: c.n, Depth: c.depth, Push: c.push}
	}
	return out
}

const (
	contactMargin = 0.0005  // m: points this close are contacts (speculative)
	contactSlop   = 0.00005 // m of overlap left alone
	contactBeta   = 0.2
	maxContacts   = 12 // a pair keeps this many, spread out
)

// Collides says whether two bodies make contacts; by default a joint's two
// bodies don't (they are fitted together), and two fixed ones never do.
func (m *Model) collides(a, b int) bool {
	A, B := m.Bodies[a], m.Bodies[b]
	if A.Fixed && B.Fixed {
		return false
	}
	// by their fields, or by their teeth
	if (A.Collision == nil || B.Collision == nil) && (len(A.Teeth) == 0 || len(B.Teeth) == 0) {
		return false
	}
	for _, j := range m.Joints {
		if (j.Parent == a && j.Child == b) || (j.Parent == b && j.Child == a) {
			return false
		}
	}
	for _, p := range m.NoContact {
		if (p[0] == a && p[1] == b) || (p[0] == b && p[1] == a) {
			return false
		}
	}
	return true
}

// contacts finds this step's contacts.
func (m *Model) contacts() []contact {
	var out []contact
	floorMu := m.FloorFriction
	if floorMu == 0 {
		floorMu = defaultMuF
	}
	wheels := map[int]bool{}
	for _, j := range m.Joints {
		if j.Wheel != nil {
			wheels[j.Child] = true
		}
	}
	bmu := func(b *Body) float64 {
		if b.Friction > 0 {
			return b.Friction
		}
		return defaultMu
	}
	for ai, a := range m.Bodies {
		if a.Collision == nil || a.Fixed {
			continue
		}
		// the floor
		if m.HasFloor && !wheels[ai] {
			if lo := m.worldLowZ(a); lo < m.FloorZ+contactMargin {
				var cs []contact
				for _, p := range a.Collision.Points {
					w := a.X.Pt(p)
					if d := m.FloorZ - w.Z; d > -contactMargin {
						cs = append(cs, contact{a: ai, b: -1, p: w, n: geom.ZAxis, depth: d, mu: math.Sqrt(bmu(a) * floorMu)})
					}
				}
				out = append(out, spread(cs)...)
			}
		}
	}
	for ai := range m.Bodies {
		for bi := ai + 1; bi < len(m.Bodies); bi++ {
			if !m.collides(ai, bi) {
				continue
			}
			A, B := m.Bodies[ai], m.Bodies[bi]
			// meshing teeth touch by their flanks; the fields leave them be
			tcs, meshing := m.toothContacts(ai, bi)
			out = append(out, tcs...)
			if A.Collision == nil || B.Collision == nil || !overlap(m.worldBox(A), m.worldBox(B), contactMargin) {
				continue
			}
			mu := math.Sqrt(bmu(A) * bmu(B))
			var cs []contact
			cs = pointsInto(cs, A, B, ai, bi, mu, meshing)
			cs = pointsInto(cs, B, A, bi, ai, mu, meshing)
			out = append(out, spread(cs)...)
		}
	}
	return out
}

// pointsInto: A's points that are in (or within the margin of) B (with
// skipTeeth, not those in A's own teeth).
func pointsInto(cs []contact, A, B *Body, ai, bi int, mu float64, skipTeeth bool) []contact {
	inv := B.X.Inverse()
	bs := B.Collision
	lo, hi := bs.Min, bs.Min.Add(geom.V3(float64(bs.NX-1), float64(bs.NY-1), float64(bs.NZ-1)).Scale(bs.Cell))
	for _, p := range A.Collision.Points {
		if skipTeeth && A.inTeeth(p) {
			continue
		}
		w := A.X.Pt(p)
		l := inv.Pt(w)
		if l.X < lo.X || l.Y < lo.Y || l.Z < lo.Z || l.X > hi.X || l.Y > hi.Y || l.Z > hi.Z {
			continue
		}
		d := bs.Sample(l)
		if d > contactMargin {
			continue
		}
		n := B.X.Dir(bs.Normal(l)).Norm()
		cs = append(cs, contact{a: ai, b: bi, p: w, n: n, depth: -d, mu: mu})
	}
	return cs
}

// spread keeps the deepest contacts of a pair, spread out over it.
func spread(cs []contact) []contact {
	if len(cs) <= maxContacts {
		return cs
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].depth > cs[j].depth })
	keep := []contact{cs[0]}
	for len(keep) < maxContacts {
		best, bd := -1, -1.0
		for i, c := range cs {
			d := math.Inf(1)
			for _, k := range keep {
				d = math.Min(d, c.p.Dist(k.p))
			}
			// far from those kept, deep counts a little
			if s := d + 0.1*c.depth; s > bd && d > 0 {
				best, bd = i, s
			}
		}
		if best < 0 {
			break
		}
		keep = append(keep, cs[best])
	}
	return keep
}

// worldBox is the body's points' bounds now.
func (m *Model) worldBox(b *Body) [2]geom.Vec3 {
	s := b.Collision
	var lo, hi geom.Vec3
	for i := 0; i < 8; i++ {
		c := geom.V3(pick(i&1, s.Lo.X, s.Hi.X), pick(i&2, s.Lo.Y, s.Hi.Y), pick(i&4, s.Lo.Z, s.Hi.Z))
		w := b.X.Pt(c)
		if i == 0 {
			lo, hi = w, w
		}
		lo, hi = lo.Min(w), hi.Max(w)
	}
	return [2]geom.Vec3{lo, hi}
}

func (m *Model) worldLowZ(b *Body) float64 { return m.worldBox(b)[0].Z }

func pick(bit int, a, b float64) float64 {
	if bit != 0 {
		return b
	}
	return a
}

func overlap(a, b [2]geom.Vec3, m float64) bool {
	return a[0].X <= b[1].X+m && b[0].X <= a[1].X+m &&
		a[0].Y <= b[1].Y+m && b[0].Y <= a[1].Y+m &&
		a[0].Z <= b[1].Z+m && b[0].Z <= a[1].Z+m
}

// contactRows turns the step's contacts (and wheels) into rows: a normal
// row that only pushes, two friction rows bounded by it.
func (m *Model) contactRows(dt float64, qd []float64) {
	cs := append(m.contacts(), m.wheelContacts()...)
	m.lastContacts = cs
	n := m.n
	if len(m.ws.cols) != n {
		m.ws.cols = make([]geom.Vec3, n)
	}
	ja, jb := m.ws.cols, make([]geom.Vec3, n)
	j := make([]float64, n)
	h := dt / 2 // the coordinates stand half way through the step
	for ci := range cs {
		c := &cs[ci]
		m.Bodies[c.a].pointJacobian(c.p, ja)
		if c.b >= 0 && !m.Bodies[c.b].Fixed {
			m.Bodies[c.b].pointJacobian(c.p, jb)
		} else {
			for k := range jb {
				jb[k] = geom.Vec3{}
			}
		}
		dir := func(d geom.Vec3) []float64 {
			for k := range j {
				j[k] = ja[k].Sub(jb[k]).Dot(d)
			}
			return j
		}
		var target float64
		switch {
		case c.depth > contactSlop:
			target = math.Min(contactBeta*(c.depth-contactSlop)/h, 0.5)
		case c.depth < 0:
			target = c.depth / h // closing on it, not past it
		}
		ni := m.addRow(dir(c.n), target, 0, math.Inf(1), nil)
		c.row = ni
		t1 := c.n.AnyPerp().Norm()
		t2 := c.n.Cross(t1)
		for _, t := range []geom.Vec3{t1, t2} {
			fi := m.addRow(dir(t), 0, 0, 0, nil)
			m.ws.rows[fi].normal, m.ws.rows[fi].mu = ni, c.mu
		}
	}
}
