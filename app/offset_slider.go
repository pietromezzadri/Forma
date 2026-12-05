package app

import (
	"fmt"
	"math"
	"strconv"

	imgui "github.com/AllenDang/cimgui-go/imgui"

	"forma/doc"
)

// offsetField is an input's expression field with a slider under it to
// drag its value between lo and hi (regenerating as it goes, one undo step
// when let go; to a tenth, Shift to a hundredth). Dragging writes a number
// over an expression.
func (a *App) offsetField(f *doc.Feature, name, unit string, lo, hi float64) {
	a.exprField(f, name, unit)
	v, err := a.doc.D.Eval(f.Inputs[name])
	if err != nil {
		return
	}
	lo, hi = math.Min(lo, v), math.Max(hi, v)
	x := float32(v)
	imgui.SetNextItemWidth(-70)
	if imgui.SliderFloatV("##slide"+name+fmt.Sprint(f.ID), &x, float32(lo), float32(hi), "%.1f"+unit, 0) {
		step := 0.1
		if imgui.CurrentIO().KeyShift() {
			step = 0.01
		}
		f.Inputs[name] = strconv.FormatFloat(math.Round(float64(x)/step)*step, 'f', -1, 64)
		a.doc.Regenerate()
	}
	a.markItem("slide:" + name)
	if imgui.IsItemDeactivatedAfterEdit() {
		a.doc.Commit()
	}
}

// lengthRange is how far a length offset's slider goes either way: the
// design's size, at least 100 mm.
func (a *App) lengthRange() float64 {
	return math.Max(100, math.Ceil(a.doc.Bounds().Diagonal()/10)*10)
}
