package brep

import (
	"fmt"
	"math"
	"sort"

	"forma/geom"
)

// BoolOp is a boolean operation.
type BoolOp int

const (
	Union BoolOp = iota
	Subtract
	Intersect
)

func (o BoolOp) String() string { return [...]string{"union", "subtract", "intersect"}[o] }

// Boolean combines two solids (a − b for Subtract).
//
// Faces keep their analytic surfaces. Where two faces' surfaces cross, the
// intersection curve is found by contouring one surface's signed distance
// over the other's parameter grid, its points pulled onto both surfaces, and
// kept as a polyline edge; where an edge of one body lies on a face of the
// other (a boss standing on a plate, a pocket starting at a face) that edge is
// imprinted on the face. Every face is split along what crosses it in its
// own parameter space, each piece is classed as inside, outside or on the
// other body by a winding number just either side of it, and the pieces the
// operation keeps are sewn into a new body. Edges are shared by where they
// came from (a piece of an original edge, a piece of an intersection curve),
// not by matching geometry.
func Boolean(a, b *Body, op BoolOp) (*Body, error) {
	r, err := boolean(a, b, op, 1)
	if err == nil || err == ErrEmpty {
		return r, err
	}
	// a feature about as small as the tolerances (an edge of one body
	// passing a hair from an edge or corner of the other: a rib by a
	// letter's corner) is neither clearly apart nor clearly one; tried again
	// at finer tolerances it is apart (never coarser: that could weld away
	// a real feature)
	for _, k := range []float64{0.5, 0.25, 0.1} {
		if r2, err2 := boolean(a, b, op, k); err2 == nil || err2 == ErrEmpty {
			return r2, err2
		}
	}
	return nil, err
}

// BooleanOnce is Boolean without the retries at finer tolerances: for a
// caller with a cheaper way out when it fails (a pattern's copies joined
// together, then one by one).
func BooleanOnce(a, b *Body, op BoolOp) (*Body, error) { return boolean(a, b, op, 1) }

// boolean is Boolean with its tolerances scaled by tk.
func boolean(a, b *Body, op BoolOp, tk float64) (*Body, error) {
	c := newBoolCtx(a, b, tk)
	if err := c.intersect(); err != nil {
		return nil, err
	}
	c.crossCuts()
	regions, err := c.splitFaces()
	if err != nil {
		return nil, err
	}
	c.aliasPieces()
	c.classify(regions)
	body, err := c.sew(regions, op, a.Name)
	if err != nil {
		return nil, err
	}
	return MergeFaces(body), nil
}

type bctx struct {
	a, b                    *Body
	scale, ctol, tolOn, eps float64
	weldExact, weldLoose    float64
	faces                   []*bface
	samples                 map[*Edge]*edgeSamples
	meshes                  [2]*Mesh
	wind                    [2]*windTree
	verts                   []wvert
	vgrid                   map[[3]int64][]int
	splits                  map[*Edge][]float64
	cuts                    []*bcut
	edgeOwner               map[*Edge]int // which body an edge is from
	pcache                  map[any][]*gpiece
	enum                    map[*Edge]int // edges numbered across both bodies
	overlap                 map[*Edge][]*Edge
	alias                   map[pkey]pieceAlias
}

type wvert struct {
	p    geom.Vec3
	prio int
}

// bface is a face being split: its boundary in a metric parameter space.
type bface struct {
	f        *Face
	body     int
	s        geom.Surface
	su, sv   float64
	pu, pv   float64 // periods (metric), 0 if none
	loops    [][]heUV
	segs     []bseg
	lo, hi   geom.Vec2
	box      geom.Box
	mpts     []geom.Vec3
	h        float64
	cuts     []*bcut
	imprints map[*Edge]bool
}

type bseg struct {
	a, b   geom.Vec2
	e      *Edge
	ta, tb float64
}

// bcut is a piece of an intersection curve lying in two faces.
type bcut struct {
	id     int
	pts    []geom.Vec3
	closed bool
	cum    []float64
	splits []float64
	faces  [2]*bface

	exact     geom.Curve // its closed form (bool_exact.go)
	exactDone bool
}

type bevent struct {
	e *Edge
	t float64
	p geom.Vec3
}

func newBoolCtx(a, b *Body, tk float64) *bctx {
	var box geom.Box
	box.Union(a.Bounds())
	box.Union(b.Bounds())
	c := &bctx{a: a, b: b, scale: math.Max(box.Diagonal(), 1e-3)}
	c.ctol = math.Max(c.scale*5e-5, 1e-5) * tk
	c.tolOn = 1e-7 * math.Max(1, c.scale)
	c.weldExact = 1e-6 * math.Max(1, c.scale)
	c.weldLoose = c.ctol * 3
	c.eps = math.Max(c.ctol*6, 1e-5)
	c.vgrid = map[[3]int64][]int{}
	c.splits = map[*Edge][]float64{}
	c.edgeOwner = map[*Edge]int{}
	c.enum = map[*Edge]int{}
	opt := MeshOptions{ChordTol: c.ctol, MaxEdge: c.scale / 8}
	c.samples = map[*Edge]*edgeSamples{}
	for bi, body := range []*Body{a, b} {
		for _, e := range body.Edges() {
			c.samples[e] = sampleEdge(e, opt)
			c.edgeOwner[e] = bi
			c.enum[e] = len(c.enum) + 1
		}
		// a coarser mesh is enough for face boxes and the winding numbers
		c.meshes[bi] = Tessellate(body, MeshOptions{ChordTol: c.ctol * 2, MaxEdge: c.scale / 8})
		c.wind[bi] = newWindTree(c.meshes[bi])
	}
	for bi, body := range []*Body{a, b} {
		m := c.meshes[bi]
		fbox := map[int]*geom.Box{}
		fpts := map[int][]geom.Vec3{}
		for ti, t := range m.Tris {
			id := m.TriFace[ti]
			bx := fbox[id]
			if bx == nil {
				bx = &geom.Box{}
				fbox[id] = bx
			}
			for _, k := range t {
				bx.Add(m.Pos[k])
			}
			if len(fpts[id]) < 48 || ti%7 == 0 && len(fpts[id]) < 160 {
				fpts[id] = append(fpts[id], m.Pos[t[0]])
			}
		}
		for _, f := range body.Faces() {
			bf := c.newFace(f, bi, opt)
			if bx := fbox[f.ID]; bx != nil {
				bf.box = *bx
			}
			bf.mpts = fpts[f.ID]
			c.faces = append(c.faces, bf)
		}
	}
	return c
}

