package app

// Motion studies (M17) in the app: the Motion window runs the design's
// physics (package dyn through doc.Motion) — gravity, the joints' springs,
// friction and drives, contact, the floor, and the circuit's motors and
// servos when there is one — and draws each part where the study has it.
// The design itself isn't touched while it runs; Reset puts everything
// back, Keep writes the joints' values into it.

import (
	"fmt"
	"math"
	"strings"
	"time"

	imgui "github.com/AllenDang/cimgui-go/imgui"
	"github.com/go-gl/mathgl/mgl32"

	"forma/doc"
	"forma/geom"
	"forma/ui"
)

const icMotion = 0xf085 // gears

type motionState struct {
	open    bool
	mo      *doc.Motion
	playing bool
	last    time.Time
	speed   float32
	built   *doc.Document
	gen     int
	mats    map[int]*mgl32.Mat4
	failed  string
	// the keys a capture holds (motion.keys)
	capThrottle, capTurn float64
}

func (a *App) registerMotionCommands(c *Commands) {
	c.add(&Command{ID: "motion.open", Label: "Motion study: the window", Group: "Inspect", Icon: icMotion,
		Run: func(string) { a.motion.open = !a.motion.open }})
	c.add(&Command{ID: "motion.run", Label: "Motion study: run (gravity, springs, drives, contact)", Group: "Inspect", Icon: icPlay,
		Run: func(string) { a.motionPlay(true) }})
	c.add(&Command{ID: "motion.pause", Label: "Motion study: pause", Group: "Inspect", Icon: icPause,
		Run: func(string) { a.motionPlay(false) }})
	c.add(&Command{ID: "motion.reset", Label: "Motion study: reset (the parts go back)", Group: "Inspect",
		Run: func(string) { a.motionReset() }})
	c.add(&Command{ID: "motion.keep", Label: "Motion study: keep the joints where they are", Group: "Inspect",
		Run: func(string) { a.motionKeep() }})
	c.add(&Command{ID: "motion.example", Label: "Motion study: open an example (car, steering car, robot car, deck box, gear-lift, hinged)", Group: "Inspect",
		Run: func(arg string) { a.motionExample(arg) }})
	c.add(&Command{ID: "motion.keys", Label: "Motion study: hold the driving keys (throttle,turn: 1,0 forward, 0,1 left)", Group: "Inspect",
		Run: func(arg string) {
			a.motion.capThrottle, a.motion.capTurn = 0, 0
			fmt.Sscanf(arg, "%g,%g", &a.motion.capThrottle, &a.motion.capTurn)
		}})
	c.add(&Command{ID: "motion.set", Label: "Motion study: a setting (gravity=0, floor=1, fall=1, contact=0, density=1.24, friction=0.5)", Group: "Inspect",
		Run: func(arg string) { a.motionSetting(arg) }})
}

// motionEnsure is the running study, built if need be (nil if it can't
// be: the reason is in failed).
func (a *App) motionEnsure() *doc.Motion {
	s := &a.motion
	if s.mo != nil && (s.built != a.doc.D || s.gen != a.doc.D.Gen()) {
		a.motionDrop() // the design changed under it
	}
	if s.mo == nil {
		mo, err := a.doc.D.NewMotion()
		if err != nil {
			s.failed = err.Error()
			return nil
		}
		s.mo, s.built, s.gen, s.failed = mo, a.doc.D, a.doc.D.Gen(), ""
		for _, w := range mo.Warn {
			a.notify("Motion study: %s", w)
		}
		s.mats = map[int]*mgl32.Mat4{}
	}
	return s.mo
}

// motionExamples are designs to start a motion study from, by name.
var motionExamples = []struct {
	name string
	make func() *doc.Document
}{
	{"Car (drive with W A S D)", func() *doc.Document { return doc.MotionKeyCar(false) }},
	{"Steering car (W A S D)", func() *doc.Document { return doc.MotionKeyCar(true) }},
	{"Robot car (an Arduino drives its motors)", doc.MotionRobotCar},
	{"Deck box (a spring lifts the deck)", doc.MotionDeckBox},
	{"Gear-lift deck box (two lid halves lift the deck by their gear teeth)", doc.MotionGearLiftBox},
	{"Hinged deck box (a filament pin, magnet pockets)", doc.MotionHingedMagnetBox},
}

