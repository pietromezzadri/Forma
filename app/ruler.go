package app

import (
	"fmt"
	"math"
	"strings"

	imgui "github.com/AllenDang/cimgui-go/imgui"

	"forma/brep"
	"forma/doc"
	"forma/geom"
	"forma/ui"
)

// The ruler: two clicks in the view measure the distance between them and
// keep it on show, drawn as a dimension line with its length. Its ends snap
// to vertices, the ends and middles of edges, the centres of round edges
// (Ctrl: a point on the rim instead), points on faces and, off the model,
// the ground (the XY plane). With Shift the second end keeps to the axis
// the first one is furthest along from it. Rulers are kept in the design
// (saved, undone like any change); a click on a ruler's length picks it
// and Del takes it away.

const icRuler = 0xf547 // ruler-horizontal

type rulerTool struct {
	on    bool
	first *geom.Vec3 // the first end, once clicked
	snap  rulerSnap  // where a click would put an end now
	sel   int        // the picked ruler
	hot   int        // the ruler whose label is under the cursor
	hide  bool       // rulers not shown
	ate   bool       // the press was the ruler's: so is the release
	// label boxes drawn this frame, for picking them
	boxes map[int][2]imgui.Vec2
}

type rulerSnap struct {
	ok   bool
	p    geom.Vec3
	what string // "vertex", "midpoint", "centre", "on edge", "on face", "ground"
}

func (a *App) registerRulerCommands(c *Commands) {
	c.add(&Command{ID: "inspect.ruler", Label: "Ruler: measure between two points and keep it shown", Group: "Inspect",
		Shortcut: "M", Icon: icRuler,
		Enabled: func() bool { return a.sk == nil && a.dw == nil },
		Run:     func(arg string) { a.rulerCommand(arg) }})
	c.add(&Command{ID: "view.rulers", Label: "Show rulers", Group: "View", Icon: icRuler,
		Run: func(string) { a.ruler.hide = !a.ruler.hide }})
	c.add(&Command{ID: "inspect.keepmeasure", Label: "Keep the measured distance as a ruler", Group: "Inspect", Icon: icRuler,
		Enabled: func() bool { _, _, ok := a.measuredEnds(); return a.sk == nil && ok },
		Run: func(string) {
			if p, q, ok := a.measuredEnds(); ok {
				a.addRuler(p, q)
			}
		}})
}

// rulerCommand: "" turns the tool on or off; "on", "off"; "clear" takes
// every ruler away; "x,y,z:x,y,z" adds one (for scripts).
func (a *App) rulerCommand(arg string) {
	t := &a.ruler
	switch arg {
	case "":
		t.on = !t.on
	case "on":
		t.on = true
	case "off":
		t.on = false
	case "clear":
		if len(a.doc.D.Rulers) > 0 {
			a.doc.D.RemoveRuler(0)
			a.doc.hist.Push(a.doc.D)
		}
		t.sel = 0
		return
	default:
		ends := strings.Split(arg, ":")
		if len(ends) == 2 {
			p, q := floats(ends[0]), floats(ends[1])
			if len(p) == 3 && len(q) == 3 {
				a.addRuler(geom.V3(p[0], p[1], p[2]), geom.V3(q[0], q[1], q[2]))
			}
		}
		return
	}
	t.first = nil
	if t.on {
		t.hide = false
		a.sel = a.sel[:0]
		a.browserSel, a.multi = 0, nil
	}
}

func (a *App) addRuler(p, q geom.Vec3) {
	if p.Dist(q) < 1e-9 {
		return
	}
	a.doc.D.AddRuler(p, q)
	a.doc.hist.Push(a.doc.D)
	a.ruler.hide = false
}

