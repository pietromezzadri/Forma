package doc

import (
	"math"
	"testing"
	"time"

	"forma/geom"
)

// featNamed finds a feature by its name.
func featNamed(t *testing.T, d *Document, name string) *Feature {
	t.Helper()
	for _, f := range d.Features {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("no feature %q", name)
	return nil
}

// The deck box: closed, the spring presses the deck on the lid; the lid
// swings open to 105° and the deck rises with it until the slider's stop,
// 24 mm up — never through the lid.
func TestMotionDeckBox(t *testing.T) {
	d := MotionDeckBox()
	mustOK(t, d.Features...)
	hinge, lift := featNamed(t, d, "Hinge"), featNamed(t, d, "Lift")
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Warn) > 0 {
		t.Fatalf("warnings: %v", mo.Warn)
	}
	t0 := time.Now()
	worst := 0.0
	for mo.Time() < 2.5 {
		mo.Run(0.01)
		v := mo.JointValues()
		a, up := v[hinge.ID], v[lift.ID]
		// the deck's top front edge (y = −44) can't be above the lid there
		// while the lid still covers it (a hinge 93.5 mm behind it)
		if a < 60 {
			lidAt := 40 + 93.5*math.Sin(a*math.Pi/180)
			if over := (40 + up) - lidAt; over > worst {
				worst = over
			}
		}
	}
	took := time.Since(t0)
	v := mo.JointValues()
	if a := v[hinge.ID]; math.Abs(a-105) > 0.5 {
		t.Fatalf("the lid stopped at %.2f°, want 105", a)
	}
	if up := v[lift.ID]; math.Abs(up-24) > 0.1 {
		t.Fatalf("the deck rose %.2f mm, want 24 (the stop)", up)
	}
	if worst > 0.6 {
		t.Fatalf("the deck went %.2f mm into the lid", worst)
	}
	t.Logf("2.5 s of the deck box in %v", took)
}

// The car stands on its four wheels, drives forward at half speed for a
// second (about 0.23 m/s on 22 mm wheels at ~100 rpm), then backs up at
// full speed.
func TestMotionCarDrives(t *testing.T) {
	d := MotionCar(firmware(t, "motor"))
	mustOK(t, d.Features...)
	chassis := featNamed(t, d, "Chassis")
	g := ExplodeGroup(0, BodyKey(chassis.ID, 0))
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Warn) > 0 || mo.Study == nil {
		t.Fatalf("warnings: %v (circuit %v)", mo.Warn, mo.Study != nil)
	}
	t0 := time.Now()
	mo.Run(0.95)
	p := mo.Poses()[g]
	if p.T.X < 120 || p.T.X > 260 {
		t.Fatalf("drove %.1f mm in the first second, want ~200", p.T.X)
	}
	if math.Abs(p.T.Y) > 5 || math.Abs(p.T.Z) > 1 {
		t.Fatalf("wandered %.2f mm sideways, %.2f mm up", p.T.Y, p.T.Z)
	}
	x1 := p.T.X
	mo.Run(0.6)
	if x2 := mo.Poses()[g].T.X; x2 > x1-30 {
		t.Fatalf("after reversing it is at %.1f mm (was %.1f)", x2, x1)
	}
	t.Logf("1.55 s of the car in %v", time.Since(t0))
}

