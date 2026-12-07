package doc

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strconv"
	"strings"

	"forma/brep"
	"forma/expr"
	"forma/geom"
	"forma/ops"
	"forma/sketch"
)

// Regenerate rebuilds every feature in order up to the rollback marker. A
// feature whose definition, parameters and inputs are as last time keeps
// its results (and its Gen), so dragging a sketch only rebuilds what
// follows from it.
func (d *Document) Regenerate() {
	d.evalParams()
	// links set the joints they drive first (M23); one that couldn't be
	// worked out yet (its joints not placed) is, by a second pass
	if d.applyLinks() && !d.relinking {
		defer func() {
			d.relinking = true
			d.Regenerate()
			d.relinking = false
		}()
	}
	active := d.ActiveCount()
	sigs := map[int]uint64{}
	var state []*BodyRef
	d.regen = true
	defer func() { d.regen = false }()
	for i, f := range d.Features {
		f.Active = i < active && !f.Off
		if !f.Active {
			if f.Bodies != nil || f.Regions != nil || f.After != nil || f.RefMesh != nil {
				f.Bodies, f.Regions, f.After, f.RefMesh = nil, nil, nil, nil
				f.Gen++
			}
			f.sig = 0
			continue
		}
		in := stateSig(state)
		sig := mix(d.signature(f, sigs), in)
		sigs[f.ID] = sig
		if sig == f.sig && f.Err == "" {
			if f.makesBodies() {
				state = f.After
			}
			continue
		}
		f.Gen++
		f.Err = ""
		f.Bodies, f.Regions, f.RefMesh, f.Warn = nil, nil, nil, ""
		f.Local = nil
		d.state = state
		if err := d.build(f); err != nil {
			f.Err = err.Error()
			f.Bodies = nil
		}
		if f.makesBodies() {
			state = d.apply(f, state)
			f.After = state
		}
		// building may settle the definition (a sketch solves): sign what it is now
		f.sig = mix(d.signature(f, sigs), in)
		sigs[f.ID] = f.sig
	}
	d.Bodies = state
	d.state = nil
}

// BodyRef is a body of the design as it stands after some feature: made by
// feature Owner (its Key is Owner × 16 + its index there), changed by later
// joins and cuts (each change gives it a new Gen).
type BodyRef struct {
	Key   int
	Name  string
	Body  *brep.Body
	Owner int
	Gen   int
	// a component's body: which, its body in the component's frame, and
	// where the component is (Body = Place(Local)); cleared once a join or
	// cut changes it
	Comp  int
	Local *brep.Body
	Place geom.Xform
	// Moved: how joints have moved a body of the design's own (not a
	// component's) since it was made, so a joint end given as a frame on it
	// follows it; nil when none has
	Moved *geom.Xform
}

func (f *Feature) makesBodies() bool {
	switch f.Kind {
	case KSketch, KMesh, KCircuit, KLink:
		return false
	}
	return true
}

func mix(a, b uint64) uint64 { return a*1099511628211 ^ b }

func stateSig(s []*BodyRef) uint64 {
	h := fnv.New64a()
	for _, b := range s {
		fmt.Fprintf(h, "%d:%d;", b.Key, b.Gen)
	}
	return h.Sum64()
}

func (d *Document) nextGen() int { d.gen++; return d.gen }

// Gen changes whenever any body of the design does.
func (d *Document) Gen() int { return d.gen }

// Operations a body-making feature can do (input "Operation").
var Operations = []string{"New body", "Join", "Cut", "Intersect"}

// apply puts a feature's bodies into the design: as new bodies, or joined
// to, cut from or intersected with the bodies they touch.
func (d *Document) apply(f *Feature, state []*BodyRef) []*BodyRef {
	out := append([]*BodyRef(nil), state...)
	if f.Err != "" {
		return out
	}
	if f.Kind == KComponent {
		return d.addComponent(f, state)
	}
	if f.modifies() {
		r, err := d.modify(f, state)
		if err != nil {
			f.Err = err.Error()
			return out
		}
		return r
	}
	if len(f.Bodies) == 0 {
		return out
	}
	k := 0
	r, err := d.applyOp(opOf(f), f.With, f.Bodies, state, func(b *brep.Body) *BodyRef {
		ref := &BodyRef{Key: BodyKey(f.ID, k), Name: f.BodyName(k), Body: b, Owner: f.ID, Gen: d.nextGen()}
		k++
		return ref
	})
	if err != nil {
		f.Err = err.Error()
		return out
	}
	return r
}

