package doc

// The hinged deck box with magnets (M23), after the printed deck boxes
// whose lid turns on a pin through knuckles along the back and shuts on a
// pair of magnets: the base's two knuckles stand at the back corners, the
// lid's one between them, a length of 1.75 mm filament goes through all
// three as the pin; a lip under the lid keeps it square on the base, and the
// thick front wall and the lid above it hold 6 × 2 mm magnets in pockets at
// the corners. Base and lid are printed; the filament and magnets are pressed in.

import "forma/geom"

// hingedBox is the hinged box's sizes (mm). Its middle is x = y = 0, the
// floor z = 0; x across the cards, y through the deck (the hinge behind,
// +y), z up.
type hingedBox struct {
	deckW, deckT, deckH float64
	clear, wall         float64
	lidT                float64 // the lid's plate
	lipH, lipT          float64 // the lip under it, inside the base's walls
	magD, magH, magFit  float64 // the magnets and the room round them
	knuckleR, knuckleL  float64 // the knuckles' radius; the base's two are this long
	pin                 float64 // the pin: a length of filament this thick
	lift                float64 // the lid opens this far (°)
}

func defaultHingedBox() hingedBox {
	return hingedBox{deckW: 67, deckT: 36, deckH: 92, clear: 0.4, wall: 2.4, lidT: 3.6,
		lipH: 2.5, lipT: 1.2, magD: 6, magH: 2, magFit: 0.2, knuckleR: 3.6, knuckleL: 10, pin: 1.75, lift: 110}
}

// cylX is a cylinder along X from x0 to x1 about (y, z).
func (g gearBoxBuilder) cylX(name string, r, y, z, x0, x1 float64) *Feature {
	c := g.d.Insert(NewPrim(KCylinder))
	c.Name = name
	c.Inputs["Radius"], c.Inputs["Height"] = num(r), num(x1-x0)
	c.Inputs["X"], c.Inputs["Y"], c.Inputs["Z"] = num(x0), num(y), num(z)
	mv := g.d.Insert(NewMove([]int{BodyKey(c.ID, 0)}, geom.V3(x0, y, z)))
	mv.Name = name + " (along X)"
	mv.Inputs["Rotate Y"] = "90" // +Z to +X about its foot
	return c
}

// MotionHingedMagnetBox is the hinged deck box with magnet pockets: its lid
// is driven open to 105°, past upright, where it stays; let go short of
// upright it falls shut on its magnets' seats.
func MotionHingedMagnetBox() *Document { return defaultHingedBox().build() }