// motionExample opens an example as a new, unsaved design (arg: a word
// of its name; empty: the car).
func (a *App) motionExample(arg string) {
	var mk func() *doc.Document
	for _, e := range motionExamples {
		if arg == "" || strings.Contains(strings.ToLower(e.name), strings.ToLower(arg)) {
			mk = e.make
			break
		}
	}
	if arg == "steering" || strings.HasPrefix(strings.ToLower(arg), "steer") {
		mk = motionExamples[1].make
	}
	if mk == nil {
		a.notify("No motion example %q", arg)
		return
	}
	a.whenSaved("opening an example", func() {
		nd := mk()
		a.motionDrop()
		a.sk = nil
		a.doc.replace(nd)
		a.doc.hist = doc.NewHistory(nd)
		a.doc.saved = nd.Marshal()
		a.doc.Path = ""
		a.sel, a.hover, a.browserSel = a.sel[:0], Ref{}, 0
		a.cam.Fit(a.doc.Bounds(), a.aspect(), false)
		a.updateTitle()
		a.motion.open = true
	})
}

// motionKeys reads the driving keys while a study with keyed joints runs:
// W / S or ↑ / ↓ forward and back, A / D or ← / → left and right.
func (a *App) motionKeys(mo *doc.Motion) {
	if !mo.Keyed() {
		return
	}
	throttle, turn := 0.0, 0.0
	io := imgui.CurrentIO()
	if a.capture != nil {
		throttle, turn = a.motion.capThrottle, a.motion.capTurn
	} else if !io.WantTextInput() && !a.palette.open && a.sk == nil && !io.KeyCtrl() {
		down := func(ks ...imgui.Key) bool {
			for _, k := range ks {
				if imgui.IsKeyDown(k) {
					return true
				}
			}
			return false
		}
		if down(imgui.KeyW, imgui.KeyUpArrow) {
			throttle++
		}
		if down(imgui.KeyS, imgui.KeyDownArrow) {
			throttle--
		}
		if down(imgui.KeyA, imgui.KeyLeftArrow) {
			turn++
		}
		if down(imgui.KeyD, imgui.KeyRightArrow) {
			turn--
		}
	}
	mo.SetKeys(throttle, turn)
}

// motionDrop forgets the study (the parts are drawn where the design has
// them again).
func (a *App) motionDrop() {
	s := &a.motion
	if s.mo != nil && a.elec.study == s.mo.Study {
		a.elec.study, a.elec.playing = nil, false
	}
	s.mo, s.playing, s.mats = nil, false, nil
}

func (a *App) motionPlay(on bool) {
	if on && a.motionEnsure() == nil {
		a.notify("Motion study: %s", a.motion.failed)
		return
	}
	if on {
		a.stopAnimation()
		if st := a.motion.mo.Study; st != nil {
			a.elec.study = st // the electronics window shows the same run
		}
	}
	a.motion.playing, a.motion.last = on, time.Now()
	if a.motion.mo != nil && a.motion.mo.Study != nil {
		a.elec.playing = on
	}
}

func (a *App) motionReset() { a.motionDrop() }

// motionKeep writes the joints' values into the design.
func (a *App) motionKeep() {
	mo := a.motion.mo
	if mo == nil {
		return
	}
	mo.Keep(a.doc.D)
	a.motionDrop()
	a.doc.Commit()
}

// motionTick runs the study for the frame's time.
func (a *App) motionTick() {
	s := &a.motion
	if !s.playing || s.mo == nil {
		return
	}
	if s.built != a.doc.D || s.gen != a.doc.D.Gen() {
		a.motionDrop()
		return
	}
	now := time.Now()
	dt := math.Min(now.Sub(s.last).Seconds(), 0.05)
	if a.capture != nil {
		dt = 1.0 / 30
	}
	s.last = now
	if s.speed == 0 {
		s.speed = 1
	}
	a.motionKeys(s.mo)
	s.mo.Run(dt * float64(s.speed))
	for g, x := range s.mo.Poses() {
		m := xformMat(x)
		s.mats[g] = &m
	}
}

// motionMat is where the study draws a part (ExplodeGroup), nil when no
// study is shown or the part stays put.
func (a *App) motionMat(group int) *mgl32.Mat4 {
	if a.motion.mo == nil {
		return nil
	}
	return a.motion.mats[group]
}

func xformMat(x geom.Xform) mgl32.Mat4 {
	f := func(v float64) float32 { return float32(v) }
	return mgl32.Mat4{
		f(x.R[0].X), f(x.R[0].Y), f(x.R[0].Z), 0,
		f(x.R[1].X), f(x.R[1].Y), f(x.R[1].Z), 0,
		f(x.R[2].X), f(x.R[2].Y), f(x.R[2].Z), 0,
		f(x.T.X), f(x.T.Y), f(x.T.Z), 1,
	}
}

// motionSetting sets one of the study's settings ("key=value").
func (a *App) motionSetting(arg string) {
	var key string
	var v float64
	if _, err := fmt.Sscanf(arg, "%[^=]=%g", &key, &v); err != nil {
		for i := range arg {
			if arg[i] == '=' {
				key = arg[:i]
				fmt.Sscan(arg[i+1:], &v)
			}
		}
	}
	set := a.doc.D.MotionSettings()
	switch key {
	case "gravity":
		set.NoGravity = v == 0
	case "floor":
		set.NoFloor = v == 0
	case "fall":
		set.LooseFall = v != 0
	case "contact":
		set.NoContact = v == 0
	case "density":
		set.Density = v
	case "friction":
		set.Friction = v
	default:
		a.notify("Motion study: no setting %q", key)
		return
	}
	a.setMotionSettings(set)
}