// rulerSnapAt finds where an end would go under the cursor.
func (a *App) rulerSnapAt() rulerSnap {
	vp := &a.vp
	if !vp.hovered {
		return rulerSnap{}
	}
	ctrl := imgui.CurrentIO().KeyCtrl()
	mouse := vadd(vp.pos, vp.mouse)
	near := func(p geom.Vec3) bool {
		s, ok := a.toScreen(p)
		return ok && vlen(vsub(s, mouse)) < 12
	}
	switch a.hover.Kind {
	case KindVertex:
		if _, v := a.refVertex(a.hover); v != nil {
			return rulerSnap{true, v.P, "vertex"}
		}
	case KindEdge:
		if _, e := a.refEdge(a.hover); e != nil {
			if c, ok := e.Curve.(geom.Circle); ok && !ctrl {
				return rulerSnap{true, c.F.O, "centre"}
			}
			p := a.nearestOnEdge(e)
			ends := []rulerSnap{{true, e.Verts[0].P, "vertex"}, {true, e.Verts[1].P, "vertex"},
				{true, e.Curve.Eval((e.T0 + e.T1) / 2), "midpoint"}}
			if !ctrl {
				for _, s := range ends {
					if near(s.p) {
						return s
					}
				}
			}
			return rulerSnap{true, p, "on edge"}
		}
	case KindFace:
		if _, f := a.refFace(a.hover); f != nil && vp.hasCursor {
			if fr, ok := doc.PlaneOf(f); ok {
				if p, ok := a.rayPlane(fr); ok {
					return rulerSnap{true, p, "on face"}
				}
			}
			u, v := f.Surf.Project(vp.cursor3)
			return rulerSnap{true, f.Surf.Eval(u, v), "on face"}
		}
	case KindNone:
		if p, ok := a.rayPlane(geom.World); ok {
			return rulerSnap{true, p, "ground"}
		}
	}
	return rulerSnap{}
}

// nearestOnEdge is the point of e nearest the cursor's ray.
func (a *App) nearestOnEdge(e *brep.Edge) geom.Vec3 {
	o, d := a.mouseRay()
	rayDist := func(p geom.Vec3) float64 {
		w := p.Sub(o)
		return w.Sub(d.Scale(w.Dot(d))).Len()
	}
	const n = 96
	best, bt := math.Inf(1), e.T0
	for i := 0; i <= n; i++ {
		t := e.T0 + (e.T1-e.T0)*float64(i)/n
		if r := rayDist(e.Curve.Eval(t)); r < best {
			best, bt = r, t
		}
	}
	// a few halvings round the best sample
	h := (e.T1 - e.T0) / n
	for k := 0; k < 20; k++ {
		h /= 2
		for _, t := range []float64{bt - h, bt + h} {
			if (t-e.T0)*(t-e.T1) > 0 {
				continue
			}
			if r := rayDist(e.Curve.Eval(t)); r < best {
				best, bt = r, t
			}
		}
	}
	return e.Curve.Eval(bt)
}

// alongAxis keeps q to the axis from p it is furthest along (Shift).
func alongAxis(p, q geom.Vec3) geom.Vec3 {
	d := q.Sub(p)
	ax, ay, az := math.Abs(d.X), math.Abs(d.Y), math.Abs(d.Z)
	switch {
	case ax >= ay && ax >= az:
		return geom.V3(q.X, p.Y, p.Z)
	case ay >= az:
		return geom.V3(p.X, q.Y, p.Z)
	}
	return geom.V3(p.X, p.Y, q.Z)
}

// rulerEnd is where a click puts the next end now.
func (a *App) rulerEnd() (geom.Vec3, bool) {
	t := &a.ruler
	if !t.snap.ok {
		return geom.Vec3{}, false
	}
	p := t.snap.p
	if t.first != nil && imgui.CurrentIO().KeyShift() {
		p = alongAxis(*t.first, p)
	}
	return p, true
}

// rulerPress takes a left press that is the ruler's: on a ruler's label
// (picking it), or anywhere while the tool is on (an end).
func (a *App) rulerPress() bool {
	t := &a.ruler
	if a.sk != nil {
		return false
	}
	if t.hot != 0 {
		t.sel, t.ate = t.hot, true
		a.sel = a.sel[:0]
		return true
	}
	if !t.on {
		t.sel = 0
		return false
	}
	t.ate = true
	p, ok := a.rulerEnd()
	if !ok {
		return true
	}
	if t.first == nil {
		t.first = &p
		return true
	}
	a.addRuler(*t.first, p)
	t.first = nil
	return true
}