func sampleEdge(e *Edge, opt MeshOptions) *edgeSamples {
	ts := geom.SampleParams(e.Curve, e.T0, e.T1, opt.ChordTol, opt.MaxEdge)
	s := &edgeSamples{ts: ts}
	for i, t := range ts {
		p := e.Curve.Eval(t)
		if i == 0 {
			p = e.Verts[0].P
		} else if i == len(ts)-1 {
			p = e.Verts[1].P
		}
		s.pts = append(s.pts, p)
	}
	return s
}

func (c *bctx) newFace(f *Face, body int, opt MeshOptions) *bface {
	s := f.Surf
	su, sv := s.Metric()
	bf := &bface{f: f, body: body, s: s, su: su, sv: sv, pu: s.PeriodU() * su, pv: s.PeriodV() * sv, imprints: map[*Edge]bool{}}
	bf.lo = geom.Vec2{X: math.Inf(1), Y: math.Inf(1)}
	bf.hi = geom.Vec2{X: math.Inf(-1), Y: math.Inf(-1)}
	for _, l := range f.Loops {
		for _, run := range loopRuns(l, s.PeriodU() == 0 && s.PeriodV() == 0) {
			hs := unwrapLoop(run, s, c.samples, s.PeriodU(), s.PeriodV(), f.Reversed)
			for i := range hs {
				for k := range hs[i].uv {
					hs[i].uv[k] = geom.Vec2{X: hs[i].uv[k].X * su, Y: hs[i].uv[k].Y * sv}
					q := hs[i].uv[k]
					bf.lo = geom.Vec2{X: math.Min(bf.lo.X, q.X), Y: math.Min(bf.lo.Y, q.Y)}
					bf.hi = geom.Vec2{X: math.Max(bf.hi.X, q.X), Y: math.Max(bf.hi.Y, q.Y)}
				}
				for k := 0; k+1 < len(hs[i].uv); k++ {
					bf.segs = append(bf.segs, bseg{a: hs[i].uv[k], b: hs[i].uv[k+1], e: hs[i].h.Edge, ta: hs[i].ts[k], tb: hs[i].ts[k+1]})
				}
			}
			bf.loops = append(bf.loops, hs)
		}
	}
	// pole gaps close the polygon without an edge
	for _, l := range bf.loops {
		for i := range l {
			a := l[i].uv[len(l[i].uv)-1]
			b := l[(i+1)%len(l)].uv[0]
			if a.Dist(b) > 1e-9 {
				bf.segs = append(bf.segs, bseg{a: a, b: b})
			}
		}
	}
	bf.h = math.Max((bf.hi.X-bf.lo.X)+(bf.hi.Y-bf.lo.Y), 1e-3) / 24
	if r := minRadius(s); r > 0 {
		bf.h = math.Min(bf.h, r*geom.ArcStep(r, c.ctol))
	}
	return bf
}

func (f *bface) uvRaw(p geom.Vec3) geom.Vec2 {
	u, v := f.s.Project(p)
	return geom.Vec2{X: u * f.su, Y: v * f.sv}
}

func (f *bface) at(q geom.Vec2) geom.Vec3 { return f.s.Eval(q.X/f.su, q.Y/f.sv) }

// inside: even-odd over the face's boundary.
func (f *bface) inside(q geom.Vec2) bool {
	in := false
	for _, s := range f.segs {
		a, b := s.a, s.b
		if (a.Y > q.Y) != (b.Y > q.Y) {
			if x := a.X + (q.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y); x > q.X {
				in = !in
			}
		}
	}
	return in
}

// offEdges splits an open polyline where it runs along the face's boundary
// in line with a straight edge already there (only rounding apart: a second
// slot's side in line with the first's, met end on): those stretches are
// the edges, not cuts. Nil if there are none.
func (f *bface) offEdges(pts []geom.Vec3) [][]geom.Vec3 {
	tol := f.lineTol()
	type span struct{ s0, s1 float64 }
	a, _ := f.place(f.uvRaw(pts[0]))
	var runs [][]geom.Vec3
	run := []geom.Vec3{pts[0]}
	found := false
	for i := 1; i < len(pts); i++ {
		b := f.wrapNear(f.uvRaw(pts[i]), a)
		d := b.Sub(a)
		dl := d.Len()
		var sp []span
		for _, sg := range f.segs {
			if dl <= tol || sg.e == nil || isSeam(sg.e) {
				continue
			}
			if _, ok := sg.e.Curve.(geom.Line); !ok {
				continue
			}
			if math.Abs(d.Cross(sg.a.Sub(a)))/dl > tol || math.Abs(d.Cross(sg.b.Sub(a)))/dl > tol {
				continue
			}
			s0, s1 := sg.a.Sub(a).Dot(d)/(dl*dl), sg.b.Sub(a).Dot(d)/(dl*dl)
			if s0 > s1 {
				s0, s1 = s1, s0
			}
			if s0*dl <= tol {
				s0 = 0
			}
			if (1-s1)*dl <= tol {
				s1 = 1
			}
			if s0, s1 = math.Max(s0, 0), math.Min(s1, 1); (s1-s0)*dl > 100*tol {
				sp = append(sp, span{s0, s1})
			}
		}
		sort.Slice(sp, func(i, j int) bool { return sp[i].s0 < sp[j].s0 })
		var merged []span
		for _, x := range sp {
			if m := len(merged) - 1; m >= 0 && (x.s0-merged[m].s1)*dl <= tol {
				merged[m].s1 = math.Max(merged[m].s1, x.s1)
				continue
			}
			merged = append(merged, x)
		}
		for _, x := range merged {
			found = true
			if x.s0 > 0 && run != nil {
				run = append(run, pts[i-1].Lerp(pts[i], x.s0))
			}
			if len(run) >= 2 {
				runs = append(runs, run)
			}
			run = nil
			if x.s1 < 1 {
				run = []geom.Vec3{pts[i-1].Lerp(pts[i], x.s1)}
			}
		}
		if run == nil {
			run = []geom.Vec3{pts[i]}
		} else {
			run = append(run, pts[i])
		}
		a = b
	}
	if len(run) >= 2 {
		runs = append(runs, run)
	}
	if !found {
		return nil
	}
	return runs
}

