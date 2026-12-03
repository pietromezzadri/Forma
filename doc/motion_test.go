package doc

import (
	"math"
	"testing"

	"forma/elec"
)

// A pin on a slider in a grounded plate's hole falls under gravity until
// its limit stops it, and the study says where it got to.
func TestMotionPinFallsToItsLimit(t *testing.T) {
	d, plate, pin, j := pinInPlate(t, "Slider")
	plate.Inputs["Grounded"] = "1"
	j.Inputs["Distance min"], j.Inputs["Distance max"] = "-6", "6"
	d.Regenerate()
	mustOK(t, j)
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Warn) > 0 {
		t.Fatalf("warnings: %v", mo.Warn)
	}
	var mass float64
	for _, p := range mo.Parts {
		if p.Group == pin.ID {
			mass = p.Mass
			if p.Fixed {
				t.Fatal("the pin is fixed")
			}
		}
	}
	// a 10 mm × 30 mm steel-sized pin in PLA: π·5²·30 mm³ · 1.24 g/cm³
	if want := math.Pi * 25 * 30 * 1.24e-6; math.Abs(mass-want) > 0.02*want {
		t.Fatalf("pin mass %.5f kg, want %.5f", mass, want)
	}
	mo.Run(0.5)
	v := mo.JointValues()[j.ID]
	if math.Abs(math.Abs(v)-6) > 0.05 {
		t.Fatalf("slid to %.3f mm, want a limit (±6)", v)
	}
	if dz := mo.Poses()[pin.ID].T.Z; math.Abs(dz+6) > 0.05 {
		t.Fatalf("the pin moved %.3f mm in Z, want −6 (down)", dz)
	}
	// kept: the joint holds it there
	mo.Keep(d)
	d.Regenerate()
	mustOK(t, j)
	if got := j.Inputs["Distance"]; got != "6" && got != "-6" {
		t.Fatalf("kept %q", got)
	}
}

// A spring under the pin holds it up: it settles where the spring carries
// its weight.
func TestMotionSpringHoldsPin(t *testing.T) {
	d, plate, pin, j := pinInPlate(t, "Slider")
	plate.Inputs["Grounded"] = "1"
	d.Regenerate()
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	var mass float64
	for _, p := range mo.Parts {
		if p.Group == pin.ID {
			mass = p.Mass
		}
	}
	// a rate that lets it sag 2 mm, damped near critically
	k := mass * 9.81 / 2 // N/mm
	c := 2 * math.Sqrt(k*1e3*mass) * 1e-3
	j.Inputs["Spring"] = ftoa(k)
	j.Inputs["Damping"] = ftoa(c)
	d.Regenerate()
	mo, err = d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	mo.Run(1)
	if dz := mo.Poses()[pin.ID].T.Z; math.Abs(dz+2) > 0.02 {
		t.Fatalf("sagged %.3f mm, want 2", -dz)
	}
}

func ftoa(v float64) string { return num(v) }

// servoCircuit is hornOnJoint with the servo sketch on an SG90 at D9.
func servoCircuit(t *testing.T) (*Document, *Feature, *Feature) {
	t.Helper()
	d, j, _ := hornOnJoint(t)
	c := d.Insert(NewCircuit())
	c.Data = firmware(t, "servo")
	sp := NewCircuitPart(c.Circuit, "sg90", c.Circuit.PartName("sg90"))
	sp.Joint = j.ID
	c.Circuit.Parts = append(c.Circuit.Parts, sp)
	d.Regenerate()
	mustOK(t, d.Features...)
	return d, j, c
}

// The servo turns its horn in the study as it does kinematically.
func TestMotionServoTurnsHorn(t *testing.T) {
	d, j, _ := servoCircuit(t)
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if mo.Study == nil {
		t.Fatalf("no circuit in the study: %v", mo.Warn)
	}
	mo.Run(0.45)
	if v := mo.JointValues()[j.ID]; math.Abs(v+45) > 1 {
		t.Fatalf("at 0.45 s the joint is at %.2f°, want −45", v)
	}
	mo.Run(0.5)
	if v := mo.JointValues()[j.ID]; math.Abs(v-45) > 1 {
		t.Fatalf("at 0.95 s the joint is at %.2f°, want 45", v)
	}
}