func (a *App) setMotionSettings(set doc.MotionSettings) {
	if set == (doc.MotionSettings{}) {
		a.doc.D.Motion = nil
	} else {
		a.doc.D.Motion = &set
	}
	a.motionDrop()
	a.doc.Commit()
}

// motionWindow is the Motion study's window.
func (a *App) motionWindow() {
	s := &a.motion
	if !s.open {
		return
	}
	imgui.SetNextWindowSizeV(imgui.Vec2{X: 340, Y: 0}, imgui.CondAppearing)
	open := true
	if imgui.BeginV(ui.Icon(icMotion, "Motion study")+"###motion", &open, imgui.WindowFlagsNoSavedSettings|imgui.WindowFlagsAlwaysAutoResize) {
		label := ui.Icon(icPlay, "Run")
		if s.playing {
			label = ui.Icon(icPause, "Pause")
		}
		if imgui.Button(label + "##motionrun") {
			a.motionPlay(!s.playing)
		}
		a.markItem("btn:motion.run")
		imgui.SameLine()
		if imgui.Button("Reset##motionreset") {
			a.motionReset()
		}
		imgui.SameLine()
		imgui.BeginDisabledV(s.mo == nil)
		if imgui.Button("Keep##motionkeep") {
			a.motionKeep()
		}
		imgui.EndDisabled()
		if imgui.IsItemHovered() {
			imgui.SetTooltip("Write the joints' angles and distances into the design")
		}
		imgui.SameLine()
		speeds := []string{"1×", "0.5×", "0.25×", "0.1×"}
		vals := []float32{1, 0.5, 0.25, 0.1}
		cur := "1×"
		for i, v := range vals {
			if s.speed == v {
				cur = speeds[i]
			}
		}
		imgui.SetNextItemWidth(70)
		if imgui.BeginCombo("##motionspeed", cur) {
			for i, l := range speeds {
				if imgui.SelectableBool(l) {
					s.speed = vals[i]
				}
			}
			imgui.EndCombo()
		}
		imgui.SameLine()
		imgui.SetNextItemWidth(110)
		if imgui.BeginCombo("##motionexample", "Examples") {
			for _, e := range motionExamples {
				if imgui.SelectableBool(e.name) {
					a.motionExample(e.name)
				}
			}
			imgui.EndCombo()
		}
		if s.mo != nil && s.mo.Keyed() {
			imgui.TextColored(colOK, "Drive with W / S, turn with A / D (or the arrow keys)")
		}
		if s.mo != nil {
			imgui.PushTextWrapPosV(330)
			for _, l := range strings.Split(s.mo.Report(), " · ") {
				imgui.TextWrapped(l)
			}
			imgui.PopTextWrapPos()
		} else if s.failed != "" {
			imgui.TextColored(colWarn, s.failed)
		} else {
			imgui.TextDisabled("Gravity, the joints' springs, friction and drives, contact and the floor;")
			imgui.TextDisabled("the circuit's motors and servos when there is one.")
		}

		imgui.SeparatorText("Settings")
		set := a.doc.D.MotionSettings()
		changed := false
		grav, floor, contact := !set.NoGravity, !set.NoFloor, !set.NoContact
		if imgui.Checkbox("Gravity##mg", &grav) {
			set.NoGravity, changed = !grav, true
		}
		imgui.SameLine()
		if imgui.Checkbox("Floor##mf", &floor) {
			set.NoFloor, changed = !floor, true
		}
		imgui.SameLine()
		if imgui.Checkbox("Parts touch##mc", &contact) {
			set.NoContact, changed = !contact, true
		}
		if imgui.Checkbox("Loose parts fall##ml", &set.LooseFall) {
			changed = true
		}
		if imgui.IsItemHovered() {
			imgui.SetTooltip("A component joined to nothing and not grounded falls and rolls (a car on its wheels);\notherwise it stays where it is")
		}
		dens := float32(set.Density)
		if dens == 0 {
			dens = 1.24
		}
		imgui.SetNextItemWidth(110)
		if imgui.InputFloatV("Density g/cm³##md", &dens, 0, 0, "%.2f", 0) && dens > 0 {
			set.Density, changed = float64(dens), true
		}
		fr := float32(set.Friction)
		if fr == 0 {
			fr = 0.5
		}
		imgui.SetNextItemWidth(110)
		if imgui.InputFloatV("Friction (parts)##mfr", &fr, 0, 0, "%.2f", 0) && fr > 0 {
			set.Friction, changed = float64(fr), true
		}
		if changed {
			a.setMotionSettings(set)
		}
		imgui.TextDisabled("A joint's spring, friction and drive are in its Properties;")
		imgui.TextDisabled("a component's own density too.")

		if mo := s.mo; mo != nil {
			imgui.SeparatorText("Parts")
			shown := 0
			for _, p := range mo.Parts {
				if p.Fixed {
					continue
				}
				if shown++; shown > 12 {
					imgui.TextDisabled("…")
					break
				}
				imgui.Text(fmt.Sprintf("%s  %s g", p.Name, fmtSig(p.Mass*1000)))
			}
			if shown == 0 {
				imgui.TextColored(colWarn, "Nothing moves: join parts with revolute or slider joints, or let loose parts fall")
			}
			for _, w := range mo.Warn {
				imgui.TextColored(colWarn, w)
			}
		}
	}
	imgui.End()
	if !open {
		s.open = false
	}
}