// lineTol is how near the face's boundary, in its parameters, a point lies
// on it: rounding only.
func (f *bface) lineTol() float64 {
	return 1e-9 * math.Max(f.hi.X-f.lo.X+f.hi.Y-f.lo.Y, 1e-9)
}

// shifts tries a point's periodic copies; the first inside, else the nearest
// to the face's middle.
func (f *bface) place(q geom.Vec2) (geom.Vec2, bool) {
	ks := []float64{0, 1, -1, 2, -2}
	for _, ku := range ks {
		if ku != 0 && f.pu == 0 {
			continue
		}
		for _, kv := range ks {
			if kv != 0 && f.pv == 0 {
				continue
			}
			c := geom.Vec2{X: q.X + ku*f.pu, Y: q.Y + kv*f.pv}
			if f.inside(c) {
				return c, true
			}
		}
	}
	mid := f.lo.Lerp(f.hi, 0.5)
	if f.pu > 0 {
		q.X += math.Round((mid.X-q.X)/f.pu) * f.pu
	}
	if f.pv > 0 {
		q.Y += math.Round((mid.Y-q.Y)/f.pv) * f.pv
	}
	return q, false
}

func (f *bface) wrapNear(q, ref geom.Vec2) geom.Vec2 {
	if f.pu > 0 {
		q.X += math.Round((ref.X-q.X)/f.pu) * f.pu
	}
	if f.pv > 0 {
		q.Y += math.Round((ref.Y-q.Y)/f.pv) * f.pv
	}
	return q
}

// weld finds or adds a vertex at p (tol: how far another may be).
func (c *bctx) weld(p geom.Vec3, prio int, tol float64) int {
	cell := c.weldLoose
	key := func(q geom.Vec3) [3]int64 {
		return [3]int64{int64(math.Floor(q.X / cell)), int64(math.Floor(q.Y / cell)), int64(math.Floor(q.Z / cell))}
	}
	k := key(p)
	best, bd := -1, math.Inf(1)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, i := range c.vgrid[[3]int64{k[0] + dx, k[1] + dy, k[2] + dz}] {
					t := tol
					if c.verts[i].prio < 2 {
						t = math.Max(tol, c.weldLoose)
					}
					if d := c.verts[i].p.Dist(p); d <= t && d < bd {
						best, bd = i, d
					}
				}
			}
		}
	}
	if best >= 0 {
		if prio > c.verts[best].prio {
			c.verts[best] = wvert{p, prio}
		}
		return best
	}
	c.verts = append(c.verts, wvert{p, prio})
	c.vgrid[k] = append(c.vgrid[k], len(c.verts)-1)
	return len(c.verts) - 1
}

func boxesOverlap(a, b geom.Box, m float64) bool {
	if a.Empty() || b.Empty() {
		return false
	}
	return a.Min.X <= b.Max.X+m && b.Min.X <= a.Max.X+m &&
		a.Min.Y <= b.Max.Y+m && b.Min.Y <= a.Max.Y+m &&
		a.Min.Z <= b.Max.Z+m && b.Min.Z <= a.Max.Z+m
}

// intersect finds every cut and imprint between the two bodies' faces.
func (c *bctx) intersect() error {
	var fa, fb []*bface
	for _, f := range c.faces {
		if f.body == 0 {
			fa = append(fa, f)
		} else {
			fb = append(fb, f)
		}
	}
	c.findOverlaps()
	imprinted := map[[2]any]bool{}
	imprint := func(e *Edge, f *bface) {
		k := [2]any{e, f}
		if imprinted[k] || c.coveredByFace(e, f.f) {
			return
		}
		imprinted[k] = true
		c.imprintEdge(e, f)
	}
	for _, x := range fa {
		for _, y := range fb {
			if !boxesOverlap(x.box, y.box, c.weldLoose) {
				continue
			}
			coinc := geom.Coincident(x.s, y.s, x.mpts, c.tolOn*10) && geom.Coincident(y.s, x.s, y.mpts, c.tolOn*10)
			if !coinc {
				if err := c.ssi(x, y); err != nil {
					return err
				}
			}
			for _, e := range faceEdges(y.f) {
				if c.edgeOn(e, x.s) {
					imprint(e, x)
				}
			}
			for _, e := range faceEdges(x.f) {
				if c.edgeOn(e, y.s) {
					imprint(e, y)
				}
			}
		}
	}
	return nil
}

func faceEdges(f *Face) []*Edge {
	seen := map[*Edge]bool{}
	var out []*Edge
	for _, l := range f.Loops {
		for _, h := range l.HalfEdges() {
			if !seen[h.Edge] {
				seen[h.Edge] = true
				out = append(out, h.Edge)
			}
		}
	}
	return out
}

// edgeOn: every sample of e lies on surface s.
func (c *bctx) edgeOn(e *Edge, s geom.Surface) bool {
	for _, p := range c.samples[e].pts {
		if math.Abs(geom.SignedDist(s, p)) > c.tolOn*100 {
			return false
		}
	}
	return true
}

