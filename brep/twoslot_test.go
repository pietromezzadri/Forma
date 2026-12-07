package brep_test

import (
	"testing"

	"forma/brep"
)

// Two slots cut one after the other through the same face of a box, leaving
// a thin shelf between them (a deck box's drawer chest): the second slot's
// sides run on in line with the first's, so on the front face the cut along
// each side starts on the first slot's edge and follows it before going on
// across the face. The second cut failed with "edge ... is not used both
// ways": the front face was dropped whole.
func TestBooleanTwoSlots(t *testing.T) {
	shell := func() *brep.Body { return box(t, -40.3, 0, 0, 40.3, 106.8, 101) }
	lower := func() *brep.Body { return box(t, -37.9, -1, 2.4, 37.9, 103.6, 29.8) }
	upper := func() *brep.Body { return box(t, -37.9, -1, 32.2, 37.9, 103.6, 98.6) }
	full := 80.6 * 106.8 * 101
	lo := 75.8 * 103.6 * (29.8 - 2.4)
	up := 75.8 * 103.6 * (98.6 - 32.2)
	r := boolCase(t, "lower", shell(), lower(), brep.Subtract, full-lo)
	boolCase(t, "lower then upper", r, upper(), brep.Subtract, full-lo-up)
	r = boolCase(t, "upper", shell(), upper(), brep.Subtract, full-up)
	boolCase(t, "upper then lower", r, lower(), brep.Subtract, full-lo-up)

	// a cut whose sides cross the whole front face in line with the slot's:
	// in from the bottom edge, along the slot's side, on across the face
	// (each side, so the slot's edges run both ways along the cut)
	r = boolCase(t, "lower", shell(), lower(), brep.Subtract, full-lo)
	for _, x := range [][2]float64{{-37.9, -20}, {20, 37.9}} {
		w := x[1] - x[0]
		cut := box(t, x[0], -1, -1, x[1], 50, 102)
		full -= w * 50 * (101 - (29.8 - 2.4))
		r = boolCase(t, "notch", r, cut, brep.Subtract, full-lo)
	}
}