// applyOp puts tool bodies into the bodies there are: as new bodies (made
// by fresh), or joined to, cut from or intersected with the bodies they
// touch — only the bodies keyed in with, when it lists any.
func (d *Document) applyOp(op string, with []int, tools []*brep.Body, state []*BodyRef, fresh func(*brep.Body) *BodyRef) ([]*BodyRef, error) {
	return d.applyOpWith(brep.Boolean, op, with, tools, state, fresh)
}

// eligible: the body r may take part in a Join, Cut or Intersect limited to
// the bodies keyed in with (none: every body).
func eligible(with []int, r *BodyRef) bool {
	if len(with) == 0 {
		return true
	}
	for _, k := range with {
		if k == r.Key {
			return true
		}
	}
	return false
}

// applyOpWith is applyOp doing its booleans with boolean.
func (d *Document) applyOpWith(boolean func(a, b *brep.Body, op brep.BoolOp) (*brep.Body, error), op string, with []int, tools []*brep.Body, state []*BodyRef, fresh func(*brep.Body) *BodyRef) ([]*BodyRef, error) {
	out := append([]*BodyRef(nil), state...)
	// the bodies whose boxes meet the tool's (the booleans then tell
	// whether the solids really do)
	touching := func(tool *brep.Body) []int {
		tb := tool.Bounds()
		var hit []int
		for i, r := range out {
			if eligible(with, r) && overlaps(tb, r.Body.Bounds()) {
				hit = append(hit, i)
			}
		}
		return hit
	}
	changed := func(r *BodyRef, b *brep.Body) *BodyRef {
		b.Name = r.Body.Name
		return &BodyRef{Key: r.Key, Name: r.Name, Body: b, Owner: r.Owner, Gen: d.nextGen()}
	}
	switch op {
	case "Join":
		for _, tool := range tools {
			hit := touching(tool)
			if len(hit) == 0 {
				out = append(out, fresh(tool))
				continue
			}
			acc := tool
			var joined []int
			for _, i := range hit {
				r, err := boolean(out[i].Body, acc, brep.Union)
				if err != nil {
					return nil, err
				}
				if len(r.Shells) >= len(out[i].Body.Shells)+len(acc.Shells) {
					continue // only the boxes meet: the solids stand apart
				}
				acc = r
				joined = append(joined, i)
			}
			if len(joined) == 0 {
				out = append(out, fresh(tool))
				continue
			}
			first := joined[0]
			out[first] = changed(out[first], acc)
			out = removeAt(out, joined[1:])
		}
	case "Cut", "Intersect":
		bop := brep.Subtract
		if op == "Intersect" {
			bop = brep.Intersect
		}
		any := false
		for _, tool := range tools {
			hit := touching(tool)
			var gone []int
			for _, i := range hit {
				r, err := boolean(out[i].Body, tool, bop)
				if err == brep.ErrEmpty {
					if bop == brep.Intersect {
						continue // they don't overlap: left as it is
					}
					any = true
					gone = append(gone, i)
					continue
				}
				any = true
				if err != nil {
					return nil, err
				}
				out[i] = changed(out[i], r)
			}
			out = removeAt(out, gone)
		}
		if !any {
			return nil, fmt.Errorf("it doesn't touch any body")
		}
	default:
		for _, b := range tools {
			out = append(out, fresh(b))
		}
	}
	return out, nil
}

func removeAt(s []*BodyRef, idx []int) []*BodyRef {
	if len(idx) == 0 {
		return s
	}
	drop := map[int]bool{}
	for _, i := range idx {
		drop[i] = true
	}
	var out []*BodyRef
	for i, r := range s {
		if !drop[i] {
			out = append(out, r)
		}
	}
	return out
}

func overlaps(a, b geom.Box) bool {
	m := 1e-6 * (1 + a.Diagonal() + b.Diagonal())
	return a.Min.X <= b.Max.X+m && b.Min.X <= a.Max.X+m &&
		a.Min.Y <= b.Max.Y+m && b.Min.Y <= a.Max.Y+m &&
		a.Min.Z <= b.Max.Z+m && b.Min.Z <= a.Max.Z+m
}