// ssi finds the intersection curves of two faces.
func (c *bctx) ssi(x, y *bface) error {
	if done, err := c.ssiCoaxial(x, y); done {
		return err
	}
	// contour on a plane when there is one (its grid is the most even)
	D, O := x, y
	if _, ok := y.s.(geom.Plane); ok {
		if _, ok2 := x.s.(geom.Plane); !ok2 {
			D, O = y, x
		}
	} else if _, ok := x.s.(geom.Plane); !ok {
		// two curved faces, one much smaller: the grid on it, so its cells
		// are fine enough for it (a letter's wall against a big drum)
		ext := func(f *bface) float64 { return (f.hi.X - f.lo.X) * (f.hi.Y - f.lo.Y) }
		if ext(y)*10 < ext(x) {
			D, O = y, x
		} else if ext(x)*10 < ext(y) {
			D, O = x, y
		}
	}
	h := math.Min(D.h, O.h)
	// steps finer than the narrower face is wide (a letter's short segment
	// makes a wall a hair wide): the curve's points must fall on it
	for _, f := range []*bface{D, O} {
		if w := math.Min(f.hi.X-f.lo.X, f.hi.Y-f.lo.Y) / 3; w < h {
			h = math.Max(w, 1e-4*math.Max(1, c.scale)/100)
		}
	}
	lo, hi := D.lo, D.hi
	if _, ok := D.s.(geom.Plane); ok {
		// only where the other face is
		var bx geom.Box
		for _, p := range []geom.Vec3{O.box.Min, O.box.Max,
			{X: O.box.Min.X, Y: O.box.Min.Y, Z: O.box.Max.Z}, {X: O.box.Min.X, Y: O.box.Max.Y, Z: O.box.Min.Z},
			{X: O.box.Max.X, Y: O.box.Min.Y, Z: O.box.Min.Z}, {X: O.box.Max.X, Y: O.box.Max.Y, Z: O.box.Min.Z},
			{X: O.box.Max.X, Y: O.box.Min.Y, Z: O.box.Max.Z}, {X: O.box.Min.X, Y: O.box.Max.Y, Z: O.box.Max.Z}} {
			q := D.uvRaw(p)
			bx.Add(geom.Vec3{X: q.X, Y: q.Y})
		}
		lo.X, lo.Y = math.Max(lo.X, bx.Min.X), math.Max(lo.Y, bx.Min.Y)
		hi.X, hi.Y = math.Min(hi.X, bx.Max.X), math.Min(hi.Y, bx.Max.Y)
		if lo.X > hi.X+h || lo.Y > hi.Y+h {
			return nil
		}
	}
	lo = lo.Sub(geom.Vec2{X: 2 * h, Y: 2 * h})
	hi = hi.Add(geom.Vec2{X: 2 * h, Y: 2 * h})
	// at most 600 cells a side: widen the cells on big faces
	if w := math.Max(hi.X-lo.X, hi.Y-lo.Y); w/h > 600 {
		h = w / 600
	}
	nx := int(math.Ceil((hi.X - lo.X) / h))
	ny := int(math.Ceil((hi.Y - lo.Y) / h))
	if nx < 2 {
		nx = 2
	}
	if ny < 2 {
		ny = 2
	}
	var lines [][]geom.Vec2
	if planes := splitPlanes(D.s, O.s); planes != nil {
		// two cylinders of one radius whose axes cross meet in two plane
		// curves that cross each other: contour each plane on its own
		for _, pl := range planes {
			pl := pl
			g := func(u, v float64) float64 { return geom.SignedDist(pl, D.at(geom.Vec2{X: u, Y: v})) }
			lines = append(lines, contour(g, lo.X, lo.Y, h, nx, ny)...)
		}
	} else {
		g := func(u, v float64) float64 { return geom.SignedDist(O.s, D.at(geom.Vec2{X: u, Y: v})) }
		lines = contour(g, lo.X, lo.Y, h, nx, ny)
	}
	both := isPlane(D.s) && isPlane(O.s)
	for _, l := range lines {
		closed := len(l) > 2 && l[0].Dist(l[len(l)-1]) < 1e-12
		// only points that do lie on both surfaces: a jump in a surface's
		// distance (where it isn't smooth) changes its sign without a zero,
		// and the contour follows it all the same
		var runs [][]geom.Vec3
		var run []geom.Vec3
		bad, firstOK := false, true
		for i, q := range l {
			p, _ := geom.OntoBoth(D.s, O.s, D.at(q), c.tolOn*0.01)
			if math.Abs(geom.SignedDist(D.s, p)) > c.ctol || math.Abs(geom.SignedDist(O.s, p)) > c.ctol {
				bad = true
				if i == 0 {
					firstOK = false
				}
				if len(run) > 1 {
					runs = append(runs, run)
				}
				run = nil
				continue
			}
			run = append(run, p)
		}
		if len(run) > 1 {
			runs = append(runs, run)
		}
		if bad {
			if closed && firstOK && len(run) > 1 && len(runs) > 1 {
				// the run through the closing point (it ends the contour and
				// starts it again): one
				last := runs[len(runs)-1]
				runs = append([][]geom.Vec3{append(last, runs[0][1:]...)}, runs[1:len(runs)-1]...)
			}
			closed = false
		}
		for _, pts := range runs {
			if closed {
				pts[len(pts)-1] = pts[0]
			}
			pts = simplify(pts, closed, c.tolOn, both, c.ctol*0.05)
			if len(pts) < 2 {
				continue
			}
			c.addCut(D, O, pts, closed, both)
		}
	}
	return nil
}

// addCut trims an intersection curve of faces D and O to both faces and keeps
// the pieces that are new edges.
func (c *bctx) addCut(D, O *bface, pts []geom.Vec3, closed, both bool) {
	for _, p1 := range c.clip(D, pts, closed, O.s, nil) {
		for _, p2 := range c.clip(O, p1.pts, p1.closed, D.s, nil) {
			if p2.start == nil && !p2.closed && p2.pts[0].Dist(p1.pts[0]) < 1e-12 {
				p2.start = p1.start
			}
			if p2.end == nil && !p2.closed && p2.pts[len(p2.pts)-1].Dist(p1.pts[len(p1.pts)-1]) < 1e-12 {
				p2.end = p1.end
			}
			if !p2.closed && (p2.start == nil || p2.end == nil) {
				continue // ran off the grid: no real curve
			}
			if len(p2.pts) < 2 {
				continue
			}
			if c.alongEdge(p2.pts, D.f, O.f) {
				continue // an existing edge (imprinted instead)
			}
			// a scrap of contour is dropped, but not a short cut from one
			// edge of a face to another (a letter's short segment)
			if polyLen(p2.pts) < c.weldLoose*2 && !p2.closed &&
				!(p2.start.e != nil && p2.end.e != nil && p2.start.e != p2.end.e && p2.start.p.Dist(p2.end.p) > c.weldExact*4) {
				continue
			}
			c.addEvent(p2.start)
			c.addEvent(p2.end)
			// an end on edges of both faces at once (two edges crossing
			// there): split both
			if p1.start != nil && p2.start != nil && p2.start != p1.start && p1.start.e != p2.start.e && p1.start.p.Dist(p2.start.p) < 1e-9*math.Max(1, c.scale) && !isEnd([]geom.Vec3{p1.start.e.Verts[0].P, p1.start.e.Verts[1].P}, p1.start.p, c.weldLoose) {
				c.addEvent(p1.start)
			}
			if p1.end != nil && p2.end != nil && p2.end != p1.end && p1.end.e != p2.end.e && p1.end.p.Dist(p2.end.p) < 1e-9*math.Max(1, c.scale) && !isEnd([]geom.Vec3{p1.end.e.Verts[0].P, p1.end.e.Verts[1].P}, p1.end.p, c.weldLoose) {
				c.addEvent(p1.end)
			}
			if !both {
				p2.pts = c.densify(D.s, O.s, p2.pts)
			}
			cut := &bcut{id: len(c.cuts) + 1, pts: p2.pts, closed: p2.closed, faces: [2]*bface{D, O}}
			cut.cum = cumLen(cut.pts)
			c.cuts = append(c.cuts, cut)
			D.cuts = append(D.cuts, cut)
			O.cuts = append(O.cuts, cut)
		}
	}
}

