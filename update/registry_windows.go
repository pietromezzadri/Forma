package update

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// uninstallKey is the uninstall entry Forma's installer (tools/release/forma.iss,
// its AppId) writes for the current user.
var uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{294A4D09-EEF6-4D5D-B508-CD4335338BC6}_is1`

// markInstalled keeps the installer's uninstall entry (Settings → Apps)
// showing the version an update put in dir, when dir is where the installer
// put Forma.
func markInstalled(dir, version string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return // not installed by the installer (a zip unpacked somewhere)
	}
	defer k.Close()
	loc, _, err := k.GetStringValue("InstallLocation")
	if err != nil || !samePath(loc, dir) {
		return
	}
	k.SetStringValue("DisplayVersion", version)
	k.SetStringValue("DisplayName", "Forma")
}

func samePath(a, b string) bool {
	clean := func(p string) string { return strings.ToLower(filepath.Clean(strings.TrimRight(p, `\/`))) }
	if clean(a) == clean(b) {
		return true
	}
	ra, ea := filepath.EvalSymlinks(a)
	rb, eb := filepath.EvalSymlinks(b)
	return ea == nil && eb == nil && clean(ra) == clean(rb)
}
