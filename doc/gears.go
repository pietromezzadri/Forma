package doc

// Gears and racks as design steps (M23): primitives whose body is an
// involute spur gear or a rack (ops/gear.go).

import (
	"fmt"
	"math"

	"forma/geom"
	"forma/ops"
)

// GearSpecOf is a gear step's gear.
func (d *Document) GearSpecOf(f *Feature) (ops.GearSpec, error) {
	if f == nil || f.Kind != KGear {
		return ops.GearSpec{}, fmt.Errorf("not a gear")
	}
	var g ops.GearSpec
	vals := []struct {
		k string
		p *float64
	}{{"Module", &g.Module}, {"Pressure angle", &g.Pressure}, {"Backlash", &g.Backlash},
		{"Segment", &g.Segment}, {"Phase", &g.Phase}, {"Bore", &g.Bore}}
	for _, kv := range vals {
		v, err := d.input(f, kv.k)
		if err != nil {
			return g, err
		}
		*kv.p = v
	}
	z, err := d.input(f, "Teeth")
	if err != nil {
		return g, err
	}
	g.Teeth = int(math.Round(z))
	return g, nil
}

// gearFrame is the plane a gear is drawn in: through its centre, across
// its axis (the thickness goes along it).
func gearFrame(f *Feature, at geom.Vec3) (geom.Frame, error) {
	z, ok := ParseDir(f.Inputs["Axis"])
	if !ok {
		return geom.Frame{}, fmt.Errorf("the axis is X, Y or Z (or −X…)")
	}
	// X and Y round the axis as the world's are round Z
	var x geom.Vec3
	switch {
	case math.Abs(z.Z) > 0.5:
		x = geom.XAxis
	case math.Abs(z.X) > 0.5:
		x = geom.YAxis
	default:
		x = geom.ZAxis
	}
	if z.X+z.Y+z.Z < 0 {
		x = x.Neg() // a flipped axis keeps the frame right-handed
	}
	return geom.Frame{O: at, X: x, Y: z.Cross(x), Z: z}, nil
}

// GearAxis is a gear step's axis as it was built: its centre and direction.
func (d *Document) GearAxis(f *Feature) (geom.Frame, error) {
	var at geom.Vec3
	for i, k := range []string{"X", "Y", "Z"} {
		v, err := d.input(f, k)
		if err != nil {
			return geom.Frame{}, err
		}
		switch i {
		case 0:
			at.X = v
		case 1:
			at.Y = v
		default:
			at.Z = v
		}
	}
	return gearFrame(f, at)
}

// gearOnAxis is the gear step lying on an axis (its centre on the line,
// its axis along it), if any.
func (d *Document) gearOnAxis(ax geom.Frame) (*Feature, ops.GearSpec, bool) {
	for _, f := range d.Features {
		if f.Kind != KGear || !f.Active || f.Err != "" {
			continue
		}
		g, err := d.GearSpecOf(f)
		if err != nil {
			continue
		}
		fr, err := d.GearAxis(f)
		if err != nil {
			continue
		}
		if fr.Z.Cross(ax.Z).Len() > 1e-3 {
			continue
		}
		off := fr.O.Sub(ax.O)
		if off.Sub(ax.Z.Scale(off.Dot(ax.Z))).Len() > 0.1 {
			continue
		}
		return f, g, true
	}
	return nil, ops.GearSpec{}, false
}
