//go:build !windows

package update

// markInstalled: only Windows has an installer's uninstall entry to keep
// up to date.
func markInstalled(dir, version string) {}
