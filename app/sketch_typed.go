package app

// Sizes typed while drawing, as in Fusion: with a line, rectangle, circle or
// arc under way, typing a number opens a box by the cursor; Tab goes to the
// next size (a line's angle, a rectangle's height), Enter (or a click) draws
// it that size, the way the cursor points, and dimensions it — so the value
// stays exact and can be changed later, as an expression too (20+5, w/2,
// 1in). Esc closes the box; Backspace edits it.

import (
	"math"
	"strings"

	imgui "github.com/AllenDang/cimgui-go/imgui"

	"forma/expr"
	"forma/geom"
	"forma/sketch"
)

// typedVal is a typed size and what was typed for it.
type typedVal struct {
	v    float64
	expr string
}

type typedState struct {
	on    bool
	field int
	buf   [2]string
}

// typedFields are the sizes the tool in hand takes now (none: not drawing).
func (sm *sketchMode) typedFields() []string {
	if len(sm.clicks) == 0 {
		return nil
	}
	switch sm.tool {
	case toolLine:
		return []string{"Length", "Angle"}
	case toolRect:
		return []string{"Width", "Height"}
	case toolCircle:
		return []string{"Diameter"}
	case toolArc:
		if len(sm.clicks) == 1 {
			return []string{"Radius"}
		}
	}
	return nil
}

// typeKeys takes the keyboard for typed sizes; true when it used it (the
// shortcuts then stay out of it).
func (sm *sketchMode) typeKeys(a *App) bool {
	fields := sm.typedFields()
	if sm.editOpen || len(fields) == 0 {
		sm.typed = typedState{}
		return false
	}
	t := &sm.typed
	used := false
	for _, w := range imgui.CurrentIO().InputQueueCharacters().Slice() {
		r := rune(w)
		if r < 32 || r == 127 {
			continue
		}
		if !t.on {
			// a number starts it (letters stay the tools' shortcuts)
			if !(r >= '0' && r <= '9') && r != '.' {
				continue
			}
			*t = typedState{on: true}
		}
		t.buf[t.field] += string(r)
		used = true
	}
	if !t.on {
		return used
	}
	press := func(k imgui.Key) bool { return imgui.IsKeyPressedBool(k) }
	switch {
	case press(imgui.KeyEscape):
		sm.typed = typedState{}
	case press(imgui.KeyTab):
		t.field = (t.field + 1) % len(fields)
	case press(imgui.KeyBackspace):
		if b := []rune(t.buf[t.field]); len(b) > 0 {
			t.buf[t.field] = string(b[:len(b)-1])
		}
	case press(imgui.KeyEnter) || press(imgui.KeyKeypadEnter):
		sm.commitTyped(a)
	}
	return true
}

// typedValue is field i's typed size, if it reads as one.
func (sm *sketchMode) typedValue(a *App, i int) (typedVal, bool) {
	b := strings.TrimSpace(sm.typed.buf[i])
	if !sm.typed.on || b == "" {
		return typedVal{}, false
	}
	v, err := expr.Eval(b, a.doc.D.Vars())
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return typedVal{}, false
	}
	return typedVal{v, b}, true
}

// typedPoint is where the typed sizes put the next click, the cursor at
// cur giving the way.
func (sm *sketchMode) typedPoint(a *App, cur snapPt) (snapPt, bool) {
	if !sm.typed.on || len(sm.clicks) == 0 {
		return cur, false
	}
	s := sm.item.S
	c0 := sm.clicks[0].p
	sgn := func(x float64) float64 {
		if x < 0 {
			return -1
		}
		return 1
	}
	v0, ok0 := sm.typedValue(a, 0)
	v1, ok1 := sm.typedValue(a, 1)
	switch sm.tool {
	case toolLine:
		start := s.P(sm.chain)
		d := cur.p.Sub(start)
		hv := cur.hv
		switch {
		case ok1:
			rad := v1.v * math.Pi / 180
			d = geom.Vec2{X: math.Cos(rad), Y: math.Sin(rad)}
			hv = 0
			if m := math.Mod(math.Abs(v1.v), 180); m < 1e-9 || 180-m < 1e-9 {
				hv = 1
			} else if math.Abs(m-90) < 1e-9 {
				hv = 2
			}
		case hv == 1:
			d = geom.Vec2{X: sgn(d.X)}
		case hv == 2:
			d = geom.Vec2{Y: sgn(d.Y)}
		}
		l := d.Len()
		if ok0 {
			if v0.v <= 0 {
				return cur, false
			}
			l = v0.v
		}
		if d.Len() == 0 {
			d = geom.Vec2{X: 1}
		}
		return snapPt{p: start.Add(d.Norm().Scale(l)), hv: hv}, l > 0
	case toolRect:
		d := cur.p.Sub(c0)
		x, y := d.X, d.Y
		if ok0 {
			x = sgn(d.X) * v0.v
		}
		if ok1 {
			y = sgn(d.Y) * v1.v
		}
		if (ok0 && v0.v <= 0) || (ok1 && v1.v <= 0) {
			return cur, false
		}
		return snapPt{p: c0.Add(geom.Vec2{X: x, Y: y})}, true
	case toolCircle, toolArc:
		if !ok0 || v0.v <= 0 {
			return cur, false
		}
		r := v0.v
		if sm.tool == toolCircle {
			r /= 2
		}
		d := cur.p.Sub(c0)
		if d.Len() == 0 {
			d = geom.Vec2{X: 1}
		}
		return snapPt{p: c0.Add(d.Norm().Scale(r))}, true
	}
	return cur, false
}