// qualify names a feature's faces f<ID>/<role>, unique across the design so
// they stay findable after joins and cuts.
func qualify(f *Feature) {
	for _, b := range f.Bodies {
		for _, fc := range b.Faces() {
			fc.Name = fmt.Sprintf("f%d/%s", f.ID, fc.Name)
		}
	}
}

// signature hashes what a feature's results depend on.
func (d *Document) signature(f *Feature, sigs map[int]uint64) uint64 {
	h := fnv.New64a()
	b, _ := json.Marshal(f)
	h.Write(b)
	// parameter values (any of them: cheap and safe)
	names := make([]string, 0, len(d.vars))
	for k := range d.vars {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Fprintf(h, "%s=%g;", k, d.vars[k])
	}
	tnames := make([]string, 0, len(d.texts))
	for k := range d.texts {
		tnames = append(tnames, k)
	}
	sort.Strings(tnames)
	for _, k := range tnames {
		fmt.Fprintf(h, "%s=%q;", k, d.texts[k])
	}
	deps := f.deps()
	if f.Inputs["Extent"] == "Through all" {
		// as long as every body before it reaches (an extrude's or a hole's)
		for _, g := range d.Features {
			if g.ID == f.ID {
				break
			}
			deps = append(deps, g.ID)
		}
	}
	for _, dep := range deps {
		fmt.Fprintf(h, "dep%d=%d;", dep, sigs[dep])
		if g := d.Feature(dep); g != nil {
			fmt.Fprintf(h, "gen%d;", g.Gen)
		}
	}
	return h.Sum64()
}

func (d *Document) build(f *Feature) error {
	switch f.Kind {
	case KBox, KCylinder, KCone, KSphere, KTorus, KThread, KGear, KRack:
		b, err := d.buildPrim(f)
		if err != nil {
			return err
		}
		f.Bodies = []*brep.Body{b}
		qualify(f)
	case KSketch:
		return d.buildSketch(f)
	case KExtrude, KRevolve:
		err := d.buildSweep(f)
		qualify(f)
		return err
	case KHole:
		err := d.buildHole(f)
		qualify(f)
		return err
	case KImport:
		err := d.buildImport(f)
		qualify(f)
		return err
	case KMesh:
		return d.buildMesh(f)
	case KComponent:
		return d.buildComponent(f)
	case KCircuit:
		return d.buildCircuit(f)
	case KLink:
		return d.buildLink(f)
	case KSpring:
		return d.buildSpring(f)
	case KMove, KMirror, KPattern, KFillet, KChamfer, KShell, KJoint, KEmboss, KCombine, KSplit:
		return nil // they work on the bodies there are (modify)
	default:
		return fmt.Errorf("unknown feature kind %q", f.Kind)
	}
	return nil
}

func (d *Document) buildPrim(f *Feature) (*brep.Body, error) {
	v := map[string]float64{}
	for _, kv := range PrimInputs[f.Kind] {
		if DirInputs[kv[0]] {
			continue
		}
		x, err := d.input(f, kv[0])
		if err != nil {
			return nil, err
		}
		v[kv[0]] = x
	}
	at := geom.V3(v["X"], v["Y"], v["Z"])
	fr := geom.World
	fr.O = at
	var b *brep.Body
	var err error
	switch f.Kind {
	case KBox:
		b, err = ops.Box(at, at.Add(geom.V3(v["Width"], v["Depth"], v["Height"])))
	case KCylinder:
		b, err = ops.Cylinder(fr, v["Radius"], v["Height"])
	case KCone:
		b, err = ops.Cone(fr, v["Base radius"], v["Top radius"], v["Height"])
	case KSphere:
		b, err = ops.Sphere(at, v["Radius"])
	case KTorus:
		b, err = ops.Torus(fr, v["Major radius"], v["Tube radius"])
	case KThread:
		b, err = ops.ThreadedRod(ops.ThreadSpec{F: fr, D: v["Diameter"], P: v["Pitch"], Z0: 0, Z1: v["Height"], Internal: v["Internal"] != 0})
	case KGear:
		var g ops.GearSpec
		if g, err = d.GearSpecOf(f); err == nil {
			var ax geom.Frame
			if ax, err = gearFrame(f, at); err == nil {
				b, err = ops.Gear(f.Name, g, ax, v["Thickness"])
			}
		}
	case KRack:
		along, ok1 := ParseDir(f.Inputs["Along"])
		toward, ok2 := ParseDir(f.Inputs["Teeth toward"])
		switch {
		case !ok1 || !ok2:
			err = fmt.Errorf("Along and Teeth toward are X, Y or Z (or −X…)")
		case math.Abs(along.Dot(toward)) > 1e-9:
			err = fmt.Errorf("the teeth must point across the rack, not along it")
		default:
			rf := geom.Frame{O: at, X: along, Y: toward, Z: along.Cross(toward)}
			b, err = ops.Rack(f.Name, ops.RackSpec{Module: v["Module"], Teeth: int(math.Round(v["Teeth"])),
				Pressure: v["Pressure angle"], Backlash: v["Backlash"], Base: v["Base"]}, rf, v["Width"])
		}
	}
	if b != nil {
		b.Name = f.Name
	}
	return b, err
}