func isPlane(s geom.Surface) bool { _, ok := s.(geom.Plane); return ok }

func polyLen(p []geom.Vec3) float64 {
	l := 0.0
	for i := 1; i < len(p); i++ {
		l += p[i].Dist(p[i-1])
	}
	return l
}

func cumLen(p []geom.Vec3) []float64 {
	c := make([]float64, len(p))
	for i := 1; i < len(p); i++ {
		c[i] = c[i-1] + p[i].Dist(p[i-1])
	}
	return c
}

// simplify drops points: on straight curves (two planes) all but the
// corners, else points closer than minStep.
func simplify(pts []geom.Vec3, closed bool, tol float64, straight bool, minStep float64) []geom.Vec3 {
	if straight && !closed {
		out := []geom.Vec3{pts[0]}
		for i := 1; i+1 < len(pts); i++ {
			a, b, p := out[len(out)-1], pts[i+1], pts[i]
			ab := b.Sub(a)
			if l := ab.Len(); l > 0 && ab.Cross(p.Sub(a)).Len()/l > tol*10 {
				out = append(out, p)
			}
		}
		return append(out, pts[len(pts)-1])
	}
	out := []geom.Vec3{pts[0]}
	for i := 1; i < len(pts)-1; i++ {
		if pts[i].Dist(out[len(out)-1]) >= minStep {
			out = append(out, pts[i])
		}
	}
	return append(out, pts[len(pts)-1])
}

// alongEdge: the polyline runs along an edge of either face.
func (c *bctx) alongEdge(pts []geom.Vec3, fs ...*Face) bool {
	probe := []geom.Vec3{pts[len(pts)/2]}
	if len(pts) == 2 {
		probe = []geom.Vec3{pts[0].Lerp(pts[1], 0.5)}
	}
	probe = append(probe, pts[0].Lerp(pts[1], 0.5))
	// a short cut also by its ends: one across a narrow face, from one edge
	// to the next, has its middle near both
	if polyLen(pts) < 4*c.weldLoose {
		probe = append(probe, pts[0], pts[len(pts)-1])
	}
	for _, f := range fs {
		for _, e := range faceEdges(f) {
			ok := true
			for _, q := range probe {
				// on its curve and within its range (an arc of a circle
				// is not the whole circle)
				if !c.onEdge(e, q) {
					ok = false
					break
				}
			}
			if ok {
				return true
			}
		}
	}
	return false
}

func (c *bctx) addEvent(ev *bevent) {
	if ev == nil || ev.e == nil {
		return
	}
	// a crossing a hair from an end of its edge is at that end: a surface
	// passing just by a corner where three edges meet crosses each of them
	// there, and points of its own on each, too close together for a cut to
	// join them, would leave the faces round the corner open
	for k, v := range ev.e.Verts {
		if v != nil && ev.p.Dist(v.P) < c.weldLoose && ev.e.Verts[0] != ev.e.Verts[1] {
			ev.p = v.P
			ev.t = [2]float64{ev.e.T0, ev.e.T1}[k]
			c.weld(ev.p, 2, c.weldExact)
			return // nothing to split at an end
		}
	}
	c.weld(ev.p, 2, c.weldExact)
	c.splits[ev.e] = append(c.splits[ev.e], ev.t)
}

type bpiece struct {
	pts        []geom.Vec3
	start, end *bevent
	closed     bool
}

// clip keeps the parts of a polyline inside face F, ending them where they
// cross F's boundary at exact points on its edges. A crossing is refined onto
// other (the surface the polyline also lies on) or, for an imprinted edge
// (along), onto that edge.
//
// An open intersection curve running along one of F's straight edges, in
// line with it (a second slot's side in line with the first's), is clipped
// as the runs either side of that stretch: the stretch is the edge, and
// taken as part of the curve it would make the curve seem to cross the
// boundary where it leaves the edge for the face, and so take the face's
// inside for its outside from there on.
func (c *bctx) clip(F *bface, pts []geom.Vec3, closed bool, other geom.Surface, along *Edge) []bpiece {
	if closed || along != nil || len(pts) < 2 {
		return c.clipRun(F, pts, closed, other, along)
	}
	runs := F.offEdges(pts)
	if runs == nil {
		return c.clipRun(F, pts, closed, other, along)
	}
	var out []bpiece
	for _, r := range runs {
		out = append(out, c.clipRun(F, r, false, other, nil)...)
	}
	return out
}