// commitTyped draws what the typed sizes say and dimensions it.
func (sm *sketchMode) commitTyped(a *App) {
	sp, ok := sm.typedPoint(a, sm.cur)
	if !ok {
		a.notify("Type a size more than 0 (a number or an expression)")
		return
	}
	v0, ok0 := sm.typedValue(a, 0)
	v1, ok1 := sm.typedValue(a, 1)
	s := sm.item.S
	n := len(s.Ents)
	tool := sm.tool
	sm.typed = typedState{}
	if tool == toolArc {
		sm.arcR = v0 // dimensioned when the arc is made
		sm.place(a, sp)
		return
	}
	sm.place(a, sp)
	var lines []*sketch.Entity
	var circle *sketch.Entity
	for _, e := range s.Ents[n:] {
		switch e.Kind {
		case sketch.Line:
			lines = append(lines, e)
		case sketch.Circle:
			circle = e
		}
	}
	switch tool {
	case toolLine:
		if ok0 && len(lines) > 0 {
			sm.dimension(sketch.Distance, lines[0].Pts[:2], v0.v, v0.expr)
		}
	case toolRect:
		if len(lines) >= 2 {
			if ok0 {
				sm.dimension(sketch.Distance, lines[0].Pts[:2], v0.v, v0.expr)
			}
			if ok1 {
				sm.dimension(sketch.Distance, lines[1].Pts[:2], v1.v, v1.expr)
			}
		}
	case toolCircle:
		if circle != nil {
			sm.dimension(sketch.Diameter, []int{circle.ID}, v0.v, v0.expr)
		}
	}
}

// dimension adds a dimension of value v, typed as ex.
func (sm *sketchMode) dimension(k sketch.ConKind, ids []int, v float64, ex string) {
	s := sm.item.S
	c, err := s.AddConstraint(k, ids, math.NaN())
	if err != nil {
		sm.err(err)
		return
	}
	if err := s.SetValue(c.ID, v, ex); err != nil {
		sm.err(err)
	}
	sm.changed()
}

// drawTyped draws the typed sizes' box by the cursor.
func (sm *sketchMode) drawTyped(a *App, dl *imgui.DrawList) {
	fields := sm.typedFields()
	if !sm.typed.on || len(fields) == 0 {
		return
	}
	h := imgui.TextLineHeight() + 8
	text := func(i int) string {
		if i == sm.typed.field {
			return sm.typed.buf[i] + "|"
		}
		return sm.typed.buf[i]
	}
	valueW := func(i int) float32 { return float32(math.Max(float64(imgui.CalcTextSize(text(i)).X)+12, 64)) }
	total := float32(0)
	for i, name := range fields {
		total += imgui.CalcTextSize(name).X + 8 + valueW(i) + 14
	}
	// by the cursor, kept inside the viewport
	at := vadd(vadd(a.vp.pos, a.vp.mouse), imgui.Vec2{X: 18, Y: 18})
	at.X = min(at.X, a.vp.pos.X+a.vp.size.X-total-6)
	at.Y = min(at.Y, a.vp.pos.Y+a.vp.size.Y-h-32)
	x := at.X
	for i, name := range fields {
		lw := imgui.CalcTextSize(name).X
		txt := text(i)
		vw := valueW(i)
		dl.AddRectFilledV(imgui.Vec2{X: x - 4, Y: at.Y - 2}, imgui.Vec2{X: x + lw + 8 + vw + 4, Y: at.Y + h + 2}, u32(1, 1, 1, 0.92), 5, 0)
		dl.AddTextVec2(imgui.Vec2{X: x, Y: at.Y + 4}, u32(0.3, 0.32, 0.36, 1), name)
		bx := x + lw + 8
		border := u32(0.7, 0.72, 0.76, 1)
		if i == sm.typed.field {
			border = accentU32(1)
		}
		dl.AddRectFilledV(imgui.Vec2{X: bx, Y: at.Y}, imgui.Vec2{X: bx + vw, Y: at.Y + h}, u32(1, 1, 1, 1), 3, 0)
		dl.AddRectV(imgui.Vec2{X: bx, Y: at.Y}, imgui.Vec2{X: bx + vw, Y: at.Y + h}, border, 3, 1.4, 0)
		ink := u32(0.1, 0.12, 0.16, 1)
		if _, ok := sm.typedValue(a, i); !ok && strings.TrimSpace(sm.typed.buf[i]) != "" {
			ink = u32(0.8, 0.1, 0.1, 1)
		}
		dl.AddTextVec2(imgui.Vec2{X: bx + 6, Y: at.Y + 4}, ink, txt)
		x = bx + vw + 14
	}
	hint := "Enter draws it"
	if len(fields) > 1 {
		hint = "Tab: " + strings.ToLower(fields[(sm.typed.field+1)%len(fields)]) + " · " + hint
	}
	hint += " · Esc"
	hw := imgui.CalcTextSize(hint).X
	dl.AddRectFilledV(imgui.Vec2{X: at.X - 4, Y: at.Y + h + 4}, imgui.Vec2{X: at.X + hw + 4, Y: at.Y + h + 8 + imgui.TextLineHeight()}, u32(1, 1, 1, 0.8), 4, 0)
	dl.AddTextVec2(imgui.Vec2{X: at.X, Y: at.Y + h + 6}, u32(0.35, 0.37, 0.42, 1), hint)
}