// The keyboard car: W drives it forward (+X) whichever way its axles
// point, A turns it left, S backs it up; with no key held it stops.
func TestMotionKeyCar(t *testing.T) {
	for _, steer := range []bool{false, true} {
		d := MotionKeyCar(steer)
		mustOK(t, d.Features...)
		g := ExplodeGroup(0, BodyKey(featNamed(t, d, "Chassis").ID, 0))
		mo, err := d.NewMotion()
		if err != nil {
			t.Fatal(err)
		}
		if len(mo.Warn) > 0 || !mo.Keyed() {
			t.Fatalf("steer %v: warnings %v, keyed %v", steer, mo.Warn, mo.Keyed())
		}
		yaw := func() float64 {
			x := mo.Poses()[g].Dir(geom.XAxis)
			return math.Atan2(x.Y, x.X) * 180 / math.Pi
		}
		t0 := time.Now()
		mo.Run(0.3) // settle on the wheels
		mo.SetKeys(1, 0)
		mo.Run(1.5)
		p := mo.Poses()[g]
		if p.T.X < 150 || math.Abs(p.T.Y) > 15 || math.Abs(yaw()) > 4 {
			t.Fatalf("steer %v: W for 1.5 s: at (%.1f, %.1f) mm, yaw %.1f°", steer, p.T.X, p.T.Y, yaw())
		}
		mo.SetKeys(0, 0)
		mo.Run(0.5)
		x0 := mo.Poses()[g].T.X
		mo.Run(0.5)
		if dx := mo.Poses()[g].T.X - x0; math.Abs(dx) > 5 {
			t.Fatalf("steer %v: no key held, it rolled %.1f mm", steer, dx)
		}
		if steer {
			mo.SetKeys(1, 1)
		} else {
			mo.SetKeys(0, 1)
		}
		mo.Run(0.6)
		if a := yaw(); a < 15 || a > 150 {
			t.Fatalf("steer %v: A for 0.6 s turned it %.1f°, want left (15–150°)", steer, a)
		}
		mo.SetKeys(-1, 0)
		x1 := mo.Poses()[g].T
		mo.Run(1)
		if moved := mo.Poses()[g].T.Sub(x1); moved.Len() < 80 {
			t.Fatalf("steer %v: S moved it %.1f mm", steer, moved.Len())
		}
		t.Logf("steer %v: yaw %.1f°; 5.3 s of driving in %v", steer, yaw(), time.Since(t0))
	}
}

// The robot car: its Arduino drives it forward, then turns it left on the
// spot, round and round a square.
func TestMotionRobotCar(t *testing.T) {
	d := MotionRobotCar()
	mustOK(t, d.Features...)
	g := ExplodeGroup(0, BodyKey(featNamed(t, d, "Chassis").ID, 0))
	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Warn) > 0 || mo.Study == nil {
		t.Fatalf("warnings: %v (circuit %v)", mo.Warn, mo.Study != nil)
	}
	yaw := func() float64 {
		x := mo.Poses()[g].Dir(geom.XAxis)
		return math.Atan2(x.Y, x.X) * 180 / math.Pi
	}
	mo.Run(1.5)
	p := mo.Poses()[g]
	t.Logf("after the straight: (%.1f, %.1f) mm, yaw %.1f°", p.T.X, p.T.Y, yaw())
	if p.T.X < 150 || math.Abs(yaw()) > 6 {
		t.Fatalf("forward: at (%.1f, %.1f) mm, yaw %.1f°", p.T.X, p.T.Y, yaw())
	}
	mo.Run(1.25)
	t.Logf("after the turn: yaw %.1f°", yaw())
	if y := yaw(); y < 70 || y > 110 {
		t.Fatalf("the turn left it at %.1f°, want about 90°", y)
	}
	// keys on a wheel the circuit drives are left out
	for _, f := range d.Features {
		if f.Name == "Rear left axle" {
			f.Inputs["Keys"] = KeysDrive
		}
	}
	mo, err = d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if mo.Keyed() || len(mo.Warn) != 1 {
		t.Fatalf("a motor's wheel with keys: keyed %v, warnings %v", mo.Keyed(), mo.Warn)
	}
}

