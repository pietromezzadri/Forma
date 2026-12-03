package doc

import (
	"math"
	"testing"
	"time"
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