// rulerRelease swallows the release of a press the ruler took.
func (a *App) rulerRelease() bool {
	if a.ruler.ate {
		a.ruler.ate = false
		return true
	}
	return false
}

// rulerEscape: the end being placed, then the picked ruler, then the tool.
func (a *App) rulerEscape() bool {
	t := &a.ruler
	switch {
	case a.sk != nil:
		return false
	case t.first != nil:
		t.first = nil
	case t.sel != 0:
		t.sel = 0
	case t.on:
		t.on = false
	default:
		return false
	}
	return true
}

// rulerDelete takes the picked ruler away.
func (a *App) rulerDelete() bool {
	t := &a.ruler
	if a.sk != nil || t.sel == 0 || a.doc.D.Ruler(t.sel) == nil {
		return false
	}
	a.doc.D.RemoveRuler(t.sel)
	a.doc.hist.Push(a.doc.D)
	t.sel = 0
	return true
}

var (
	rulerInk  = func() uint32 { return u32(0.55, 0.16, 0.05, 1) }
	rulerPick = func() uint32 { return accentU32(1) }
)

// drawRulers draws the kept rulers, the one being placed and the snap.
func (a *App) drawRulers(dl *imgui.DrawList) {
	t := &a.ruler
	if a.sk != nil {
		t.on, t.first = false, nil
	}
	if t.sel != 0 && a.doc.D.Ruler(t.sel) == nil {
		t.sel = 0
	}
	t.boxes = map[int][2]imgui.Vec2{}
	mouse := vadd(a.vp.pos, a.vp.mouse)
	hot := 0
	if !t.hide && a.sk == nil {
		for _, r := range a.doc.D.Rulers {
			p, q := r.Ends()
			col := rulerInk()
			if r.ID == t.sel {
				col = rulerPick()
			}
			if box, ok := a.drawRulerLine(dl, p, q, col, r.ID == t.sel); ok {
				t.boxes[r.ID] = box
				if a.vp.hovered && mouse.X >= box[0].X && mouse.X <= box[1].X && mouse.Y >= box[0].Y && mouse.Y <= box[1].Y {
					hot = r.ID
				}
			}
		}
	}
	t.hot = hot
	if !t.on {
		t.snap = rulerSnap{}
		return
	}
	t.snap = a.rulerSnapAt()
	end, ok := a.rulerEnd()
	if t.first != nil {
		if ok {
			a.drawRulerLine(dl, *t.first, end, rulerPick(), true)
		} else if s, ok := a.toScreen(*t.first); ok {
			dl.AddCircleFilled(s, 4, rulerPick())
		}
	}
	if ok && hot == 0 {
		if s, ok := a.toScreen(end); ok {
			dl.AddCircleFilled(s, 5, rulerPick())
			dl.AddCircleV(s, 5, u32(0.1, 0.1, 0.1, 0.9), 16, 1.5)
			what := t.snap.what
			if t.first != nil && imgui.CurrentIO().KeyShift() {
				what += " · along an axis"
			}
			dl.AddTextVec2(vadd(s, imgui.Vec2{X: 10, Y: 6}), u32(0.15, 0.17, 0.22, 0.9), what)
		}
	}
}