// clipRun is clip for a curve not split along the boundary.
func (c *bctx) clipRun(F *bface, pts []geom.Vec3, closed bool, other geom.Surface, along *Edge) []bpiece {
	n := len(pts)
	if closed && n > 3 && pts[0].Dist(pts[n-1]) < c.weldExact && c.onBoundary(F, pts[0]) {
		// a closed curve starting on the face's boundary (perhaps running
		// along an edge already there, a circle round a wall a cut has
		// already followed for a stretch): start it where it is clear of
		// the boundary instead, so which side it starts on is plain
		for k := 1; k+1 < n-1; k++ {
			if !c.onBoundary(F, pts[k]) && !c.onBoundary(F, pts[k+1]) {
				pts = append(append([]geom.Vec3{}, pts[k:n-1]...), pts[:k+1]...)
				break
			}
		}
	}
	uv := make([]geom.Vec2, n)
	uv[0], _ = F.place(F.uvRaw(pts[0]))
	in := F.inside(uv[0])
	var out []bpiece
	var cur *bpiece
	onB := false // started on the boundary: crossings right there are that start
	var touch *geom.Vec3
	// the last crossing taken, and the polyline point it fell on (if it did):
	// a point of the curve right on the boundary is crossed once, not again
	// at the start of the next segment
	var lastX *geom.Vec3
	lastAt := -1
	// starting on the boundary (an edge from a vertex on it): in if it
	// heads inside, with that point as its start
	// (on an extruded spline's face, carried on past its curve's ends, a
	// point near an end edge but plainly beyond it — a contour run on past
	// it — is outside: the crossing is found as any other; other faces'
	// curved edges are chords in the parameters, a point on the edge can
	// lie outside them)
	_, ext := F.s.(geom.Extruded)
	if n >= 2 && c.onBoundary(F, pts[0]) && (!ext || F.inside(uv[0]) || F.nearBoundaryTol(uv[0], c.weldExact*10)) {
		// which way it heads: judged at the first point clear of the
		// boundary (the first step can be too short to tell)
		q := F.wrapNear(F.uvRaw(pts[0].Lerp(pts[1], 0.5)), uv[0])
		prev := uv[0]
		for k := 1; k < n; k++ {
			qk := F.wrapNear(F.uvRaw(pts[k]), prev)
			prev = qk
			if !F.nearBoundary(qk, c) {
				q = F.wrapNear(F.uvRaw(pts[k-1].Lerp(pts[k], 0.5)), qk)
				if F.nearBoundary(q, c) {
					q = qk
				}
				break
			}
		}
		in = F.inside(q)
		if !in && (F.pu > 0 || F.pv > 0) {
			// starting on a seam: it may head into the face from the
			// seam's other copy
			if q2, ok := F.place(q); ok {
				uv[0] = uv[0].Add(q2.Sub(q))
				in = true
			}
		}
		if in {
			cur = &bpiece{pts: []geom.Vec3{pts[0]}, start: c.boundaryEvent(F, uv[0], pts[0])}
		}
		onB = true
	} else if in {
		cur = &bpiece{pts: []geom.Vec3{pts[0]}}
	}
	for i := 1; i < n; i++ {
		a := uv[i-1]
		if !in && i > 1 && (F.pu > 0 || F.pv > 0) && c.onBoundary(F, pts[i-1]) {
			// a point right on a seam (a closed curve's start, joined up):
			// the curve may go on into the face from the seam's other copy
			mid := F.wrapNear(F.uvRaw(pts[i-1].Lerp(pts[i], 0.5)), a)
			if !F.inside(mid) {
				if q, ok := F.place(mid); ok {
					a = a.Add(q.Sub(mid))
					uv[i-1] = a
					cur = &bpiece{pts: []geom.Vec3{pts[i-1]}, start: c.boundaryEvent(F, a, pts[i-1])}
					in = true
				}
			}
		}
		b := F.wrapNear(F.uvRaw(pts[i]), a)
		uv[i] = b
		xs := F.crossings(a, b)
		for xi, x := range xs {
			if onB && pts[i-1].Lerp(pts[i], x.s).Dist(pts[0]) < c.weldLoose {
				continue
			}
			if touch != nil && pts[i-1].Lerp(pts[i], x.s).Dist(*touch) < c.weldLoose {
				continue
			}
			if lastX != nil && lastAt == i-1 && pts[i-1].Lerp(pts[i], x.s).Dist(*lastX) < c.weldExact {
				continue
			}
			// at the segment's end, on the boundary: a touch if the curve
			// stays on the same side either way
			// (nearer the end than the start: on a segment shorter than
			// weldLoose a crossing at its start is a plain crossing)
			if xp := pts[i-1].Lerp(pts[i], x.s); i+1 < n && xp.Dist(pts[i]) < c.weldLoose && x.s > 0.5 {
				side := func(p, q geom.Vec3, f float64, ref geom.Vec2) bool {
					m := F.wrapNear(F.uvRaw(p.Lerp(q, f)), ref)
					return F.inside(m)
				}
				// the side before judged after any other crossing on this
				// segment (a narrow face can lie wholly within one)
				fb := 0.5
				if xi > 0 && pts[i-1].Lerp(pts[i], xs[xi-1].s).Dist(xp) > c.weldLoose {
					fb = (xs[xi-1].s + x.s) / 2
				}
				if side(pts[i-1], pts[i], fb, a) == side(pts[i], pts[i+1], 0.5, b) {
					p := pts[i]
					touch = &p
					continue
				}
			}
			if xp := pts[i-1].Lerp(pts[i], x.s); xp.Dist(pts[i]) < c.weldExact {
				lastX, lastAt = &xp, i
			}
			ev := c.refineCrossing(F, x, pts[i-1].Lerp(pts[i], x.s), other, along)
			if in {
				cur.pts = append(cur.pts, ev.p)
				cur.end = ev
				out = append(out, *cur)
				cur = nil
				in = false
			} else {
				cur = &bpiece{pts: []geom.Vec3{ev.p}, start: ev}
				in = true
			}
		}
		if !in {
			// crossed a seam onto the face's other copy?
			if q, ok := F.place(b); ok && q.Dist(b) > 1e-9 {
				last, found := crossing{}, false
				if len(xs) > 0 {
					last, found = xs[len(xs)-1], true
				} else if ys := F.crossings(a.Add(q.Sub(b)), q); len(ys) > 0 {
					// into a copy of the face a period on, across its
					// boundary there (a face spanning less than the period,
					// half a split cylinder, has no seam of its own to cross:
					// a curve coming round the axis enters it in its next copy)
					last, found = ys[len(ys)-1], true
				}
				if found {
					ev := c.refineCrossing(F, last, pts[i-1].Lerp(pts[i], last.s), other, along)
					cur = &bpiece{pts: []geom.Vec3{ev.p}, start: ev}
					in = true
					uv[i] = q
				}
			}
		}
		if in {
			// no point right on top of the last (a crossing just before it)
			if last := cur.pts[len(cur.pts)-1]; last.Dist(pts[i]) > c.ctol*0.05 {
				cur.pts = append(cur.pts, pts[i])
			}
		}
	}
	if cur != nil {
		// ending on the boundary without a crossing there (rounding)
		if last := cur.pts[len(cur.pts)-1]; cur.end == nil && n >= 2 && c.onBoundary(F, last) {
			q := F.wrapNear(F.uvRaw(last), uv[n-1])
			cur.end = c.boundaryEvent(F, q, last)
		}
		out = append(out, *cur)
	}
	// a curve touching the boundary leaves and comes back at one point:
	// one piece
	for k := 0; k+1 < len(out); k++ {
		a, b := out[k], out[k+1]
		if a.end != nil && b.start != nil && !isSeam(a.end.e) && !isSeam(b.start.e) && a.end.p.Dist(b.start.p) < c.weldLoose {
			m := bpiece{pts: append(append([]geom.Vec3{}, a.pts...), b.pts[1:]...), start: a.start, end: b.end}
			out = append(append(out[:k:k], m), out[k+2:]...)
			k--
		}
	}
	// nor right before a closing crossing
	for k := range out {
		p := out[k].pts
		if n := len(p); n > 2 && p[n-2].Dist(p[n-1]) < c.ctol*0.05 {
			out[k].pts = append(p[:n-2:n-2], p[n-1])
		}
	}
	if closed && len(out) > 0 {
		f, l := out[0], out[len(out)-1]
		switch {
		case len(out) == 1 && f.start == nil && f.end == nil:
			out[0].closed = true
		case f.start == nil && l.end == nil && len(out) > 1:
			// the run through the closing point: join its two halves
			merged := bpiece{pts: append(append([]geom.Vec3{}, l.pts...), f.pts[1:]...), start: l.start, end: f.end}
			out = append([]bpiece{merged}, out[1:len(out)-1]...)
		}
	}
	return out
}

