package app

// Mechanisms (M23) in the app: gears and racks as primitives, springs on
// slider joints, links between two joints, and their panels.

import (
	"fmt"
	"math"
	"strings"

	imgui "github.com/AllenDang/cimgui-go/imgui"

	"forma/doc"
	"forma/ops"
)

const (
	icMechanism = 0xf085 // gears
	icGear      = 0xf013 // gear
)

func (a *App) registerMechanismCommands(c *Commands) {
	for _, k := range []string{doc.KGear, doc.KRack} {
		k := k
		label := map[string]string{doc.KGear: "Gear (an involute spur gear)", doc.KRack: "Rack (a straight rack for a gear)"}[k]
		c.add(&Command{ID: "create." + k, Label: label, Group: "Create", Icon: icGear, Enabled: func() bool { return a.sk == nil },
			Run: func(arg string) {
				f, err := a.doc.AddPrim(k, parseInputs(arg))
				if err != nil {
					a.notify("%s: %v", doc.KindLabel(k), err)
				}
				a.browserSel, a.multi = bodyKey(f.ID, 0), nil
				a.sel = a.sel[:0]
			}})
	}
	c.add(&Command{ID: "assemble.spring", Label: "Spring (on the selected slider joint)", Group: "Assemble", Icon: icMechanism,
		Enabled: func() bool { return springable(a.selFeature()) },
		Run: func(arg string) {
			j := a.selFeature()
			if !springable(j) {
				a.notify("Spring: pick a slider joint in the timeline first")
				return
			}
			f := doc.NewSpring(j)
			for k, v := range parseInputs(arg) {
				f.Inputs[k] = v
			}
			a.doc.D.Insert(f)
			a.doc.Commit()
			a.browserSel, a.multi = bodyKey(f.ID, 0), nil
			if f.Err != "" {
				a.notify("Spring: %s", f.Err)
				return
			}
			a.notify("Spring on %s: set where it starts and ends along the joint", j.Name)
		}})
	c.add(&Command{ID: "assemble.link", Label: "Link two joints (the driver, then Ctrl+click the follower)", Group: "Assemble", Icon: icMechanism,
		Enabled: func() bool { _, _, ok := a.linkPair(); return ok },
		Run: func(arg string) {
			dj, fj, ok := a.linkPair()
			if !ok {
				a.notify("Link: pick the driving joint, then Ctrl+click the joint it drives")
				return
			}
			f := doc.NewLink(dj, fj)
			for k, v := range parseInputs(arg) {
				f.Inputs[k] = v
			}
			a.doc.D.Insert(f)
			a.doc.Commit()
			a.browserSel, a.multi = bodyKey(f.ID, 0), nil
			if f.Err != "" {
				a.notify("Link: %s", f.Err)
				return
			}
			a.notify("%s now drives %s", dj.Name, fj.Name)
		}})
	c.add(&Command{ID: "browser.pick", Label: "Pick steps by name (the first, then the others as Ctrl+clicks)", Group: "Design",
		Run: func(arg string) {
			a.browserSel, a.multi = 0, nil
			for _, name := range strings.Split(arg, ",") {
				name = strings.TrimSpace(name)
				for _, f := range a.doc.D.Features {
					if f.Name != name {
						continue
					}
					if a.browserSel == 0 {
						a.browserSel = bodyKey(f.ID, 0)
					} else {
						a.multi = append(a.multi, bodyKey(f.ID, 0))
					}
					break
				}
			}
		}})
}

// parseInputs reads "Name=expr,…".
func parseInputs(arg string) map[string]string {
	in := map[string]string{}
	for _, kv := range strings.Split(arg, ",") {
		if name, val, ok := strings.Cut(kv, "="); ok {
			in[strings.TrimSpace(name)] = strings.TrimSpace(val)
		}
	}
	return in
}

// springable: a joint a spring can go on (it slides).
func springable(f *doc.Feature) bool {
	return f != nil && f.Kind == doc.KJoint && (f.Inputs["Type"] == "Slider" || f.Inputs["Type"] == "Cylindrical")
}

