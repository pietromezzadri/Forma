package app

import (
	"testing"

	"forma/doc"
	"forma/geom"
)

// A wire ending on another's run of the same net gets a dot; two nets
// crossing get none; two wires parting at a shared stub's end get one.
func TestSheetJunctions(t *testing.T) {
	c := &doc.Circuit{Wires: []doc.CircuitWire{
		{A: "a.1", B: "b.1"}, // net x: along y = 0
		{A: "c.1", B: "b.1"}, // net x: down from (50, -40) onto the first's run
		{A: "d.1", B: "e.1"}, // net y: across both at x = 80
	}}
	terms := map[string]shTerm{
		"a.1": {geom.V2(0, 0), 1}, "b.1": {geom.V2(100, 0), -1},
		"c.1": {geom.V2(50, -40), 1},
		"d.1": {geom.V2(80, -40), 1}, "e.1": {geom.V2(80, 40), -1},
	}
	routes := [][]geom.Vec2{
		{geom.V2(0, 0), geom.V2(100, 0)},
		{geom.V2(50, -40), geom.V2(50, 0)},
		{geom.V2(80, -40), geom.V2(80, 40)},
	}
	roots := []string{"x", "x", "y"}
	js := sheetJunctions(roots, routes, terms, c)
	if len(js) != 1 || js[0].at.Sub(geom.V2(50, 0)).Len() > 1e-9 {
		t.Fatalf("junctions %+v, want one at (50, 0)", js)
	}

	// two wires leaving one terminal along its stub, then parting
	c.Wires = []doc.CircuitWire{{A: "a.1", B: "b.1"}, {A: "a.1", B: "c.1"}}
	routes = [][]geom.Vec2{
		{geom.V2(0, 0), geom.V2(14, 0), geom.V2(100, 0)},
		{geom.V2(0, 0), geom.V2(14, 0), geom.V2(14, -40), geom.V2(50, -40)},
	}
	js = sheetJunctions([]string{"x", "x"}, routes, terms, c)
	if len(js) != 1 || js[0].at.Sub(geom.V2(14, 0)).Len() > 1e-9 {
		t.Fatalf("junctions %+v, want one at the stub's end (14, 0)", js)
	}
}