type crossing struct {
	s   float64 // along the polyline segment
	seg bseg
	r   float64 // along the boundary segment
}

// crossings of segment a→b with the face boundary, in order along it.
//
// Where a→b goes through a corner of the boundary (a cut through a
// polygon's vertex), rounding can put the hit on both segments meeting
// there or on neither, so the curve would cross twice or not at all. Hits
// that close to a segment's end are gathered with the other segments' hits
// at that point, and the boundary is crossed there once if the points
// just before and after it are on opposite sides, else not at all (the
// curve only touches the corner).
func (f *bface) crossings(a, b geom.Vec2) []crossing {
	type hit struct {
		crossing
		ok bool // within the segment by the strict rule
	}
	var hs []hit
	d := b.Sub(a)
	const re = 1e-9 // how near a segment's end a hit may be to count as at it
	for _, s := range f.segs {
		e := s.b.Sub(s.a)
		den := d.Cross(e)
		if math.Abs(den) < 1e-18 {
			continue
		}
		w := s.a.Sub(a)
		t := w.Cross(e) / den
		r := w.Cross(d) / den
		if t > 0 && t <= 1 && r >= -re && r < 1+re {
			hs = append(hs, hit{crossing{s: t, seg: s, r: r}, r >= 0 && r < 1})
		}
	}
	sort.SliceStable(hs, func(i, j int) bool { return hs[i].s < hs[j].s })
	size := math.Max(f.hi.X-f.lo.X+f.hi.Y-f.lo.Y, 1e-9)
	dl := d.Len()
	at := func(s float64) geom.Vec2 { return a.Add(d.Scale(s)) }
	var xs []crossing
	for i := 0; i < len(hs); {
		// the hits at one point (a corner and its two segments)
		j := i + 1
		for j < len(hs) && at(hs[j].s).Dist(at(hs[i].s)) <= 1e-10*size {
			j++
		}
		g := hs[i:j]
		i = j
		corner := false
		for _, h := range g {
			if h.r < re || h.r > 1-re {
				corner = true
			}
		}
		if !corner || len(g) == 1 {
			// a plain crossing, or crossings on segments meeting nowhere
			// near their ends: kept as the strict rule takes them
			for _, h := range g {
				if h.ok {
					xs = append(xs, h.crossing)
				}
			}
			continue
		}
		// through a corner: crossed once or not at all
		s := g[0].s
		ds := 1e-7 * size / math.Max(dl, 1e-300)
		first := g[0].crossing
		for _, h := range g {
			if h.ok {
				first = h.crossing
				break
			}
		}
		if s-ds <= 0 || s+ds >= 1 {
			// at an end of a→b: one crossing (the polyline's next segment
			// tells a touch from a crossing, clip's touch test)
			xs = append(xs, first)
			continue
		}
		if f.inside(at(s-ds)) != f.inside(at(s+ds)) {
			xs = append(xs, first)
		}
	}
	return xs
}

// refineCrossing puts a boundary crossing exactly on the face's edge.
func (c *bctx) refineCrossing(F *bface, x crossing, guess geom.Vec3, other geom.Surface, along *Edge) *bevent {
	e := x.seg.e
	if e == nil { // a pole gap: no edge
		return &bevent{p: guess}
	}
	ta, tb := x.seg.ta, x.seg.tb
	t := ta + (tb-ta)*x.r
	if along != nil {
		// two curves: alternate projections
		p := e.Curve.Eval(t)
		for it := 0; it < 20; it++ {
			q := along.Curve.Eval(along.Curve.Project(p))
			t = clampT(e, e.Curve.Project(q))
			p = e.Curve.Eval(t)
		}
		return &bevent{e: e, t: t, p: p}
	}
	g := func(t float64) float64 { return geom.SignedDist(other, e.Curve.Eval(t)) }
	// scan round the estimate for the sign change nearest it (near a tangency
	// both roots can lie in one sample interval)
	w := math.Abs(tb - ta)
	const n = 48
	lo0, hi0 := clampT(e, t-w), clampT(e, t+w)
	lo, hi := lo0, hi0
	best := math.Inf(1)
	prevT, prevG := lo0, g(lo0)
	for k := 1; k <= n; k++ {
		tk := lo0 + (hi0-lo0)*float64(k)/n
		gk := g(tk)
		if prevG == 0 || gk == 0 || prevG*gk < 0 {
			mid := (prevT + tk) / 2
			if d := math.Abs(mid - t); d < best {
				best, lo, hi = d, prevT, tk
			}
		}
		prevT, prevG = tk, gk
	}
	ga, gb := g(lo), g(hi)
	switch {
	case ga == 0:
		t = lo
	case gb == 0:
		t = hi
	case ga*gb < 0:
		for it := 0; it < 80 && math.Abs(hi-lo) > 1e-14*(1+math.Abs(t)); it++ {
			m := (lo + hi) / 2
			gm := g(m)
			if (gm <= 0) == (ga <= 0) {
				lo, ga = m, gm
			} else {
				hi = m
			}
		}
		t = (lo + hi) / 2
	}
	return &bevent{e: e, t: t, p: e.Curve.Eval(t)}
}

func clampT(e *Edge, t float64) float64 {
	lo, hi := math.Min(e.T0, e.T1), math.Max(e.T0, e.T1)
	return math.Max(lo, math.Min(hi, t))
}