// buildSketch places the sketch on its plane, re-reads dimensions written
// with parameters, solves it and finds its profiles.
func (d *Document) buildSketch(f *Feature) error {
	s := f.Sketch
	if s == nil {
		return fmt.Errorf("no sketch")
	}
	s.Name = f.Name
	if f.Plane != nil {
		switch {
		case f.Plane.Std != "":
			if pl, ok := StdPlane(f.Plane.Std); ok {
				s.Plane = pl
			}
		case f.Plane.Feature != 0:
			fc := d.FindFace(f.Plane.Feature, f.Plane.Body, f.Plane.Face)
			if fc == nil {
				s.Solve()
				f.Regions = s.Regions()
				return fmt.Errorf("its face %q is gone", f.Plane.Face)
			}
			pl, ok := PlaneOf(fc)
			if !ok && f.Plane.At != nil {
				pl, ok = TangentPlane(fc, *f.Plane.At)
			}
			if !ok {
				return fmt.Errorf("face %q is not flat", f.Plane.Face)
			}
			s.Plane = pl
		}
		pl, err := d.Placed(f, s.Plane)
		if err != nil {
			return err
		}
		s.Plane = pl
	}
	var dimErr error
	// edges projected into it follow the bodies
	if err := d.updateProjections(s); err != nil {
		dimErr = err
	}
	// texts naming a text parameter say what it says now
	for _, e := range s.Ents {
		if e.Kind == sketch.Text && strings.HasPrefix(e.Str, "=") {
			name := strings.TrimSpace(e.Str[1:])
			t, ok := d.texts[name]
			if !ok {
				dimErr = fmt.Errorf("text parameter %q not found", name)
			}
			e.Shown = t
		}
	}
	for _, c := range s.Cons {
		if c.Expr == "" || !c.Kind.Dimensional() {
			continue
		}
		v, err := expr.Eval(c.Expr, d.vars)
		if err != nil {
			dimErr = fmt.Errorf("dimension %q: %v", c.Expr, err)
			continue
		}
		v = DimValue(c, v)
		if math.Abs(v-c.Value) > 1e-12 {
			if err := s.SetValue(c.ID, v, c.Expr); err != nil {
				dimErr = fmt.Errorf("dimension %q = %s: %v", c.Expr, strconv.FormatFloat(v, 'g', 6, 64), err)
			}
		}
	}
	s.Solve()
	f.Regions = s.Regions()
	return dimErr
}

// DimValue turns a typed value (mm, or degrees for angles) into a
// constraint's value, keeping the sign the dimension was made with.
func DimValue(c *sketch.Constraint, v float64) float64 {
	switch c.Kind {
	case sketch.Angle:
		v = v * math.Pi / 180
		if c.Value < 0 {
			v = -v
		}
	case sketch.HDistance, sketch.VDistance:
		if c.Value < 0 {
			v = -v
		}
	}
	return v
}

