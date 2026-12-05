package doc

// The gear-lift deck box (M23), after the deck boxes whose two lid halves
// swing out to the sides and lift the deck between them: each half turns on
// pins at the base's top corners and carries a gear sector on each end;
// the sectors mesh with racks on the deck's tray, which slides up and down
// in the base, out through slots in its front and back walls. Every piece
// is a solid to print — the base, the tray, the two lid halves and four
// pins — and in a motion study the lids lift the tray by their teeth alone
// (dyn/teeth.go): open one and the rack turns the other out with it.

import (
	"fmt"
	"math"

	"forma/geom"
)

// gearBox is the gear-lift box's sizes (mm). Its middle is x = y = 0, the
// floor z = 0; x across the cards, y through the deck, z up.
type gearBox struct {
	deckW, deckT, deckH float64 // the deck: across, thick, tall
	clear               float64 // between sliding faces
	wall, trayWall      float64
	baseH, trayH        float64
	module, pressure    float64
	teeth               int     // a whole gear's: the pitch radius is module·teeth/2
	backlash            float64 // off each tooth (printing clearance)
	gearT, cheekGap     float64 // the gears' thickness; between the base and a lid's cheek
	lift                float64 // the lids open this far (°)
	pin                 float64 // pin diameter
}

func defaultGearBox() gearBox {
	return gearBox{deckW: 67, deckT: 36, deckH: 92, clear: 0.4, wall: 2.4, trayWall: 1.6,
		baseH: 50, trayH: 70, module: 2, pressure: 25, teeth: 12, backlash: 0.15,
		gearT: 4, cheekGap: 0.4, lift: 100, pin: 3}
}

// gearBoxBuilder makes the solids, keeping each piece one body.
type gearBoxBuilder struct{ d *Document }

func (g gearBoxBuilder) box(name string, x0, y0, z0, x1, y1, z1 float64) *Feature {
	return exBox(g.d, name, x0, y0, z0, x1-x0, y1-y0, z1-z0, "")
}

// cylY is a cylinder along Y from y0 to y1 about (x, z).
func (g gearBoxBuilder) cylY(name string, r, x, z, y0, y1 float64) *Feature {
	c := g.d.Insert(NewPrim(KCylinder))
	c.Name = name
	c.Inputs["Radius"], c.Inputs["Height"] = num(r), num(y1-y0)
	c.Inputs["X"], c.Inputs["Y"], c.Inputs["Z"] = num(x), num(y0), num(z)
	mv := g.d.Insert(NewMove([]int{BodyKey(c.ID, 0)}, geom.V3(x, y0, z)))
	mv.Name = name + " (along Y)"
	mv.Inputs["Rotate X"] = "-90" // +Z to +Y about its foot
	return c
}

// combine joins (or cuts) tools into target.
func (g gearBoxBuilder) combine(op, name string, target *Feature, tools ...*Feature) *Feature {
	keys := make([]int, len(tools))
	for i, t := range tools {
		keys[i] = BodyKey(t.ID, 0)
	}
	c := g.d.Insert(NewCombine(BodyKey(target.ID, 0), keys))
	c.Name = name
	c.Inputs["Operation"] = op
	return c
}

// MotionGearLiftBox is the gear-lift deck box for a deck of 60 sleeved
// cards: its right lid half is driven open to 100°, its gear sectors lift
// the tray 21 mm by the racks, and the racks turn the left half out with it.
func MotionGearLiftBox() *Document { return defaultGearBox().build() }

