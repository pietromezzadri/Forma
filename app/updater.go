package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	imgui "github.com/AllenDang/cimgui-go/imgui"

	"forma/ui"
	"forma/update"
)

// updatePrefs are kept in the config folder (update.json).
type updatePrefs struct {
	NoAutoCheck bool      `json:"noAutoCheck,omitempty"` // don't look when Forma starts
	LastCheck   time.Time `json:"lastCheck"`
	Skip        string    `json:"skip,omitempty"` // a version the user chose to skip
}

// updateState is the updater: what the last check found, an install under
// way and the Update window.
type updateState struct {
	prefs     updatePrefs
	loaded    bool
	dry       bool    // a capture: the user's update.json is neither read nor written
	startT    float64 // seconds since start, until the check at start
	autoDone  bool
	show      bool // the Update window is open
	manual    bool // the user asked (so "up to date" is said)
	checking  bool // asking GitHub
	rel       *update.Release
	err       string // the last check's or install's failure
	busy      bool   // installing
	stage     string // what the install is doing
	frac      float64
	installed string // the version put in place (Forma restarts into it)
}

// autoCheckAfter is how long after starting Forma looks for a new version,
// and autoCheckEvery how long it leaves between looks.
const (
	autoCheckAfter = 4.0
	autoCheckEvery = 20 * time.Hour
)

func updatePrefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "Forma", "update.json")
}

func (u *updateState) load() {
	if u.loaded {
		return
	}
	u.loaded = true
	if u.dry {
		return
	}
	if b, err := os.ReadFile(updatePrefsPath()); err == nil {
		json.Unmarshal(b, &u.prefs)
	}
}

func (u *updateState) save() {
	if u.dry {
		return
	}
	b, _ := json.MarshalIndent(u.prefs, "", "  ")
	os.MkdirAll(filepath.Dir(updatePrefsPath()), 0o755)
	os.WriteFile(updatePrefsPath(), b, 0o644)
}

// available is a newer release than this one the user hasn't skipped (or
// asked about).
func (u *updateState) available() bool {
	return u.rel != nil && update.Newer(u.rel.Version, Version) && u.installed == ""
}

// updateTick looks for a new version once Forma has been up a moment (at
// most once in autoCheckEvery, and never in a capture).
func (a *App) updateTick(dt float64) {
	u := &a.upd
	if a.capture != nil || u.autoDone {
		return
	}
	if u.startT += dt; u.startT < autoCheckAfter {
		return
	}
	u.autoDone = true
	u.load()
	if u.prefs.NoAutoCheck || time.Since(u.prefs.LastCheck) < autoCheckEvery {
		return
	}
	a.checkForUpdate(false)
}

// checkForUpdate asks GitHub for the latest release on a goroutine. Asked
// by the user, it opens the Update window with the answer; at start it only
// says something when there is a new version.
func (a *App) checkForUpdate(manual bool) {
	u := &a.upd
	u.load()
	if manual {
		u.show, u.manual = true, true
	}
	if u.checking || u.busy {
		return
	}
	u.checking, u.err = true, ""
	go func() {
		rel, err := update.Client{}.Latest(context.Background())
		a.post(func() {
			u.checking = false
			if err != nil {
				log.Printf("update check: %v", err)
				if manual {
					u.err = err.Error()
				}
				return
			}
			u.rel = rel
			u.prefs.LastCheck = time.Now()
			u.save()
			log.Printf("update check: latest Forma %s, this is %s", rel.Version, Version)
			if !manual && u.available() && rel.Version != u.prefs.Skip {
				a.notify("Forma %s is available: Help → Check for updates", rel.Version)
			}
		})
	}()
}

// installUpdate downloads the release and puts it in place, on a goroutine.
func (a *App) installUpdate() {
	u := &a.upd
	if u.busy || u.rel == nil {
		return
	}
	rel := u.rel
	u.busy, u.err, u.stage, u.frac = true, "", "starting", -1
	go func() {
		err := update.Installer{}.Install(context.Background(), rel, func(stage string, frac float64) {
			a.post(func() { u.stage, u.frac = stage, frac })
		})
		a.post(func() {
			u.busy = false
			if err != nil {
				u.err = err.Error()
				log.Printf("update: %v", err)
				return
			}
			u.installed = rel.Version
			log.Printf("update: Forma %s is installed", rel.Version)
			a.notify("Forma %s is installed: restart to use it", rel.Version)
		})
	}()
}

