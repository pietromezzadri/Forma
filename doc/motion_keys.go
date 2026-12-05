package doc

// Driving with the keyboard: a joint set to a key mode is driven from the
// keys while a motion study runs — W / S (or ↑ / ↓) for forward and back,
// A / D (← / →) to turn. A drive wheel spins at up to its drive value
// (°/s), its way worked out from where it is: positive speed on any wheel
// means forward, whichever way its joint's axis points, and on a car with
// no steering the wheels on the turn's inside slow and those outside speed
// up, as a tank turns. A steering joint turns to up to its drive value (°)
// either way. Forward is toward the steering joints, if there are any,
// else along +X (+Y for a car lying along Y).

import (
	"fmt"
	"math"

	"forma/dyn"
	"forma/geom"
)

// Key modes of a joint.
const (
	KeysNone  = "None"
	KeysDrive = "Drive wheel"
	KeysSteer = "Steering"
)

// KeyModes in the order the UI lists them.
var KeyModes = []string{KeysNone, KeysDrive, KeysSteer}

// keyedJoint is a joint driven from the keys.
type keyedJoint struct {
	joint int     // dyn joint
	steer bool    // a steering joint (else a drive wheel)
	full  float64 // full speed (rad/s) or full lock (rad)
	sign  float64 // its speed or angle for forward / a left turn
	side  float64 // +1 on the left, −1 on the right, 0 in the middle
}

// setupKeys works out each keyed joint's way and side from the design.
func (mo *Motion) setupKeys(d *Document) {
	type info struct {
		mj     motionJoint
		axis   geom.Vec3
		centre geom.Vec3
		steer  bool
		full   float64
		name   string
	}
	var drives, steers []info
	for _, mj := range mo.joints {
		f := d.Feature(mj.feature)
		if f == nil || !mj.angular {
			continue
		}
		mode := f.Inputs["Keys"]
		if mode != KeysDrive && mode != KeysSteer {
			continue
		}
		in := info{mj: mj, axis: f.JointAxis.Z, centre: mj.centre, steer: mode == KeysSteer, name: f.Name}
		in.full = d.optIn(f, "Drive value", 0)
		if in.steer {
			if in.full == 0 {
				in.full = 25
			}
			steers = append(steers, in)
		} else {
			if in.full == 0 {
				in.full = 360
			}
			drives = append(drives, in)
		}
	}
	if len(drives)+len(steers) == 0 {
		return
	}
	up := geom.ZAxis
	mid := func(list []info) geom.Vec3 {
		var c geom.Vec3
		for _, in := range list {
			c = c.Add(in.centre)
		}
		return c.Scale(1 / float64(len(list)))
	}
	// forward: toward the steering, else the drive wheels' rolling way
	// turned toward +X (or +Y)
	var fwd geom.Vec3
	if len(drives) > 0 && len(steers) > 0 {
		fwd = mid(steers).Sub(mid(drives))
		fwd = fwd.Sub(up.Scale(fwd.Dot(up)))
	}
	if fwd.Len() < 1e-6 && len(drives) > 0 {
		fwd = drives[0].axis.Cross(up)
		ref := geom.XAxis
		if math.Abs(fwd.Y) > math.Abs(fwd.X) {
			ref = geom.YAxis
		}
		if fwd.Dot(ref) < 0 {
			fwd = fwd.Neg()
		}
	}
	if fwd.Len() < 1e-6 {
		fwd = geom.XAxis
	}
	fwd = fwd.Norm()
	left := up.Cross(fwd)
	var centre geom.Vec3
	if len(drives) > 0 {
		centre = mid(drives)
	}
	tank := len(steers) == 0
	for _, in := range drives {
		k := keyedJoint{joint: in.mj.joint, full: in.full * math.Pi / 180}
		// a wheel turning +ω about a rolls along ω (a × up) r
		roll := in.axis.Cross(up).Dot(fwd)
		if math.Abs(roll) < 0.3 {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s: its axle doesn't run across the car, so it can't drive it forward", in.name))
			continue
		}
		k.sign = math.Copysign(1, roll)
		if tank {
			if s := in.centre.Sub(centre).Dot(left); math.Abs(s) > 1 {
				k.side = math.Copysign(1, s)
			}
		}
		mo.keyed = append(mo.keyed, k)
	}
	for _, in := range steers {
		k := keyedJoint{joint: in.mj.joint, steer: true, full: in.full * math.Pi / 180}
		// a left turn is a turn about +up
		s := in.axis.Dot(up)
		if math.Abs(s) < 0.5 {
			mo.Warn = append(mo.Warn, fmt.Sprintf("%s: a steering joint's axis should stand upright", in.name))
			continue
		}
		k.sign = math.Copysign(1, s)
		mo.keyed = append(mo.keyed, k)
	}
	mo.applyKeys()
}

// Keyed says whether any joint is driven from the keys.
func (mo *Motion) Keyed() bool { return len(mo.keyed) > 0 }

// SetKeys sets the keys held: throttle 1 forward, −1 back; turn 1 left,
// −1 right.
func (mo *Motion) SetKeys(throttle, turn float64) {
	if mo.throttle == throttle && mo.turn == turn {
		return
	}
	mo.throttle, mo.turn = throttle, turn
	mo.applyKeys()
}

// tankTurn is how hard a tank turns: the wheels at half their speed.
const tankTurn = 0.5

// applyKeys sets the keyed joints' drive targets from the keys.
func (mo *Motion) applyKeys() {
	for _, k := range mo.keyed {
		c := &mo.Model.Joints[k.joint].Coords[0]
		if k.steer {
			c.Drive.Mode, c.Drive.Target = dyn.Position, k.sign*k.full*mo.turn
			continue
		}
		v := mo.throttle
		if k.side != 0 {
			// a tank's turn: the inside wheels back, the outside ones on
			v -= k.side * mo.turn * tankTurn
			v = math.Max(-1, math.Min(1, v))
		}
		c.Drive.Mode, c.Drive.Target = dyn.Speed, k.sign*k.full*v
	}
}