// drawRulerLine draws a ruler from p to q with its length on a label, and
// gives back the label's box. Picked, it also shows how far along X, Y and Z.
func (a *App) drawRulerLine(dl *imgui.DrawList, p, q geom.Vec3, col uint32, picked bool) ([2]imgui.Vec2, bool) {
	P, ok1 := a.toScreen(p)
	Q, ok2 := a.toScreen(q)
	if !ok1 || !ok2 {
		return [2]imgui.Vec2{}, false
	}
	dl.AddLineArgs(P, Q, col, 2)
	n := vperp(vnorm(vsub(Q, P)))
	for _, s := range []imgui.Vec2{P, Q} {
		dl.AddLineArgs(vadd(s, vscale(n, 7)), vsub(s, vscale(n, 7)), col, 2)
		dl.AddCircleFilled(s, 3, col)
	}
	d := q.Sub(p)
	label := fmtLen(d.Len()) + " mm"
	lines := []string{label}
	if picked {
		lines = append(lines, fmt.Sprintf("X %s · Y %s · Z %s", fmtLen(d.X), fmtLen(d.Y), fmtLen(d.Z)))
	}
	text := strings.Join(lines, "\n")
	ts := imgui.CalcTextSize(text)
	mid := vscale(vadd(P, Q), 0.5)
	lo := vsub(mid, imgui.Vec2{X: ts.X/2 + 6, Y: ts.Y/2 + 3})
	hi := vadd(mid, imgui.Vec2{X: ts.X/2 + 6, Y: ts.Y/2 + 3})
	dl.AddRectFilledV(lo, hi, u32(1, 1, 1, 0.93), 4, 0)
	dl.AddRectV(lo, hi, col, 4, 1.5, 0)
	dl.AddTextVec2(vadd(lo, imgui.Vec2{X: 6, Y: 3}), u32(0.1, 0.12, 0.16, 1), text)
	return [2]imgui.Vec2{lo, hi}, true
}

// rulerPanel is a small window over the view while the tool is on: what
// to do, and the rulers kept.
func (a *App) rulerPanel() {
	t := &a.ruler
	if !t.on || a.sk != nil {
		return
	}
	vp := &a.vp
	y := vp.pos.Y + 10
	if a.section.on {
		y += 44
	}
	imgui.SetNextWindowPosV(imgui.Vec2{X: vp.pos.X + 10, Y: y}, imgui.CondAlways, imgui.Vec2{})
	imgui.SetNextWindowBgAlpha(0.9)
	flags := imgui.WindowFlagsNoDecoration | imgui.WindowFlagsAlwaysAutoResize | imgui.WindowFlagsNoSavedSettings | imgui.WindowFlagsNoFocusOnAppearing | imgui.WindowFlagsNoMove
	if imgui.BeginV("##ruler", nil, flags) {
		imgui.TextUnformatted(ui.Icon(icRuler, "Ruler"))
		imgui.SameLine()
		if t.first == nil {
			imgui.TextDisabled("click the first point")
		} else {
			imgui.TextDisabled("click the second point (Shift: along an axis)")
		}
		imgui.TextDisabled("Snaps to vertices, edge ends and middles, round edges' centres\n(Ctrl: on the edge), faces and the ground. Esc: done.")
		if len(a.doc.D.Rulers) > 0 {
			imgui.Separator()
			del := 0
			for i, r := range a.doc.D.Rulers {
				imgui.PushIDInt(int32(r.ID))
				if imgui.SelectableBoolV(fmt.Sprintf("%d   %s mm", i+1, fmtLen(r.Length())), r.ID == t.sel, 0, imgui.Vec2{X: 160}) {
					t.sel = r.ID
				}
				imgui.SameLine()
				if imgui.SmallButton(ui.Icon(ui.FaTrash, "")) {
					del = r.ID
				}
				imgui.PopID()
			}
			if del != 0 {
				a.doc.D.RemoveRuler(del)
				a.doc.hist.Push(a.doc.D)
			}
			if imgui.SmallButton("Clear all") {
				a.rulerCommand("clear")
			}
			a.markItem("btn:ruler.clear")
			imgui.SameLine()
		}
		if imgui.SmallButton("Done") {
			t.on, t.first = false, nil
		}
		a.markItem("btn:ruler.done")
	}
	imgui.End()
}

// measuredEnds are the two points the selection's distance runs between
// (two selected things), for keeping it as a ruler.
func (a *App) measuredEnds() (geom.Vec3, geom.Vec3, bool) {
	if len(a.sel) != 2 {
		return geom.Vec3{}, geom.Vec3{}, false
	}
	a.measureLines()
	return a.measP, a.measQ, a.measOK
}