// linkPair is the two joints picked for a link: the first picked drives.
func (a *App) linkPair() (*doc.Feature, *doc.Feature, bool) {
	var js []*doc.Feature
	for _, id := range a.pickedIDs() {
		if f := a.doc.D.Feature(featureOf(id)); f != nil && f.Kind == doc.KJoint && doc.MotionInput(f) != "" {
			js = append(js, f)
		}
	}
	if len(js) != 2 {
		return nil, nil, false
	}
	return js[0], js[1], true
}

var axisNames = []string{"X", "Y", "Z", "-X", "-Y", "-Z"}

// mechanismProperties draws a gear's, a rack's, a spring's or a link's
// panel (false: not one of them).
func (a *App) mechanismProperties(f *doc.Feature) bool {
	switch f.Kind {
	case doc.KGear:
		a.exprField(f, "Teeth", "")
		a.exprField(f, "Module", " mm")
		a.exprField(f, "Thickness", " mm")
		a.exprField(f, "Bore", " mm")
		if g, err := a.doc.D.GearSpecOf(f); err == nil && g.Teeth > 0 {
			imgui.TextDisabled(fmt.Sprintf("Pitch Ø %s mm, tip Ø %s mm", fmtLen(2*g.Pitch()), fmtLen(2*g.Tip())))
			imgui.TextDisabled(fmt.Sprintf("Meshes with a %d-tooth gear %s mm away", g.Teeth, fmtLen(g.Module*float64(g.Teeth))))
		}
		imgui.SeparatorText("Teeth")
		a.exprField(f, "Pressure angle", "°")
		a.exprField(f, "Backlash", " mm")
		a.exprField(f, "Segment", "°")
		imgui.SetItemTooltip("How much of the round has teeth: under 360 a sector gear")
		a.exprField(f, "Phase", "°")
		imgui.SetItemTooltip("Turns the teeth round the axis, to line them up with another gear's gaps")
		imgui.SeparatorText("Place")
		a.axisCombo(f, "Axis")
		for _, k := range []string{"X", "Y", "Z"} {
			a.exprField(f, k, " mm")
		}
		imgui.TextDisabled("Its centre; the thickness goes along the axis")
	case doc.KRack:
		a.exprField(f, "Teeth", "")
		a.exprField(f, "Module", " mm")
		a.exprField(f, "Width", " mm")
		a.exprField(f, "Base", " mm")
		if m, err := a.doc.D.Eval(f.Inputs["Module"]); err == nil {
			if n, err := a.doc.D.Eval(f.Inputs["Teeth"]); err == nil {
				imgui.TextDisabled(fmt.Sprintf("%s mm long", fmtLen(ops.RackSpec{Module: m, Teeth: int(math.Round(n))}.Length())))
			}
		}
		imgui.SeparatorText("Teeth")
		a.exprField(f, "Pressure angle", "°")
		a.exprField(f, "Backlash", " mm")
		imgui.SeparatorText("Place")
		a.axisCombo(f, "Along")
		a.axisCombo(f, "Teeth toward")
		for _, k := range []string{"X", "Y", "Z"} {
			a.exprField(f, k, " mm")
		}
		imgui.TextDisabled("The start of its pitch line")
	case doc.KSpring:
		if j := a.doc.D.Feature(f.Ref); j != nil {
			imgui.TextDisabled("On " + j.Name)
		}
		a.mechanismNote(f)
		a.exprField(f, "Wire", " mm")
		a.exprField(f, "Diameter", " mm")
		imgui.SetItemTooltip("Its outside diameter")
		a.exprField(f, "Coils", "")
		a.exprField(f, "Free length", " mm")
		if m, ok := a.combo("Material", f.Inputs["Material"], doc.SpringMaterialNames, nil); ok {
			f.Inputs["Material"] = m
			a.doc.Commit()
		}
		ground := f.Inputs["Ground ends"] != "0"
		if imgui.Checkbox("Closed, ground ends", &ground) {
			f.Inputs["Ground ends"] = map[bool]string{true: "1", false: "0"}[ground]
			a.doc.Commit()
		}
		imgui.SeparatorText("Ends")
		a.exprField(f, "Start", " mm")
		imgui.SetItemTooltip("Its foot, on the fixed part: along the joint's axis from its origin")
		a.exprField(f, "End", " mm")
		imgui.SetItemTooltip("Its top, on the moving part: along the axis with the joint at 0")
		imgui.TextDisabled("In a motion study it pushes the slider")
	case doc.KLink:
		if len(f.Sources) == 2 {
			imgui.TextDisabled(fmt.Sprintf("%s drives %s", a.featName(f.Sources[0]), a.featName(f.Sources[1])))
		}
		a.mechanismNote(f)
		if t, ok := a.combo("Type", f.Inputs["Type"], doc.LinkTypes, nil); ok {
			f.Inputs["Type"] = t
			f.Inputs["Ratio"], f.Inputs["Offset"] = "auto", ""
			a.doc.Commit()
		}
		if f.Inputs["Type"] != "Cam" {
			if r := strings.TrimSpace(f.Inputs["Ratio"]); r == "" || strings.EqualFold(r, "auto") {
				v := f.Inputs["Ratio"]
				imgui.SetNextItemWidth(130)
				imgui.InputTextWithHint("Ratio##"+fmt.Sprint(f.ID), "auto", &v, imgui.InputTextFlagsAutoSelectAll, nil)
				if v != f.Inputs["Ratio"] {
					f.Inputs["Ratio"] = v
				}
				if imgui.IsItemDeactivatedAfterEdit() {
					a.doc.Commit()
				}
			} else {
				a.exprField(f, "Ratio", "")
			}
			imgui.SetItemTooltip("The follower's ° or mm per the driver's; auto: from the gears on the joints' axes")
		}
		a.exprField(f, "Offset", "")
		imgui.SetItemTooltip("The follower's value with the driver at 0 (set when the link was made, so nothing jumped)")
		if r, cam := f.LinkRatio(); r != 0 && !cam {
			imgui.TextDisabled(fmt.Sprintf("%.4g of the follower per the driver's unit", r))
		}
		if imgui.SmallButton("Swap driver and follower") && len(f.Sources) == 2 {
			f.Sources[0], f.Sources[1] = f.Sources[1], f.Sources[0]
			f.Inputs["Ratio"], f.Inputs["Offset"] = "auto", ""
			a.doc.Commit()
		}
		imgui.TextWrapped("Move the driver (its slider, Play or a motion study) and the follower goes with it.")
	default:
		return false
	}
	for k := range f.Bodies {
		if it := a.doc.Body(bodyKey(f.ID, k)); it != nil {
			a.bodyInfo(it)
		}
	}
	return true
}