// jointDynamics is a joint's motion-study settings in its Properties.
func (a *App) jointDynamics(f *doc.Feature, input string) {
	if !imgui.CollapsingHeaderTreeNodeFlags("Dynamics (motion study)") {
		return
	}
	lin := input == "Distance"
	unit := func(l, r string) string {
		if lin {
			return l
		}
		return r
	}
	imgui.TextDisabled("Spring " + unit("N/mm", "N·mm/°") + ", free at " + unit("mm", "°"))
	a.exprField(f, "Spring", "")
	a.exprField(f, "Spring free", "")
	imgui.TextDisabled("Damping " + unit("N·s/mm", "N·mm·s/°") + " · bearing friction " + unit("N", "N·mm"))
	a.exprField(f, "Damping", "")
	a.exprField(f, "Friction", "")
	keys := f.Inputs["Keys"]
	if keys == "" {
		keys = doc.KeysNone
	}
	if f.Inputs["Type"] == "Revolute" {
		if k, ok := a.combo("Keys##jk", keys, doc.KeyModes, nil); ok {
			f.Inputs["Keys"] = k
			if k == doc.KeysDrive && f.Inputs["Wheel"] != "1" {
				f.Inputs["Wheel"] = "1" // a drive wheel rolls on the floor
			}
			a.doc.Commit()
			keys = k
		}
		if imgui.IsItemHovered() {
			imgui.SetTooltip("Drive it from the keyboard while the study runs: W / S forward and back, A / D turn.\nDrive wheel: any way its axis points; with no steering joints the car turns as a tank does.\nSteering: an upright joint the front wheels turn on.")
		}
	} else {
		keys = doc.KeysNone
	}
	switch keys {
	case doc.KeysDrive:
		imgui.TextDisabled("Full speed °/s (0: 360), most force N·mm (0: any)")
		a.exprField(f, "Drive value", "")
		a.exprField(f, "Drive force", "")
	case doc.KeysSteer:
		imgui.TextDisabled("Full lock ° (0: 25), turning at up to °/s (0: at once)")
		a.exprField(f, "Drive value", "")
		a.exprField(f, "Drive speed", "")
	}
	drive := f.Inputs["Drive"]
	if drive == "" {
		drive = "None"
	}
	if keys != doc.KeysNone {
		drive = "" // the keys drive it
	} else if d, ok := a.combo("Drive##jd", drive, doc.DriveModes, nil); ok {
		f.Inputs["Drive"] = d
		a.doc.Commit()
	}
	switch drive {
	case "Speed":
		imgui.TextDisabled("Speed " + unit("mm/s", "°/s") + ", most force " + unit("N", "N·mm") + " (0: any)")
		a.exprField(f, "Drive value", "")
		a.exprField(f, "Drive force", "")
	case "Position":
		imgui.TextDisabled("To " + unit("mm", "°") + " at up to " + unit("mm/s", "°/s") + ", most force " + unit("N", "N·mm"))
		a.exprField(f, "Drive value", "")
		a.exprField(f, "Drive speed", "")
		a.exprField(f, "Drive force", "")
	}
	if f.Inputs["Type"] == "Revolute" {
		w := f.Inputs["Wheel"] == "1"
		if imgui.Checkbox("Wheel: rolls on the floor##jw", &w) {
			f.Inputs["Wheel"] = map[bool]string{true: "1", false: "0"}[w]
			a.doc.Commit()
		}
		if w {
			imgui.TextDisabled("Grip (friction coefficient)")
			a.exprField(f, "Grip", "")
		}
	}
}

// componentDynamics is a component's own density for motion studies.
func (a *App) componentDynamics(f *doc.Feature) {
	imgui.TextDisabled("Density g/cm³ in motion studies (empty: the study's)")
	a.exprField(f, "Density", "")
}
