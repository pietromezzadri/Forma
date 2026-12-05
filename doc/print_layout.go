package doc

// Printing the design's parts (M23): every body not marked "not printed"
// (Feature.NoPrint: the cards in a deck box, a motor bought ready-made…)
// laid on its biggest flat face that the whole part stands on, and the
// parts set out side by side on the bed, so a slicer gets them as they are
// printed — a lid on its top, a tray on its floor, a pin on its head.

import (
	"fmt"
	"math"
	"sort"

	"forma/brep"
	"forma/geom"
)

// PrintPart is a part laid out for printing.
type PrintPart struct {
	Ref  *BodyRef   // the design's body
	Body *brep.Body // where it is printed
	Base float64    // the area of the face it stands on (mm²; 0: none flat)
}

// Printed are the design's bodies to print: those whose step isn't marked
// NoPrint, of features that are on.
func (d *Document) Printed() []*BodyRef {
	var out []*BodyRef
	for _, r := range d.Bodies {
		f := d.Feature(r.Owner)
		if r.Body == nil || (f != nil && (f.NoPrint || f.Hidden)) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// bedNear: an overhang this close to the bed (mm) prints, sagging onto it.
const bedNear = 2.0

// restFace is the outward normal and area of the flat face a part is best
// printed on: of the faces with all of the part on their inner side, the
// one leaving the least overhang (faces looking down at the bed steeper
// than 45°, off it), then the biggest.
func restFace(b *brep.Body) (geom.Vec3, float64) {
	opt := brep.DefaultMeshOptions(b)
	m := brep.Tessellate(b, opt)
	type acc struct {
		n    geom.Vec3
		area float64
		flat bool
		p    geom.Vec3
	}
	faces := map[int]*acc{}
	for i, t := range m.Tris {
		a, bb, c := m.Pos[t[0]], m.Pos[t[1]], m.Pos[t[2]]
		cr := bb.Sub(a).Cross(c.Sub(a))
		ar := cr.Len() / 2
		if ar < 1e-12 {
			continue
		}
		n := cr.Norm()
		f := faces[m.TriFace[i]]
		if f == nil {
			faces[m.TriFace[i]] = &acc{n: n, area: ar, flat: true, p: a}
			continue
		}
		if n.Dot(f.n) < 1-1e-4 { // (thin triangles' normals are a little off)
			f.flat = false
		}
		f.area += ar
	}
	tol := 1e-4 * math.Max(b.Bounds().Diagonal(), 1)
	// overhang is the area looking down past 45° off the bed, on face n
	// (from bedNear mm up)
	overhang := func(f *acc) float64 {
		o := 0.0
		for _, t := range m.Tris {
			a, bb, c := m.Pos[t[0]], m.Pos[t[1]], m.Pos[t[2]]
			cr := bb.Sub(a).Cross(c.Sub(a))
			if cr.Len() < 1e-12 || cr.Norm().Dot(f.n) < math.Sqrt2/2 {
				continue
			}
			if a.Add(bb).Add(c).Scale(1.0/3).Sub(f.p).Dot(f.n) > -bedNear {
				continue // on the bed, or a few layers over it (they sag onto it)
			}
			o += cr.Len() / 2
		}
		return o
	}
	best, bestA, bestO := geom.Vec3{}, 0.0, math.Inf(1)
	ids := make([]int, 0, len(faces))
	for id := range faces {
		ids = append(ids, id)
	}
	sort.Ints(ids) // the same face each time when two are alike
	for _, id := range ids {
		f := faces[id]
		if !f.flat {
			continue
		}
		out := false
		for _, p := range m.Pos {
			if p.Sub(f.p).Dot(f.n) > tol {
				out = true
				break
			}
		}
		if out {
			continue
		}
		// a square millimetre either way is alike: then the bigger base
		if o := overhang(f); o < bestO-1 || (o < bestO+1 && f.area > bestA) {
			best, bestA, bestO = f.n, f.area, math.Min(o, bestO)
		}
	}
	return best, bestA
}

// LayFlat is b turned onto the face it stands on, that face on z = 0 (a
// part with none flat is only set down on its lowest point).
func LayFlat(b *brep.Body) (*brep.Body, float64, error) {
	n, area := restFace(b)
	x := geom.Identity
	down := geom.V3(0, 0, -1)
	if area > 0 {
		switch c := n.Dot(down); {
		case c > 1-1e-12:
		case c < -1+1e-12:
			x = geom.Rotate(geom.Vec3{}, geom.XAxis, math.Pi)
		default:
			x = geom.Rotate(geom.Vec3{}, n.Cross(down), math.Acos(c))
		}
	}
	out, err := brep.Transform(b, x, nil)
	if err != nil {
		return nil, 0, err
	}
	bb := out.Bounds()
	out, err = brep.Transform(out, geom.Translate(geom.V3(-bb.Min.X, -bb.Min.Y, -bb.Min.Z)), nil)
	return out, area, err
}

// PrintLayout lays each body flat and sets them out in rows across a bed
// bedW mm wide, gap mm apart, the deepest first.
func PrintLayout(refs []*BodyRef, bedW, gap float64) ([]PrintPart, error) {
	var parts []PrintPart
	for _, r := range refs {
		b, area, err := LayFlat(r.Body)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", r.Name, err)
		}
		parts = append(parts, PrintPart{Ref: r, Body: b, Base: area})
	}
	sort.SliceStable(parts, func(i, j int) bool {
		bi, bj := parts[i].Body.Bounds(), parts[j].Body.Bounds()
		return bi.Max.Y-bi.Min.Y > bj.Max.Y-bj.Min.Y
	})
	x, y, row := 0.0, 0.0, 0.0
	for i := range parts {
		bb := parts[i].Body.Bounds()
		w, dp := bb.Max.X-bb.Min.X, bb.Max.Y-bb.Min.Y
		if x > 0 && x+w > bedW {
			x, y, row = 0, y+row+gap, 0
		}
		b, err := brep.Transform(parts[i].Body, geom.Translate(geom.V3(x-bb.Min.X, y-bb.Min.Y, 0)), nil)
		if err != nil {
			return nil, err
		}
		parts[i].Body = b
		x += w + gap
		row = math.Max(row, dp)
	}
	return parts, nil
}
