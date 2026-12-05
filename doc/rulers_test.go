package doc

import (
	"math"
	"testing"

	"forma/geom"
)

func TestRulersSaved(t *testing.T) {
	d := New()
	a := d.AddRuler(geom.V3(0, 0, 0), geom.V3(30, 40, 0))
	d.AddRuler(geom.V3(1, 2, 3), geom.V3(1, 2, 13))
	if l := a.Length(); math.Abs(l-50) > 1e-12 {
		t.Fatalf("length %g", l)
	}
	e, err := Unmarshal(d.Marshal())
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Rulers) != 2 || e.Ruler(a.ID) == nil || e.Rulers[1].Length() != 10 {
		t.Fatalf("rulers back: %+v", e.Rulers)
	}
	e.RemoveRuler(a.ID)
	if len(e.Rulers) != 1 || e.Ruler(a.ID) != nil {
		t.Fatalf("after removing: %+v", e.Rulers)
	}
	e.RemoveRuler(0)
	if len(e.Rulers) != 0 {
		t.Fatal("clear left some")
	}
}