func (p hingedBox) build() *Document {
	d := New()
	g := gearBoxBuilder{d}
	ix, iy := p.deckW/2+p.clear, p.deckT/2+p.clear // the inside's half sizes
	floor := p.wall - 0.4
	baseH := floor + p.deckH + p.lipH + 0.5 // the cards' top under the lip
	bx, back := ix+p.wall, iy+p.wall
	fw := p.magD + p.magFit + 2*1.2 // the front wall, thick enough for a magnet
	front := -(iy + fw)

	base := g.box("Base", -bx, front, 0, bx, back, baseH)
	g.combine("Cut", "Base hollowed", base, g.box("Base cavity", -ix, -iy, floor, ix, iy, baseH+1))

	// the hinge's axis behind the back face, just under the rim: the
	// knuckles stay under the lid's top, which it is printed on, and the
	// lid swings up and back clear of the base
	r := p.knuckleR
	ay, az := back+r+p.clear, baseH-0.2
	edge := bx - 0.2
	var knuckles, holes []*Feature
	for _, s := range []float64{-1, 1} {
		// (in from the sides and each other by 0.2: no faces shared)
		x0, x1 := edge-p.knuckleL, edge
		if s < 0 {
			x0, x1 = -edge, -edge+p.knuckleL
		}
		knuckles = append(knuckles,
			g.cylX("Base knuckle", r, ay, az, x0, x1),
			// on a cheek out of the back wall, below the rim (its faces off
			// the knuckle's axis and ends)
			g.box("Knuckle cheek", x0+0.2, back-0.5, baseH-12, x1-0.2, ay+1, baseH-1.5))
		holes = append(holes, g.cylX("Pin hole", p.pin/2+0.1, ay, az, x0-0.1, x1+0.1))
	}
	// the magnets' pockets in the front wall's top, at the corners
	mr := (p.magD + p.magFit) / 2
	my := -(iy + fw/2)
	var pockets []*Feature
	for _, s := range []float64{-1, 1} {
		pockets = append(pockets, g.cylZ("Magnet pocket", mr, s*(bx-6), my, baseH-p.magH-p.magFit, baseH+1))
	}
	g.combine("Join", "Base knuckles", base, knuckles...)
	g.combine("Cut", "Base pin holes and magnet pockets", base, append(holes, pockets...)...)

	// the lid: a plate on the rim, the lip under it, its knuckle between
	// the base's on a web
	lid := g.box("Lid", -bx, front, baseH, bx, back, baseH+p.lidT)
	lx, ly := ix-p.clear, iy-p.clear
	lip := g.box("Lip", -lx, -ly, baseH-p.lipH, lx, ly, baseH+0.5)
	g.combine("Cut", "Lip hollowed", lip, g.box("Lip inside", -lx+p.lipT, -ly+p.lipT, baseH-p.lipH-1, lx-p.lipT, ly-p.lipT, baseH+1))
	kx := edge - p.knuckleL - p.clear
	web := g.box("Lid web", -kx+0.2, back-1, baseH+0.3, kx-0.2, ay, baseH+p.lidT-0.3)
	knuckle := g.cylX("Lid knuckle", r, ay, az, -kx, kx)
	g.combine("Join", "Lid with its lip and knuckle", lid, lip, web, knuckle)
	var lidCuts []*Feature
	for _, s := range []float64{-1, 1} {
		lidCuts = append(lidCuts, g.cylZ("Magnet pocket", mr, s*(bx-6), my, baseH-1, baseH+p.magH+p.magFit))
	}
	lidCuts = append(lidCuts, g.cylX("Pin hole", p.pin/2, ay, az, -kx-0.1, kx+0.1))
	g.combine("Cut", "Lid pin hole and magnet pockets", lid, lidCuts...)

	// the pin: filament pushed through, tight in the lid, free in the base
	pin := g.cylX("Pin", p.pin/2, ay, az, -edge, edge)
	pin.NoPrint = true

	cards := g.box("Cards", -p.deckW/2, -p.deckT/2, floor, p.deckW/2, p.deckT/2, floor+p.deckH)
	base.Color, lid.Color, pin.Color, cards.Color = "#3d6fa8", "#3d6fa8", "#c8b560", "#b8312f"
	cards.NoPrint = true
	d.Regenerate()

	// opening turns the lid's front up and over the back: about −X
	h := frameJoint(d, base, lid, "Revolute", geom.V3(0, ay, az), geom.XAxis.Scale(-1), geom.YAxis)
	h.Name = "Lid hinge"
	h.Inputs["Angle min"], h.Inputs["Angle max"] = "0", num(p.lift)
	h.Inputs["Friction"] = "0.5"
	h.Inputs["Drive"] = "Position"
	h.Inputs["Drive value"] = "105"
	h.Inputs["Drive speed"] = "60"
	h.Inputs["Drive force"] = "300"
	frameJoint(d, lid, pin, "Rigid", geom.V3(0, ay, az), geom.ZAxis, geom.XAxis).Name = "Pin in the lid"
	frameJoint(d, base, cards, "Rigid", geom.V3(0, 0, floor), geom.ZAxis, geom.XAxis).Name = "Deck in the box"
	d.Regenerate()
	return d
}

// cylZ is a cylinder along Z from z0 to z1 about (x, y).
func (g gearBoxBuilder) cylZ(name string, r, x, y, z0, z1 float64) *Feature {
	c := g.d.Insert(NewPrim(KCylinder))
	c.Name = name
	c.Inputs["Radius"], c.Inputs["Height"] = num(r), num(z1-z0)
	c.Inputs["X"], c.Inputs["Y"], c.Inputs["Z"] = num(x), num(y), num(z0)
	return c
}
