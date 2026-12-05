package doc

// Example designs for motion studies (M17), built in code: the
// spring-loaded deck box and a car run by its Arduino sketch. The examples
// in captures/data are written from these (tools/motionexamples), and the
// tests run them.

import (
	_ "embed"
	"math"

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

// MotionGearedDeckBox is the deck box with its lift geared to its lid (M23):
// a 26-tooth pinion on the hinge's axis, turning with the lid, drives a
// rack fixed to the platform, so opening the lid 105° raises the deck
// 23.8 mm (13 mm of pitch radius a radian) and closing it pulls the deck
// back down. A coil spring under the platform carries most of the deck's
// weight, so the lid's drive has little to lift. The pinion and the rack
// stand outside the box's right wall. The box is 25 mm deeper than the
// deck behind it: lifting at a fixed ratio, the deck's back edge must stay
// under the lid as it swings up, which it does 30 mm from the hinge.
func MotionGearedDeckBox() *Document {
	d := New()
	shell := exBox(d, "Box", -37, -49.5, 0, 74, 124, 40, "")
	exBox(d, "Pocket", -34, -46.5, 3, 68, 118, 40, "Cut")
	plat := exBox(d, "Platform", -33, -45.5, 20, 66, 91, 4, "")
	cards := exBox(d, "Cards", -31.5, -44, 24, 63, 88, 16, "")
	lid := exBox(d, "Lid", -37, -49.5, 40, 74, 124, 3, "")
	pinion := d.Insert(NewPrim(KGear))
	pinion.Name = "Pinion"
	pinion.Inputs["Teeth"], pinion.Inputs["Thickness"], pinion.Inputs["Bore"] = "26", "6", "4"
	pinion.Inputs["Axis"] = "X"
	pinion.Inputs["X"], pinion.Inputs["Y"], pinion.Inputs["Z"] = "40", "74.5", "40"
	rack := d.Insert(NewPrim(KRack))
	rack.Name = "Rack"
	rack.Inputs["Teeth"], rack.Inputs["Width"], rack.Inputs["Base"] = "10", "6", "4"
	rack.Inputs["Along"], rack.Inputs["Teeth toward"] = "Z", "Y"
	rack.Inputs["X"], rack.Inputs["Y"], rack.Inputs["Z"] = "43", "61.5", "12"
	for f, c := range map[*Feature]string{shell: "#c9b38a", plat: "#7a8fa6", cards: "#b8312f", lid: "#c9b38a",
		pinion: "#b08d57", rack: "#b08d57"} {
		f.Color = c
	}
	d.Regenerate()

	up := geom.ZAxis
	slide := frameJoint(d, shell, plat, "Slider", geom.V3(0, 0, 20), up, geom.XAxis)
	slide.Name = "Lift"
	slide.Inputs["Distance min"], slide.Inputs["Distance max"] = "-17", "24"
	slide.Inputs["Damping"] = "0.003" // N·s/mm
	frameJoint(d, plat, cards, "Rigid", geom.V3(0, 0, 24), up, geom.XAxis).Name = "Deck on the platform"
	frameJoint(d, plat, rack, "Rigid", geom.V3(43, 61.5, 12), up, geom.XAxis).Name = "Rack on the platform"
	hinge := frameJoint(d, shell, lid, "Revolute", geom.V3(0, 74.5, 40), geom.XAxis.Neg(), geom.YAxis)
	hinge.Name = "Hinge"
	hinge.Inputs["Angle min"], hinge.Inputs["Angle max"] = "0", "110"
	hinge.Inputs["Drive"] = "Position"
	hinge.Inputs["Drive value"] = "105" // °
	hinge.Inputs["Drive speed"] = "60"  // °/s
	hinge.Inputs["Drive force"] = "400" // N·mm
	frameJoint(d, lid, pinion, "Rigid", geom.V3(40, 74.5, 40), geom.XAxis, geom.YAxis).Name = "Pinion on the lid"
	d.Regenerate()
	// the spring: from the pocket's floor up to the platform's underside,
	// 17 mm long closed, free at 60 mm (0.05 N/mm: 2.2 N closed)
	sp := d.Insert(NewSpring(slide))
	sp.Name = "Lift spring"
	sp.Inputs["Wire"], sp.Inputs["Diameter"], sp.Inputs["Coils"] = "0.5", "12", "10"
	sp.Inputs["Start"], sp.Inputs["End"], sp.Inputs["Free length"] = "-17", "0", "60"
	sp.Color = "#9aa3ad"
	// the lid's hinge drives the lift through the pinion and the rack
	ln := d.Insert(NewLink(hinge, slide))
	ln.Name = "Pinion and rack"
	d.Regenerate()
	return d
}

// MotionKeyCar is the simplest car to drive with the keys: a chassis on
// four wheels, each on a revolute joint ticked Wheel with Keys "Drive
// wheel" (W / S drive, A / D turn it as a tank turns). With steer, the
// front wheels are on steering knuckles instead (Keys "Steering", turned
// up to 30°) and only the rear ones drive.
func MotionKeyCar(steer bool) *Document {
	d := New()
	d.Motion = &MotionSettings{LooseFall: true}
	chassis := exBox(d, "Chassis", -70, -45, 24, 140, 90, 6, "")
	chassis.Color = "#3f6e9e"
	d.Regenerate()
	type wheel struct {
		name  string
		x, y  float64
		front bool
	}
	wheels := []wheel{{"Rear left", -45, 51, false}, {"Rear right", -45, -51, false}, {"Front left", 45, 51, true}, {"Front right", 45, -51, true}}
	for _, w := range wheels {
		on := chassis
		if steer && w.front {
			// a knuckle just off the chassis's side and below it, turning
			// about an upright 11 mm inside the wheel's middle; the wheel
			// stands out 15 mm further than the rear ones, so it clears the
			// chassis at full lock
			side := math.Copysign(1, w.y)
			w.y += side * 15
			y0 := w.y - side*19 // 47 … 61 (or the mirror)
			if side < 0 {
				y0 -= 14
			}
			k := exBox(d, w.name+" knuckle", w.x-6, y0, 14, 12, 14, 8, "")
			k.Color = "#888888"
			d.Regenerate()
			s := frameJoint(d, chassis, k, "Revolute", geom.V3(w.x, w.y-side*11, 22), geom.ZAxis, geom.XAxis)
			s.Name = w.name + " steering"
			s.Inputs["Keys"] = KeysSteer
			s.Inputs["Drive value"] = "30"
			s.Inputs["Angle min"], s.Inputs["Angle max"] = "-35", "35"
			on = k
		}
		c := d.Insert(NewPrim(KCylinder))
		c.Name = w.name
		c.Inputs["Radius"], c.Inputs["Height"] = "22", "8"
		c.Inputs["X"], c.Inputs["Y"], c.Inputs["Z"] = num(w.x), num(w.y+4), "22"
		c.Color = "#2a2a2a"
		d.Regenerate()
		mv := d.Insert(NewMove([]int{BodyKey(c.ID, 0)}, geom.V3(w.x, w.y+4, 22)))
		mv.Inputs["Rotate X"] = "90"
		d.Regenerate()
		// each axle's axis points out of its side, as joints picked on the
		// wheels' outer faces do: the keys sort out which way is forward
		out := geom.YAxis
		if w.y < 0 {
			out = out.Neg()
		}
		j := frameJoint(d, on, c, "Revolute", geom.V3(w.x, w.y, 22), out, geom.XAxis)
		j.Name = w.name + " axle"
		j.Inputs["Wheel"] = "1"
		if !(steer && w.front) {
			j.Inputs["Keys"] = KeysDrive
			j.Inputs["Drive value"] = "540" // °/s: 0.2 m/s on 22 mm wheels
			j.Inputs["Drive force"] = "300" // N·mm
		}
	}
	d.Regenerate()
	return d
}

// MotionCar is a car on four wheels, the rear two each on a TT gear motor
// behind a TB6612, run by firmware (the motor test sketch: half speed
// forward for a second, then full speed back): it drives on the floor.
func MotionCar(firmware string) *Document {
	same := map[string]string{"in1": "D7", "in2": "D8", "enable": "D6"}
	return motionCar(firmware, "motor.hex", same, same)
}

// motionCar is the car with a motor on each of its first len(pins) wheels
// (rear left, rear right, front left, front right), each behind a driver on
// those pins.
func motionCar(firmware, file string, pins ...map[string]string) *Document {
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
	circ.Circuit.File = file
	ci := circ.Circuit
	ci.Parts = append(ci.Parts, NewCircuitPart(ci, "battery-4aa", "battery"))
	names := []string{"left", "right"}
	if len(pins) > 2 {
		names = []string{"rear left", "rear right", "front left", "front right"}
	}
	for i, side := range names {
		m := NewCircuitPart(ci, "tt-motor", side+" motor")
		m.Joint = joints[i].ID
		ci.Parts = append(ci.Parts, m)
		drv := NewCircuitPart(ci, "tb6612", side+" driver")
		drv.Supply, drv.Motor = "battery", side+" motor"
		drv.Pins = pins[i]
		ci.Parts = append(ci.Parts, drv)
	}
	d.Regenerate()
	return d
}

// robotSquare is the robot car's firmware: examples/robot_square (forward,
// then a quarter turn on the spot, again and again), compiled for the Uno.
//
//go:embed examples/robot_square.hex
var robotSquare string

//go:embed examples/robot_square/robot_square.ino
var robotSquareSource string

// MotionRobotCar is the 4WD robot car kit: a TT gear motor on every wheel,
// each behind a TB6612, the left pair on D7 / D8 / D6 and the right pair on
// D4 / D2 / D5, running the robot_square sketch: the Arduino drives it
// round a square, no keys needed.
func MotionRobotCar() *Document {
	left := map[string]string{"in1": "D7", "in2": "D8", "enable": "D6"}
	right := map[string]string{"in1": "D4", "in2": "D2", "enable": "D5"}
	d := motionCar(robotSquare, "robot_square.ino", left, right, left, right)
	d.circuitFeature().Circuit.Source = robotSquareSource
	return d
}