// A bearing too stiff for the servo's 0.18 N·m: it can't turn it.
func TestMotionServoStallsOnFriction(t *testing.T) {
	d, j, _ := servoCircuit(t)
	j.Inputs["Friction"] = "250" // N·mm
	d.Regenerate()
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	mo.Run(0.45)
	if v := mo.JointValues()[j.ID]; math.Abs(v) > 0.5 {
		t.Fatalf("turned to %.2f°, but the bearing holds 0.25 N·m", v)
	}
	// a looser bearing it can turn
	j.Inputs["Friction"] = "50"
	d.Regenerate()
	if mo, err = d.NewMotion(); err != nil {
		t.Fatal(err)
	}
	mo.Run(0.45)
	if v := mo.JointValues()[j.ID]; math.Abs(v+45) > 1 {
		t.Fatalf("at 0.05 N·m it got to %.2f°, want −45", v)
	}
}

// motorCircuit is hornOnJoint with the motor sketch (half speed forward)
// on a TT motor through a TB6612 from four AAs, the joint on the shaft.
func motorCircuit(t *testing.T) (*Document, *Feature, *Feature) {
	t.Helper()
	d, j, _ := hornOnJoint(t)
	c := d.Insert(NewCircuit())
	c.Data = firmware(t, "motor")
	ci := c.Circuit
	ci.Parts = append(ci.Parts, NewCircuitPart(ci, "battery-4aa", "battery"))
	m := NewCircuitPart(ci, "tt-motor", "motor")
	m.Joint = j.ID
	ci.Parts = append(ci.Parts, m)
	drv := NewCircuitPart(ci, "tb6612", "driver")
	drv.Pins = map[string]string{"in1": "D7", "in2": "D8", "enable": "D6"}
	ci.Parts = append(ci.Parts, drv)
	d.Regenerate()
	mustOK(t, d.Features...)
	return d, j, c
}

// A motor spinning a light pin runs near its no-load speed for the
// voltage, as the kinematic study has it; a bearing it can't turn stalls
// it, and it draws its stall current.
func TestMotionMotorSpinsAndStalls(t *testing.T) {
	d, j, c := motorCircuit(t)
	st, err := d.NewStudy(c)
	if err != nil {
		t.Fatal(err)
	}
	st.Run(0.9)
	free := st.Parts["motor"].(*elec.Motor).Omega

	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	mo.Run(0.9)
	mot := mo.Study.Parts["motor"].(*elec.Motor)
	if math.Abs(mot.Omega-free) > 0.05*free || free < 5 {
		t.Fatalf("coupled %.2f rad/s, kinematic %.2f", mot.Omega, free)
	}
	// the joint turned with the shaft (wrapped by the study's angle)
	if turned := mo.Model.Joints[0].Coords[0].Q; math.Abs(turned-(mot.Angle)) > 1e-6 {
		t.Fatalf("joint at %.4f rad, shaft %.4f", turned, mot.Angle)
	}

	j.Inputs["Friction"] = "200" // 0.2 N·m: past its 0.078 stall
	d.Regenerate()
	if mo, err = d.NewMotion(); err != nil {
		t.Fatal(err)
	}
	mo.Run(0.9)
	mot = mo.Study.Parts["motor"].(*elec.Motor)
	k, r := mot.Constants()
	_ = k
	if math.Abs(mot.Omega) > 0.01 {
		t.Fatalf("stalled motor still turning at %.3f rad/s", mot.Omega)
	}
	if want := mot.Volts / r; math.Abs(mot.Current()-want) > 0.01*math.Abs(want) || want <= 0 {
		t.Fatalf("draws %.3f A stalled, want %.3f", mot.Current(), want)
	}
}
