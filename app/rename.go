package app

import (
	"strconv"
	"strings"

	imgui "github.com/AllenDang/cimgui-go/imgui"

	"forma/doc"
)

// Steps (sketches and operations) are renamed in place: Rename in a step's
// right-click menu, F2 with a step picked, or a double-click on a step in
// the timeline (not a sketch: that opens it) puts a name field where the
// step is shown. Enter or a click elsewhere keeps the name, Esc drops it.

type renameState struct {
	id     int    // the step being renamed
	where  string // "timeline" or "browser": where its field is
	buf    string
	focus  bool
	frames int
}

func (a *App) startRename(f *doc.Feature, where string) {
	if where == "browser" && !a.hasBrowserRow(f) {
		where = "timeline"
	}
	a.rename = renameState{id: f.ID, where: where, buf: f.Name, focus: true}
}

// renameField draws the name field in place of f's entry when f is being
// renamed there, and reports whether it did.
func (a *App) renameField(f *doc.Feature, where string, width float32) bool {
	r := &a.rename
	if r.id != f.ID || r.where != where {
		return false
	}
	if r.focus {
		imgui.SetKeyboardFocusHere()
		r.focus = false
	}
	imgui.SetNextItemWidth(width)
	imgui.InputTextWithHint("##rename"+where, "name", &r.buf, imgui.InputTextFlagsAutoSelectAll, nil)
	a.markItem("rename")
	r.frames++
	if imgui.IsItemDeactivated() || (r.frames > 3 && !imgui.IsItemActive()) {
		name := strings.TrimSpace(r.buf)
		if !imgui.IsKeyPressedBool(imgui.KeyEscape) && name != "" && name != f.Name {
			f.Name = name
			a.doc.Commit()
		}
		*r = renameState{}
	}
	return true
}

// defaultName: the step still has the name it was given (Extrude 3), not
// one of the user's.
func defaultName(f *doc.Feature) bool {
	label := doc.KindLabel(f.Kind)
	if label == "" || !strings.HasPrefix(f.Name, label+" ") {
		return false
	}
	_, err := strconv.Atoi(strings.TrimPrefix(f.Name, label+" "))
	return err == nil
}

// usesSketch: g is built from sketch s's profiles.
func usesSketch(g, s *doc.Feature) bool {
	for _, p := range g.Profiles {
		if p.Sketch == s.ID {
			return true
		}
	}
	return false
}

// hasBrowserRow: f has a row of its own in the browser (a body, sketch or
// mesh of its); a move or a joint is renamed in the timeline.
func (a *App) hasBrowserRow(f *doc.Feature) bool {
	for _, b := range a.doc.Bodies {
		if b.F == f {
			return true
		}
	}
	for _, s := range a.doc.Sketches {
		if s.F == f {
			return true
		}
	}
	for _, m := range a.doc.Meshes {
		if m.F == f {
			return true
		}
	}
	return false
}

func (a *App) registerRenameCommands(c *Commands) {
	c.add(&Command{ID: "edit.rename", Label: "Rename the picked step", Group: "Edit", Shortcut: "F2",
		Enabled: func() bool { return a.selFeature() != nil },
		Run: func(arg string) {
			if f := a.selFeature(); f != nil {
				if arg != "" {
					f.Name = arg // scripts: the name itself
					a.doc.Commit()
					return
				}
				a.startRename(f, "timeline")
			}
		}})
}

// nameField is the Properties panel's Name row: typed names show at once
// and are kept (one undo step) when the field is left.
func (a *App) nameField(f *doc.Feature) {
	imgui.AlignTextToFramePadding()
	imgui.Text("Name")
	imgui.SameLine()
	imgui.SetNextItemWidth(-1)
	name := f.Name
	imgui.InputTextWithHint("##name", doc.KindLabel(f.Kind), &name, 0, nil)
	a.markItem("prop:Name")
	if name != f.Name && strings.TrimSpace(name) != "" {
		f.Name = name
	}
	if imgui.IsItemDeactivatedAfterEdit() {
		f.Name = strings.TrimSpace(f.Name)
		a.doc.Commit()
	}
	imgui.SetItemTooltip("Shown in the timeline and the browser; F2 or a double-click on a step renames it there too")
}

// section is a collapsible group of the Properties panel, open the first
// time it is shown when open is set; ImGui remembers it after.
func section(label string, open bool) bool {
	var fl imgui.TreeNodeFlags
	if open {
		fl = imgui.TreeNodeFlagsDefaultOpen
	}
	return imgui.CollapsingHeaderTreeNodeFlagsV(label, fl)
}