// The geared deck box: the link is worked out from the pinion on the hinge
// (13 mm of pitch radius), the lift follows the lid both ways in the
// study, the spring carries the deck, and the spring is drawn stretching.
func TestMotionGearedDeckBox(t *testing.T) {
	d := MotionGearedDeckBox()
	mustOK(t, d.Features...)
	hinge, lift := featNamed(t, d, "Hinge"), featNamed(t, d, "Lift")
	link, spring := featNamed(t, d, "Pinion and rack"), featNamed(t, d, "Lift spring")
	ratio, cam := link.LinkRatio()
	want := 13 * math.Pi / 180 // mm a degree
	if cam || math.Abs(ratio-want) > 1e-6 {
		t.Fatalf("ratio %.5f mm/° (cam %v), want %.5f", ratio, cam, want)
	}
	// the design follows too: the lid set to 90° lifts the deck
	hinge.Inputs["Angle"] = "90"
	d.Regenerate()
	if got, _ := d.Eval(lift.Inputs["Distance"]); math.Abs(got-90*want) > 1e-3 {
		t.Fatalf("the design's lift at 90°: %.3f mm, want %.3f", got, 90*want)
	}
	hinge.Inputs["Angle"] = "0"
	d.Regenerate()
	mustOK(t, d.Features...)

	mo, err := d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Warn) > 0 {
		t.Fatalf("warnings: %v", mo.Warn)
	}
	for _, p := range mo.Parts {
		if p.Name == spring.Name {
			t.Fatalf("the spring is a part of the study")
		}
	}
	worst := 0.0
	for mo.Time() < 2.5 {
		mo.Run(0.01)
		v := mo.JointValues()
		worst = math.Max(worst, math.Abs(v[lift.ID]-v[hinge.ID]*want))
	}
	v := mo.JointValues()
	if a := v[hinge.ID]; math.Abs(a-105) > 0.5 {
		t.Fatalf("the lid stopped at %.2f°, want 105", a)
	}
	if worst > 0.05 {
		t.Fatalf("the lift strayed %.3f mm from the lid's", worst)
	}
	// the spring's drawing: stretched from 17 mm to 17 + 23.8
	var sp *BodyRef
	for _, r := range d.Bodies {
		if r.Owner == spring.ID {
			sp = r
		}
	}
	if sp == nil {
		t.Fatal("no spring body")
	}
	x, ok := mo.Poses()[ExplodeGroup(0, sp.Key)]
	if !ok {
		t.Fatal("the spring isn't drawn moving")
	}
	top := x.Pt(geom.V3(0, 0, 20)) // the platform's underside, from the design
	if wantZ := 20 + 105*want; math.Abs(top.Z-wantZ) > 0.2 {
		t.Fatalf("the spring's top at %.2f, want %.2f", top.Z, wantZ)
	}
	if bot := x.Pt(geom.V3(0, 0, 3)); math.Abs(bot.Z-3) > 1e-6 {
		t.Fatalf("the spring's foot moved to %.3f", bot.Z)
	}

	// kept open, then closed: the lid pulls the deck back down against
	// its spring
	mo.Keep(d)
	d.Regenerate()
	mustOK(t, d.Features...)
	// the rack is welded to the platform by a frame: it rose with it
	rack := featNamed(t, d, "Rack")
	up, _ := d.Eval(lift.Inputs["Distance"])
	for _, r := range d.Bodies {
		if r.Owner == rack.ID {
			if z := r.Body.Bounds().Min.Z; math.Abs(z-(12+up)) > 0.05 {
				t.Fatalf("kept open: the rack's foot at %.2f mm, want %.2f", z, 12+up)
			}
		}
	}
	hinge.Inputs["Drive value"] = "0"
	mo, err = d.NewMotion()
	if err != nil {
		t.Fatal(err)
	}
	for mo.Time() < 2.5 {
		mo.Run(0.01)
	}
	v = mo.JointValues()
	if a, up := v[hinge.ID], v[lift.ID]; math.Abs(a) > 0.5 || math.Abs(up) > 0.2 {
		t.Fatalf("closed: the lid at %.2f°, the lift at %.2f mm, want 0 and 0", a, up)
	}
}