// restartForUpdate quits (asking about unsaved changes first) and starts
// the new version, with the design open again.
func (a *App) restartForUpdate() {
	a.whenSaved("restarting", func() {
		var args []string
		if a.doc.Path != "" {
			args = append(args, a.doc.Path)
		}
		if a.capture != nil {
			log.Printf("update: would restart Forma %s with %q", a.upd.installed, args)
			return
		}
		if err := (update.Installer{}).Restart(args...); err != nil {
			a.upd.err = "Couldn't start the new version: " + err.Error() + ". Start Forma again yourself."
			return
		}
		a.leave, a.quit = true, true
	})
}

// cleanAfterUpdate removes the files the last update replaced (Windows
// keeps a running program's file until it has quit).
func cleanAfterUpdate() {
	if update.Dev(Version) {
		return
	}
	update.Installer{}.Cleanup()
}

// openArgs opens a design named on the command line (a restart after an
// update reopens the one that was open).
func (a *App) openArgs() {
	for _, p := range os.Args[1:] {
		if strings.HasSuffix(strings.ToLower(p), ".forma") {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				a.openFile(p)
				return
			}
		}
	}
}

// openURL opens a web page in the browser.
func openURL(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err == nil {
		go cmd.Wait()
	}
}

// updateButton is the status bar's note of a new version (or of one
// installed and waiting for a restart); it opens the Update window.
func (a *App) updateButton() {
	u := &a.upd
	label := a.updateLabel()
	if label == "" {
		return
	}
	imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: 8, Y: 0})
	imgui.PushStyleColorVec4(imgui.ColButton, imgui.Vec4{X: 0.2, Y: 0.45, Z: 0.3, W: 1})
	if imgui.SmallButton(ui.Icon(ui.FaDownload, label) + "##updbtn") {
		u.show = true
	}
	imgui.PopStyleColor()
	imgui.PopStyleVar()
	a.markItem("btn:update.bar")
	if imgui.IsItemHovered() {
		imgui.SetTooltip("A new version of Forma: click for what's new and to install it")
	}
	imgui.SameLine()
}

// updateLabel is the status bar button's text, "" when there is none.
func (a *App) updateLabel() string {
	u := &a.upd
	switch {
	case u.installed != "":
		return "Restart to update"
	case u.busy:
		return "Updating…"
	case u.available() && u.rel.Version != u.prefs.Skip:
		return "Update to " + u.rel.Version
	}
	return ""
}

// updateButtonWidth is how much room the button takes in the status bar.
func (a *App) updateButtonWidth() float32 {
	l := a.updateLabel()
	if l == "" {
		return 0
	}
	return imgui.CalcTextSize(ui.Icon(ui.FaDownload, l)).X + 16 + imgui.CurrentStyle().ItemSpacing().X
}

// updateWindow is Help → Check for updates: the version found, its notes,
// and installing it.
func (a *App) updateWindow() {
	u := &a.upd
	if !u.show {
		return
	}
	vp := imgui.MainViewport()
	imgui.SetNextWindowPosV(imgui.Vec2{X: vp.Pos().X + vp.Size().X/2, Y: vp.Pos().Y + vp.Size().Y/2}, imgui.CondAppearing, imgui.Vec2{X: 0.5, Y: 0.5})
	imgui.SetNextWindowSizeV(imgui.Vec2{X: 520, Y: 0}, imgui.CondAppearing)
	if !imgui.BeginV("Update Forma###update", &u.show, imgui.WindowFlagsNoCollapse|imgui.WindowFlagsAlwaysAutoResize|imgui.WindowFlagsNoSavedSettings|imgui.WindowFlagsNoDocking) {
		imgui.End()
		return
	}
	defer imgui.End()
	green := imgui.Vec4{X: 0.45, Y: 0.85, Z: 0.5, W: 1}
	red := imgui.Vec4{X: 1, Y: 0.45, Z: 0.4, W: 1}
	imgui.PushTextWrapPosV(500)
	defer imgui.PopTextWrapPos()

	switch {
	case u.installed != "":
		imgui.TextColored(green, ui.Icon(ui.FaCheck, fmt.Sprintf("Forma %s is installed.", u.installed)))
		imgui.TextWrapped("Restart Forma to use it. If you go on working, the new version starts the next time you open Forma.")
		imgui.Spacing()
		if imgui.Button(ui.Icon(ui.FaRotate, "Restart now")) {
			u.show = false
			a.restartForUpdate()
		}
		a.markItem("btn:update.restart")
		imgui.SameLine()
		if imgui.Button("Later") {
			u.show = false
		}
		a.markItem("btn:update.later")
	case u.checking:
		imgui.TextUnformatted("Looking for a new version…")
	case u.rel == nil:
		if u.err != "" {
			imgui.TextColored(red, "Couldn't check for updates")
			imgui.TextWrapped(u.err)
			imgui.Spacing()
			if imgui.Button("Try again") {
				a.checkForUpdate(true)
			}
			a.markItem("btn:update.retry")
		}
	case !update.Newer(u.rel.Version, Version):
		imgui.TextColored(green, ui.Icon(ui.FaCheck, "Forma is up to date."))
		if update.Dev(Version) {
			imgui.TextWrapped(fmt.Sprintf("This is %s, built from source; the latest release is %s.", Version, u.rel.Version))
		} else {
			imgui.TextWrapped(fmt.Sprintf("You have %s, the latest version.", Version))
		}
	default:
		a.updateOffer(u, red)
	}

	imgui.Spacing()
	imgui.Separator()
	auto := !u.prefs.NoAutoCheck
	if imgui.Checkbox("Check for updates when Forma starts", &auto) {
		u.prefs.NoAutoCheck = !auto
		u.save()
	}
	a.markItem("btn:update.auto")
}

