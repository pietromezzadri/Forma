package brep_test

import (
	"math"
	"testing"

	"forma/brep"
)

// A notch cut in the end wall of a U from inside it, the cutter lying on
// the floor (z = 0) and against a side wall's inner face (y = −14) at once:
// "edge used twice the same way" (found on a printed part).
func TestBooleanNotchFlushTwoFaces(t *testing.T) {
	outer := box(t, 0, -16, 0, 74, 16, 25)
	u, err := brep.Boolean(outer, box(t, -1, -14, -1, 72, 13.5447, 26), brep.Subtract)
	if err != nil {
		t.Fatal(err)
	}
	uv := 74*32*25 - 72*(13.5447+14)*25.0
	for _, c := range []struct {
		name   string
		y0, y1 float64
		notch  float64
	}{
		{"flush side", -14, 13, 2 * 27 * 15},
		{"flush side, near the other", -14, 13.5, 2 * 27.5 * 15},
		{"flush both sides", -14, 13.5447, 2 * 27.5447 * 15},
		{"flush other side", -10, 13.5447, 2 * 23.5447 * 15},
	} {
		boolCase(t, c.name, u, box(t, 52, c.y0, 0, 82, c.y1, 15), brep.Subtract, uv-c.notch)
	}
}

// Bodies that only touch (K4c in docs/LIMITATIONS.md): side by side with
// their tops level, an arm whose top lies in a hub's cap, a box whose face
// runs through a cylinder's axis.
func TestBooleanTouchingFaces(t *testing.T) {
	boolCase(t, "boxes side by side, tops level", box(t, 0, 0, 0, 10, 10, 10), box(t, 10, 2, 0, 20, 8, 10), brep.Union, 1600)
	boolCase(t, "tops level, bottoms not", box(t, 0, 0, 0, 10, 10, 10), box(t, 10, 2, 3, 20, 8, 10), brep.Union, 1420)
	boolCase(t, "boxes face to face", box(t, 0, 0, 0, 10, 10, 10), box(t, 10, 0, 0, 20, 10, 10), brep.Union, 2000)
	// the arm inside the hub: 3·∫(√(25−y²) − 2) dy over |y| < 1.5
	in := 3 * (1.5*math.Sqrt(22.75) + 25*math.Asin(0.3) - 6)
	boolCase(t, "arm on a hub", cyl(t, 0, 0, 0, 5, 3), box(t, 2, -1.5, 0, 20, 1.5, 3), brep.Union, 75*math.Pi+162-in)
	boolCase(t, "face through the axis", cyl(t, 0, 0, 0, 5, 10), box(t, 0, -8, 2, 8, 8, 6), brep.Subtract, 200*math.Pi)
}