func (d *Document) buildSweep(f *Feature) error {
	if len(f.Profiles) == 0 {
		return fmt.Errorf("no profile")
	}
	for i, ref := range f.Profiles {
		sk := d.Feature(ref.Sketch)
		if sk == nil || sk.Kind != KSketch {
			return fmt.Errorf("its sketch is gone")
		}
		if d.Index(sk.ID) > d.Index(f.ID) {
			return fmt.Errorf("its sketch comes after it in the timeline")
		}
		if !sk.Active {
			return fmt.Errorf("%s is suppressed or rolled back", sk.Name)
		}
		var regs []sketch.Region
		if ref.Text != 0 {
			for _, r := range sk.Regions {
				if r.Text == ref.Text && r.Ink {
					regs = append(regs, r)
				}
			}
			if len(regs) == 0 {
				return fmt.Errorf("the text of profile %d of %s is gone or says nothing", i+1, sk.Name)
			}
		} else {
			ri, ok := matchRegion(ref, sk.Regions)
			if !ok {
				return fmt.Errorf("profile %d of %s is gone (is the loop still closed?)", i+1, sk.Name)
			}
			regs = []sketch.Region{sk.Regions[ri]}
		}
		for _, reg := range regs {
			plane := sk.Sketch.Plane
			var b *brep.Body
			var err error
			if f.Kind == KExtrude {
				d0, d1, e := d.extent(f, plane)
				if e != nil {
					return e
				}
				b, err = ops.Extrude(f.Name, reg, plane, d0, d1)
			} else {
				ang, e := d.input(f, "Angle")
				if e != nil {
					return e
				}
				p, dir, e := axisOf(f.Axis, sk.Sketch)
				if e != nil {
					return e
				}
				b, err = ops.Revolve(f.Name, reg, plane, p, dir, ang*math.Pi/180)
			}
			if err != nil {
				return err
			}
			b.Name = f.BodyName(len(f.Bodies))
			f.Bodies = append(f.Bodies, b)
		}
	}
	return nil
}

// ExtrudeExtents are how far an extrude goes (input "Extent"): its
// Distance, or through every body there is before it (a cut right through
// a part, whatever its size becomes).
var ExtrudeExtents = []string{"Distance", "Through all"}

// throughAll is how far past a plane every body before the step reaches,
// along its normal either way, with a millimetre to spare (0: no bodies).
func (d *Document) throughAll(pl geom.Frame) float64 {
	reach := 0.0
	for _, r := range d.state {
		bb := r.Body.Bounds()
		for i := 0; i < 8; i++ {
			c := geom.V3(pick3(i&1 != 0, bb.Max.X, bb.Min.X), pick3(i&2 != 0, bb.Max.Y, bb.Min.Y), pick3(i&4 != 0, bb.Max.Z, bb.Min.Z))
			reach = math.Max(reach, math.Abs(c.Sub(pl.O).Dot(pl.Z)))
		}
	}
	if reach == 0 {
		return 0
	}
	return reach + 1
}

func pick3(c bool, a, b float64) float64 {
	if c {
		return a
	}
	return b
}

// extent is an extrude's span along the sketch normal of plane pl.
func (d *Document) extent(f *Feature, pl geom.Frame) (float64, float64, error) {
	var dist, d2 float64
	var err error
	through := f.Inputs["Extent"] == "Through all"
	if through {
		if dist = d.throughAll(pl); dist == 0 {
			return 0, 0, fmt.Errorf("there is no body to go through yet")
		}
		d2 = dist
	} else if dist, err = d.input(f, "Distance"); err != nil {
		return 0, 0, err
	}
	flip := f.Inputs["Flip"] == "1"
	switch f.Inputs["Direction"] {
	case "Symmetric":
		dist = math.Abs(dist)
		if through {
			dist *= 2
		}
		return -dist / 2, dist / 2, nil
	case "Two sides":
		if !through {
			if d2, err = d.input(f, "Distance 2"); err != nil {
				return 0, 0, err
			}
		}
		a, b := -math.Abs(d2), math.Abs(dist)
		if flip {
			a, b = -b, -a
		}
		return a, b, nil
	}
	if flip {
		dist = -dist
	}
	if dist < 0 {
		return dist, 0, nil
	}
	return 0, dist, nil
}

func axisOf(a *AxisRef, s *sketch.Sketch) (geom.Vec2, geom.Vec2, error) {
	if a == nil {
		return geom.Vec2{}, geom.Vec2{Y: 1}, nil
	}
	switch a.Kind {
	case "x":
		return geom.Vec2{}, geom.Vec2{X: 1}, nil
	case "line":
		e := s.Ent(a.Line)
		if e == nil || e.Kind != sketch.Line {
			return geom.Vec2{}, geom.Vec2{}, fmt.Errorf("its axis line is gone")
		}
		p, q := s.P(e.Pts[0]), s.P(e.Pts[1])
		return p, q.Sub(p), nil
	}
	return geom.Vec2{}, geom.Vec2{Y: 1}, nil
}
