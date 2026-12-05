package doc

import (
	"math"
	"testing"

	"forma/geom"
)

// A Cut (an extrude through all, removing material) goes right through the
// plate from a sketch on its top, and from a sketch on the XY plane at its
// bottom both ways; and still right through when the plate gets thicker.
func TestCutThroughAll(t *testing.T) {
	d := New()
	d.AddParam("T", "10")
	plate := d.Insert(NewPrim(KBox))
	plate.Inputs["Height"] = "T" // 40 × 30 × T
	top := d.Insert(NewSketch(PlaneRef{Feature: plate.ID, Face: "top"}))
	top.Sketch.AddCircle(top.Sketch.AddPoint(geom.V2(20, 15)).ID, 6)
	bottom := d.Insert(NewSketch(PlaneRef{Std: "xy"}))
	bottom.Sketch.AddCircle(bottom.Sketch.AddPoint(geom.V2(8, 8)).ID, 3)
	d.Regenerate()
	for _, sk := range []*Feature{top, bottom} {
		if sk.Err != "" || len(sk.Regions) != 1 {
			t.Fatalf("%s: %q, %d regions", sk.Name, sk.Err, len(sk.Regions))
		}
	}
	c1 := d.Insert(NewExtrude([]ProfileRef{RefFor(top.ID, top.Regions[0])}))
	c1.Inputs["Operation"], c1.Inputs["Extent"], c1.Inputs["Flip"] = "Cut", "Through all", "1"
	c2 := d.Insert(NewExtrude([]ProfileRef{RefFor(bottom.ID, bottom.Regions[0])}))
	c2.Inputs["Operation"], c2.Inputs["Extent"], c2.Inputs["Direction"] = "Cut", "Through all", "Symmetric"
	for _, T := range []float64{10, 25} {
		d.Params[0].Expr = num(T)
		d.Regenerate()
		for _, f := range d.Features {
			if f.Err != "" {
				t.Fatalf("T %g: %s: %s", T, f.Name, f.Err)
			}
		}
		want := (40*30 - math.Pi*36 - math.Pi*9) * T
		if v := designVolume(t, d); math.Abs(v-want) > 1e-3*want {
			t.Fatalf("T %g: volume %.2f, want %.2f", T, v, want)
		}
	}
}

// Through all with nothing to go through says so.
func TestCutThroughNothing(t *testing.T) {
	d := New()
	sk := d.Insert(NewSketch(PlaneRef{Std: "xy"}))
	sk.Sketch.AddCircle(sk.Sketch.AddPoint(geom.V2(0, 0)).ID, 3)
	d.Regenerate()
	c := d.Insert(NewExtrude([]ProfileRef{RefFor(sk.ID, sk.Regions[0])}))
	c.Inputs["Operation"], c.Inputs["Extent"] = "Cut", "Through all"
	d.Regenerate()
	if c.Err == "" {
		t.Fatal("a cut through nothing built")
	}
}
