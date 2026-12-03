package doc

// Example designs for motion studies (M17), built in code: the
// spring-loaded deck box and a car run by its Arduino sketch. The examples
// in captures/data are written from these (tools/motionexamples), and the
// tests run them.

import (
	"forma/geom"
)

// frameRef is a joint end on a body of the design's own at a world frame.
func frameRef(f *Feature, o, z, x geom.Vec3) JointRef {
	fr := geom.FrameZ(o, z, x)
	return JointRef{Feature: f.ID, Key: BodyKey(f.ID, 0), Frame: &fr}
}

// frameJoint joins moving to fixed at one frame (flipped, so the two
// coincide and nothing moves until the joint's motion does).
func frameJoint(d *Document, fixed, moving *Feature, typ string, o, z, x geom.Vec3) *Feature {
	j := d.Insert(NewJoint(frameRef(fixed, o, z, x), frameRef(moving, o, z, x), typ))
	j.Inputs["Flip"] = "1"
	for _, kv := range MotionJointInputs {
		j.Inputs[kv[0]] = kv[1]
	}
	return j
}

func exBox(d *Document, name string, x0, y0, z0, w, dp, h float64, op string) *Feature {
	b := d.Insert(NewPrim(KBox))
	b.Name = name
	b.Inputs["X"], b.Inputs["Y"], b.Inputs["Z"] = num(x0), num(y0), num(z0)
	b.Inputs["Width"], b.Inputs["Depth"], b.Inputs["Height"] = num(w), num(dp), num(h)
	if op != "" {
		b.Inputs["Operation"] = op
	}
	return b
}

// MotionDeckBox is a box for a deck of cards whose lid, opened, lets a
// spring push the deck up: a 3 mm box, a lid hinged along its back edge, a
// platform on a spring-loaded slider with the deck on it. Closed, the deck
// presses on the lid; the lid's drive opens it to 105° at 60°/s, and the
// platform rises until the deck stands 24 mm out of the box.
func MotionDeckBox() *Document {
	d := New()
	shell := exBox(d, "Box", -37, -49.5, 0, 74, 99, 40, "")
	exBox(d, "Pocket", -34, -46.5, 3, 68, 93, 40, "Cut")
	plat := exBox(d, "Platform", -33, -45.5, 20, 66, 91, 4, "")
	cards := exBox(d, "Cards", -31.5, -44, 24, 63, 88, 16, "")
	lid := exBox(d, "Lid", -37, -49.5, 40, 74, 99, 3, "")
	for f, c := range map[*Feature]string{shell: "#c9b38a", plat: "#7a8fa6", cards: "#b8312f", lid: "#c9b38a"} {
		f.Color = c
	}
	d.Regenerate()

	up := geom.ZAxis
	slide := frameJoint(d, shell, plat, "Slider", geom.V3(0, 0, 20), up, geom.XAxis)
	slide.Name = "Lift"
	slide.Inputs["Distance min"], slide.Inputs["Distance max"] = "-17", "24"
	slide.Inputs["Spring"] = "0.06"    // N/mm
	slide.Inputs["Spring free"] = "60" // mm: compressed 60 mm when closed (3.6 N)
	slide.Inputs["Damping"] = "0.003"  // N·s/mm
	frameJoint(d, plat, cards, "Rigid", geom.V3(0, 0, 24), up, geom.XAxis).Name = "Deck on the platform"
	hinge := frameJoint(d, shell, lid, "Revolute", geom.V3(0, 49.5, 40), geom.XAxis.Neg(), geom.YAxis)
	hinge.Name = "Hinge"
	hinge.Inputs["Angle min"], hinge.Inputs["Angle max"] = "0", "110"
	hinge.Inputs["Drive"] = "Position"
	hinge.Inputs["Drive value"] = "105" // °
	hinge.Inputs["Drive speed"] = "60"  // °/s
	hinge.Inputs["Drive force"] = "400" // N·mm
	d.Regenerate()
	return d
}

// MotionCar is a car on four wheels, the rear two each on a TT gear motor
// behind a TB6612, run by firmware (the motor test sketch: half speed
// forward for a second, then full speed back): it drives on the floor.
func MotionCar(firmware string) *Document {
	d := New()
	d.Motion = &MotionSettings{LooseFall: true}
	chassis := exBox(d, "Chassis", -70, -45, 24, 140, 90, 6, "")
	chassis.Color = "#3f6e9e"
	d.Regenerate()
	type wheel struct {
		name string
		x, y float64
	}
	wheels := []wheel{{"Rear left", -45, 51}, {"Rear right", -45, -51}, {"Front left", 45, 51}, {"Front right", 45, -51}}
	var joints []*Feature
	for _, w := range wheels {
		c := d.Insert(NewPrim(KCylinder))
		c.Name = w.name
		c.Inputs["Radius"], c.Inputs["Height"] = "22", "8"
		c.Inputs["X"], c.Inputs["Y"], c.Inputs["Z"] = num(w.x), num(w.y+4), "22"
		c.Color = "#2a2a2a"
		d.Regenerate()
		// stood on its edge: a quarter turn about X through its base's middle
		// puts its axis along −Y, from y + 4 to y − 4 at 22 mm
		mv := d.Insert(NewMove([]int{BodyKey(c.ID, 0)}, geom.V3(w.x, w.y+4, 22)))
		mv.Inputs["Rotate X"] = "90"
		d.Regenerate()
		j := frameJoint(d, chassis, c, "Revolute", geom.V3(w.x, w.y, 22), geom.YAxis, geom.XAxis)
		j.Name = w.name + " axle"
		j.Inputs["Wheel"] = "1"
		joints = append(joints, j)
	}
	d.Regenerate()

	circ := d.Insert(NewCircuit())
	circ.Data = firmware
	circ.Circuit.File = "motor.hex"
	ci := circ.Circuit
	ci.Parts = append(ci.Parts, NewCircuitPart(ci, "battery-4aa", "battery"))
	for i, side := range []string{"left", "right"} {
		m := NewCircuitPart(ci, "tt-motor", side+" motor")
		m.Joint = joints[i].ID
		ci.Parts = append(ci.Parts, m)
		drv := NewCircuitPart(ci, "tb6612", side+" driver")
		drv.Supply, drv.Motor = "battery", side+" motor"
		drv.Pins = map[string]string{"in1": "D7", "in2": "D8", "enable": "D6"}
		ci.Parts = append(ci.Parts, drv)
	}
	d.Regenerate()
	return d
}