// mechanismNote is a step's worked-out figures (a spring's rate, a link's
// ratio), kept in its Warn.
func (a *App) mechanismNote(f *doc.Feature) {
	if f.Warn != "" && f.Err == "" {
		imgui.PushStyleColorVec4(imgui.ColText, colOK)
		imgui.TextWrapped(f.Warn)
		imgui.PopStyleColor()
	}
}

func (a *App) axisCombo(f *doc.Feature, key string) {
	if v, ok := a.combo(key, f.Inputs[key], axisNames, nil); ok {
		f.Inputs[key] = v
		a.doc.Commit()
	}
}

// jointMechanisms is a joint panel's line on what drives it and its
// springs, with buttons to add them.
func (a *App) jointMechanisms(f *doc.Feature) {
	if l := a.doc.D.LinkedBy(f.ID); l != nil {
		imgui.PushStyleColorVec4(imgui.ColText, colWarn)
		imgui.TextWrapped(fmt.Sprintf("Driven by %s from %s", l.Name, a.featName(l.Sources[0])))
		imgui.PopStyleColor()
	}
	for _, g := range a.doc.D.Features {
		if g.Kind == doc.KSpring && g.Ref == f.ID && g.Active {
			imgui.TextDisabled(fmt.Sprintf("%s: %s", g.Name, g.Warn))
		}
	}
	if springable(f) {
		if imgui.SmallButton("Add a spring") {
			a.cmds.Run("assemble.spring", "")
		}
		a.markItem("btn:joint.spring")
	}
	if dj, fj, ok := a.linkPair(); ok {
		if imgui.SmallButton(fmt.Sprintf("Link: %s drives %s", dj.Name, fj.Name)) {
			a.cmds.Run("assemble.link", "")
		}
	} else {
		imgui.TextDisabled("Ctrl+click another joint to link the two")
	}
}