// imprintEdge marks an edge of one body lying on face F of the other, and
// splits it (and F's edges) where it crosses F's boundary.
func (c *bctx) imprintEdge(e *Edge, F *bface) {
	pts := c.samples[e].pts
	closed := e.Verts[0] == e.Verts[1]
	ps := c.clip(F, pts, closed, nil, e)
	if len(ps) == 0 {
		return
	}
	F.imprints[e] = true
	for _, p := range ps {
		for _, ev := range []*bevent{p.start, p.end} {
			if ev == nil || ev.e == nil {
				continue
			}
			c.addEvent(ev)
			// the same point on the imprinted edge
			t := clampT(e, e.Curve.Project(ev.p))
			c.splits[e] = append(c.splits[e], t)
		}
	}
}

// crossCuts splits cuts (and imprinted edges) where they cross on a face.
func (c *bctx) crossCuts() {
	type item struct {
		cut *bcut
		e   *Edge
		pts []geom.Vec3
		uv  []geom.Vec2
		par []float64
	}
	for _, F := range c.faces {
		var items []item
		mapUV := func(pts []geom.Vec3) []geom.Vec2 {
			uv := make([]geom.Vec2, len(pts))
			mid := len(pts) / 2
			uv[mid], _ = F.place(F.uvRaw(pts[mid]))
			for i := mid + 1; i < len(pts); i++ {
				uv[i] = F.wrapNear(F.uvRaw(pts[i]), uv[i-1])
			}
			for i := mid - 1; i >= 0; i-- {
				uv[i] = F.wrapNear(F.uvRaw(pts[i]), uv[i+1])
			}
			return uv
		}
		for _, k := range F.cuts {
			items = append(items, item{cut: k, pts: k.pts, uv: mapUV(k.pts), par: k.cum})
		}
		for e := range F.imprints {
			s := c.samples[e]
			items = append(items, item{e: e, pts: s.pts, uv: mapUV(s.pts), par: s.ts})
		}
		sort.SliceStable(items, func(i, j int) bool {
			ki, kj := 0, 0
			if items[i].cut != nil {
				ki = items[i].cut.id
			} else {
				ki = 1<<30 + items[i].e.ID
			}
			if items[j].cut != nil {
				kj = items[j].cut.id
			} else {
				kj = 1<<30 + items[j].e.ID
			}
			return ki < kj
		})
		addSplit := func(it item, i int, s float64, p geom.Vec3) {
			c.weld(p, 1, c.weldLoose)
			t := it.par[i] + (it.par[i+1]-it.par[i])*s
			if it.cut != nil {
				it.cut.splits = append(it.cut.splits, t)
			} else {
				c.splits[it.e] = append(c.splits[it.e], clampT(it.e, it.e.Curve.Project(p)))
			}
		}
		for i := 0; i < len(items); i++ {
			for j := i + 1; j < len(items); j++ {
				a, b := items[i], items[j]
				if a.e != nil && b.e != nil {
					continue // edges of one body meet at vertices only
				}
				for p := 0; p+1 < len(a.uv); p++ {
					for q := 0; q+1 < len(b.uv); q++ {
						s, r, ok := segX(a.uv[p], a.uv[p+1], b.uv[q], b.uv[q+1])
						if !ok {
							continue
						}
						pa := a.pts[p].Lerp(a.pts[p+1], s)
						pb := b.pts[q].Lerp(b.pts[q+1], r)
						pt := pa.Lerp(pb, 0.5)
						// shared end points are vertices already
						if isEnd(a.pts, pt, c.weldLoose) && isEnd(b.pts, pt, c.weldLoose) {
							continue
						}
						addSplit(a, p, s, pt)
						addSplit(b, q, r, pt)
					}
				}
			}
		}
	}
}

func isEnd(pts []geom.Vec3, p geom.Vec3, tol float64) bool {
	return pts[0].Dist(p) < tol || pts[len(pts)-1].Dist(p) < tol
}

// segX intersects segments p0p1 and q0q1 (ends included).
func segX(p0, p1, q0, q1 geom.Vec2) (float64, float64, bool) {
	d, e := p1.Sub(p0), q1.Sub(q0)
	den := d.Cross(e)
	if math.Abs(den) < 1e-18 {
		return 0, 0, false
	}
	w := q0.Sub(p0)
	s := w.Cross(e) / den
	r := w.Cross(d) / den
	const k = 1e-9
	if s < -k || s > 1+k || r < -k || r > 1+k {
		return 0, 0, false
	}
	return math.Max(0, math.Min(1, s)), math.Max(0, math.Min(1, r)), true
}

// ErrEmpty: nothing is left (an intersection of things that don't meet, a
// cut that takes all).
var ErrEmpty = fmt.Errorf("boolean: the result is empty")

// densify adds points (pulled onto both surfaces) until every segment's
// middle is within the tolerance of both.
func (c *bctx) densify(a, b geom.Surface, pts []geom.Vec3) []geom.Vec3 {
	dev := func(p, q geom.Vec3) float64 {
		m := p.Lerp(q, 0.5)
		return math.Max(math.Abs(geom.SignedDist(a, m)), math.Abs(geom.SignedDist(b, m)))
	}
	var rec func(p, q geom.Vec3, depth int, out []geom.Vec3) []geom.Vec3
	rec = func(p, q geom.Vec3, depth int, out []geom.Vec3) []geom.Vec3 {
		if depth >= 6 || dev(p, q) <= c.ctol*0.5 {
			return append(out, q)
		}
		m, ok := geom.OntoBoth(a, b, p.Lerp(q, 0.5), c.tolOn)
		if !ok {
			return append(out, q)
		}
		out = rec(p, m, depth+1, out)
		return rec(m, q, depth+1, out)
	}
	out := []geom.Vec3{pts[0]}
	for i := 1; i < len(pts); i++ {
		out = rec(pts[i-1], pts[i], 0, out)
	}
	return out
}

// curveTol is how far a cut's segments stray from its two surfaces.
func curveTol(a, b geom.Surface, pts []geom.Vec3) float64 {
	t := 0.0
	for i := 1; i < len(pts); i++ {
		m := pts[i-1].Lerp(pts[i], 0.5)
		t = math.Max(t, math.Max(math.Abs(geom.SignedDist(a, m)), math.Abs(geom.SignedDist(b, m))))
	}
	return t
}