// updateOffer shows a newer release: what's in it, and the install.
func (a *App) updateOffer(u *updateState, red imgui.Vec4) {
	r := u.rel
	imgui.Text(fmt.Sprintf("Forma %s is available", r.Version))
	when := ""
	if !r.Published.IsZero() {
		when = "Published " + r.Published.Local().Format("2 January 2006") + " · "
	}
	have := "You have " + Version + "."
	if when != "" {
		have = when + "you have " + Version + "."
	}
	imgui.TextDisabled(have)
	if strings.TrimSpace(r.Notes) != "" {
		imgui.Spacing()
		if imgui.BeginChildStrV("##notes", imgui.Vec2{X: 500, Y: 240}, imgui.ChildFlagsBorders, 0) {
			notes(r.Notes)
		}
		imgui.EndChild()
	}
	imgui.Spacing()
	if u.busy {
		frac := float32(u.frac)
		if frac < 0 {
			frac = float32(-1 * imgui.Time())
		}
		imgui.ProgressBarV(frac, imgui.Vec2{X: 500, Y: 0}, u.stage)
		return
	}
	if u.err != "" {
		imgui.TextColored(red, "The update didn't go through")
		imgui.TextWrapped(u.err)
		imgui.Spacing()
	}
	why := ""
	if update.Dev(Version) {
		why = "This is a build from source, so it can't replace itself: download the release, or build the new version."
	} else if err := (update.Installer{}).Writable(); err != nil {
		why = err.Error()
	}
	if why != "" {
		imgui.TextWrapped(why)
		imgui.Spacing()
	} else {
		size := ""
		if name, err := update.ArchiveName(r.Version, runtime.GOOS, runtime.GOARCH); err == nil {
			if as, ok := r.Asset(name); ok && as.Size > 0 {
				size = fmt.Sprintf(" (%.0f MB)", float64(as.Size)/(1<<20))
			}
		}
		if imgui.Button(ui.Icon(ui.FaDownload, "Download and install"+size)) {
			a.installUpdate()
		}
		a.markItem("btn:update.install")
		if imgui.IsItemHovered() {
			imgui.SetTooltip("Downloads the release from GitHub, checks it against its SHA-256 sum\nand puts it in place of this one. Your designs aren't touched.")
		}
		imgui.SameLine()
	}
	if imgui.Button(ui.Icon(ui.FaGlobe, "Release page")) && r.Page != "" {
		openURL(r.Page)
	}
	a.markItem("btn:update.page")
	imgui.SameLine()
	if imgui.Button("Skip this version") {
		u.prefs.Skip = r.Version
		u.save()
		u.show = false
	}
	a.markItem("btn:update.skip")
}

// notes draws release notes written in Markdown: headings, bullets and
// paragraphs (no links or emphasis).
func notes(md string) {
	clean := strings.NewReplacer("**", "", "__", "", "`", "")
	for _, line := range strings.Split(md, "\n") {
		line = strings.TrimRight(line, "\r ")
		t := strings.TrimSpace(line)
		switch {
		case t == "":
			imgui.Spacing()
		case strings.HasPrefix(t, "#"):
			imgui.SeparatorText(clean.Replace(strings.TrimSpace(strings.TrimLeft(t, "#"))))
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* "):
			imgui.Bullet()
			imgui.TextWrapped(clean.Replace(t[2:]))
		default:
			imgui.TextWrapped(clean.Replace(t))
		}
	}
}