func (p gearBox) build() *Document {
	d := New()
	g := gearBoxBuilder{d}
	rp := p.module * float64(p.teeth) / 2
	pitch := math.Pi * p.module

	// the tray: round the deck with the clearance, floor and walls
	tx, ty := p.deckW/2+p.clear/2+p.trayWall, p.deckT/2+p.clear/2+p.trayWall
	floor := p.wall - 0.4 // the base's floor is a little thinner than its walls
	tz0 := floor
	tray := g.box("Tray", -tx, -ty, tz0, tx, ty, tz0+p.trayH)
	pocket := g.box("Tray pocket", -tx+p.trayWall, -ty+p.trayWall, tz0+p.trayWall, tx-p.trayWall, ty-p.trayWall, tz0+p.trayH+1)
	g.combine("Cut", "Tray hollowed", tray, pocket)

	// the base: round the tray with the clearance
	bx, by := tx+p.clear+p.wall, ty+p.clear+p.wall
	base := g.box("Base", -bx, -by, 0, bx, by, p.baseH)
	cavity := g.box("Base cavity", -bx+p.wall, -by+p.wall, floor, bx-p.wall, by-p.wall, p.baseH+1)
	g.combine("Cut", "Base hollowed", base, cavity)

	// where the pieces stand: the pins at the base's top corners, the racks'
	// pitch lines rp inside them, the cheeks outside the base's ends
	px, pz := bx, p.baseH
	rx := px - rp
	c0, c1 := by+p.cheekGap, by+p.cheekGap+p.gearT // a cheek's y span (front: negated)
	ztop := tz0 + p.trayWall + p.deckH + 2.5 + p.wall
	// rack: a gear tooth stands level with the pins, between the rack's top
	// two teeth, so both its flanks are in the teeth's reach from the start
	// (a sector meeting the rack off it would first strike a tooth's tip);
	// enough teeth below for the lift, the top end clear of the cheek above
	nTeeth := 5
	rz0 := pz + pitch/2 - (float64(nTeeth)-0.5)*pitch
	rackTop := rz0 + float64(nTeeth)*pitch
	cheekZ := rackTop + 1.1
	rootX := rx - 1.25*p.module              // the rack's roots
	base3 := 3.0                             // solid under them
	web0, web1 := rootX-base3+0.4, rootX-0.6 // inside the rack's solid base, no faces shared

	// the tray's racks, on webs out through the base's walls
	var trayParts []*Feature
	var baseCuts []*Feature
	for _, side := range []float64{1, -1} { // right, left
		for _, end := range []float64{-1, 1} { // front, back
			name := map[float64]string{1: "right", -1: "left"}[side] + " " + map[float64]string{-1: "front", 1: "back"}[end]
			yc := end * (c0 + c1) / 2
			r := d.Insert(NewPrim(KRack))
			r.Name = "Rack " + name
			r.Inputs["Module"], r.Inputs["Teeth"], r.Inputs["Width"], r.Inputs["Base"] = num(p.module), fmt.Sprint(nTeeth), num(p.gearT), num(base3)
			r.Inputs["Pressure angle"], r.Inputs["Backlash"] = num(p.pressure), num(p.backlash)
			r.Inputs["Along"] = "Z"
			r.Inputs["Teeth toward"] = map[float64]string{1: "X", -1: "-X"}[side]
			r.Inputs["X"], r.Inputs["Y"], r.Inputs["Z"] = num(side*rx), num(yc), num(rz0)
			// the web: from the rack's back to inside the tray's wall
			wy0, wy1 := ty-0.5, c1-0.2
			lo, hi := side*web0, side*web1
			if lo > hi {
				lo, hi = hi, lo
			}
			var w *Feature
			if end < 0 {
				w = g.box("Web "+name, lo, -wy1, rz0+0.3, hi, -wy0, rackTop-0.3)
			} else {
				w = g.box("Web "+name, lo, wy0, rz0+0.3, hi, wy1, rackTop-0.3)
			}
			trayParts = append(trayParts, r, w)
			// the slot it runs in
			sy0, sy1 := by-p.wall-0.5, by+0.5
			var s *Feature
			if end < 0 {
				s = g.box("Slot "+name, lo-p.clear, -sy1, rz0+0.3-0.5, hi+p.clear, -sy0, p.baseH+1)
			} else {
				s = g.box("Slot "+name, lo-p.clear, sy0, rz0+0.3-0.5, hi+p.clear, sy1, p.baseH+1)
			}
			baseCuts = append(baseCuts, s)
		}
	}
	g.combine("Join", "Tray with its racks", tray, trayParts...)

	// the base's bosses round the pins, in its end walls, and the holes
	var bosses, holes []*Feature
	for _, side := range []float64{1, -1} {
		for _, end := range []float64{-1, 1} {
			// standing 0.2 out of the wall (no face shared with it), not
			// quite through it
			y0, y1 := by-p.wall+0.3, by+0.2
			if end < 0 {
				y0, y1 = -by-0.2, -by+p.wall-0.3
			}
			bosses = append(bosses, g.cylY("Boss", 5, side*px, pz, y0, y1))
			holes = append(holes, g.cylY("Pin hole", p.pin/2+0.15, side*px, pz, y0-0.1, y1+0.1))
		}
	}
	g.combine("Join", "Base bosses", base, bosses...)
	g.combine("Cut", "Base slots and pin holes", base, append(baseCuts, holes...)...)

	// the lid halves
	var lids [2]*Feature
	for i, side := range []float64{1, -1} {
		name := map[float64]string{1: "Right lid", -1: "Left lid"}[side]
		x0, x1 := 0.2, px
		if side < 0 {
			x0, x1 = -px, -0.2
		}
		// the gears stand 0.2 proud of the cheeks each side: no face shared
		cw := c1 - 0.2
		top := g.box(name, x0, -cw, ztop-p.wall, x1, cw, ztop)
		ow0, ow1 := px-p.wall, px
		if side < 0 {
			ow0, ow1 = -px, -px+p.wall
		}
		outer := g.box(name+" side", ow0, -cw, pz, ow1, cw, ztop)
		parts := []*Feature{outer}
		for _, end := range []float64{-1, 1} {
			ya, yb := c0, c1
			if end < 0 {
				ya, yb = -c1, -c0
			}
			parts = append(parts, g.box(name+" cheek", x0, ya+0.2, cheekZ, x1, yb-0.2, ztop))
			gear := d.Insert(NewPrim(KGear))
			gear.Name = name + " gear " + map[float64]string{-1: "front", 1: "back"}[end]
			gear.Inputs["Module"], gear.Inputs["Teeth"], gear.Inputs["Thickness"] = num(p.module), fmt.Sprint(p.teeth), num(p.gearT)
			gear.Inputs["Pressure angle"], gear.Inputs["Backlash"] = num(p.pressure), num(p.backlash)
			gear.Inputs["Bore"] = "0"
			// angles from +Z toward +X about Y: the rack lies at 270° from the
			// right pins (90° from the left); a tooth faces it, and the teeth
			// that come to it as the half opens lie below
			step := 360 / float64(p.teeth)
			if side > 0 {
				gear.Inputs["Phase"] = num(270 - 4*step)
			} else {
				gear.Inputs["Phase"] = num(90)
			}
			gear.Inputs["Segment"] = num(5 * step)
			gear.Inputs["Axis"] = "Y"
			gear.Inputs["X"], gear.Inputs["Y"], gear.Inputs["Z"] = num(side*px), num(ya), num(pz)
			parts = append(parts, gear)
		}
		g.combine("Join", name+" assembled", top, parts...)
		var cuts []*Feature
		// round the base's bosses (coaxial with the half's turning) and
		// the pins' hole through the cheeks
		for _, end := range []float64{-1, 1} {
			// (into the gear's inner face a little: no face shared with it)
			y0, y1 := by-p.wall-p.clear, c0+0.5
			if end < 0 {
				y0, y1 = -c0-0.5, -by+p.wall+p.clear
			}
			cuts = append(cuts, g.cylY(name+" boss clearance", 5+p.clear, side*px, pz, y0, y1))
			cuts = append(cuts, g.cylY(name+" pin hole", p.pin/2, side*px, pz, map[bool]float64{true: -c1 - 0.1, false: c0 - 0.1}[end < 0],
				map[bool]float64{true: -c0 + 0.1, false: c1 + 0.1}[end < 0]))
		}
		g.combine("Cut", name+" pin holes", top, cuts...)
		lids[i] = top
	}

	// the pins: a head outside each cheek, through the gear into the boss
	var pins []*Feature
	for _, side := range []float64{1, -1} {
		for _, end := range []float64{-1, 1} {
			var shaft, head *Feature
			if end < 0 {
				shaft = g.cylY("Pin", p.pin/2, side*px, pz, -c1, -by+p.wall-0.2)
				head = g.cylY("Pin head", p.pin, side*px, pz, -c1-1.5, -c1)
			} else {
				shaft = g.cylY("Pin", p.pin/2, side*px, pz, by-p.wall+0.2, c1)
				head = g.cylY("Pin head", p.pin, side*px, pz, c1, c1+1.5)
			}
			g.combine("Join", "Pin made", shaft, head)
			pins = append(pins, shaft)
		}
	}

	// the deck itself (not printed)
	cards := g.box("Cards", -p.deckW/2, -p.deckT/2, tz0+p.trayWall, p.deckW/2, p.deckT/2, tz0+p.trayWall+p.deckH)
	cards.NoPrint = true
	for f, c := range map[*Feature]string{base: "#5b6470", tray: "#8a929c", lids[0]: "#5b6470", lids[1]: "#5b6470", cards: "#b8312f"} {
		f.Color = c
	}
	for _, pn := range pins {
		pn.Color = "#c8b560"
	}
	d.Regenerate()

	up := geom.ZAxis
	slide := frameJoint(d, base, tray, "Slider", geom.V3(0, 0, tz0), up, geom.XAxis)
	slide.Name = "Tray slide"
	slide.Inputs["Distance min"], slide.Inputs["Distance max"] = "0", num(p.baseH-20)
	slide.Inputs["Damping"] = "0.002"
	frameJoint(d, tray, cards, "Rigid", geom.V3(0, 0, tz0+p.trayWall), up, geom.XAxis).Name = "Deck in the tray"
	var hinges [2]*Feature
	for i, side := range []float64{1, -1} {
		// opening turns the right half about +Y, the left about −Y
		h := frameJoint(d, base, lids[i], "Revolute", geom.V3(side*px, 0, pz), geom.YAxis.Scale(side), geom.XAxis)
		h.Name = map[float64]string{1: "Right hinge", -1: "Left hinge"}[side]
		h.Inputs["Angle min"], h.Inputs["Angle max"] = "0", num(p.lift)
		h.Inputs["Friction"] = "1"
		hinges[i] = h
	}
	hinges[0].Inputs["Drive"] = "Position"
	hinges[0].Inputs["Drive value"] = num(p.lift)
	hinges[0].Inputs["Drive speed"] = "60"
	hinges[0].Inputs["Drive force"] = "800"
	for i, pn := range pins {
		lid := lids[0]
		if i >= 2 {
			lid = lids[1]
		}
		frameJoint(d, lid, pn, "Rigid", geom.V3(0, 0, pz), up, geom.XAxis).Name = "Pin in " + lid.Name
	}
	d.Regenerate()
	return d
}
