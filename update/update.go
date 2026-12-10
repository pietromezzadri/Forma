// Package update keeps Forma up to date: it asks GitHub for the latest
// release, downloads the archive for this system, checks it against the
// release's SHA256SUMS.txt and puts the new files in place of the running
// program's, so the next start is the new version.
//
// Windows and Linux: the program's folder (where the release archive was
// unpacked) gets the archive's files; each file replaced is first renamed
// to <name>.forma-old (Windows lets a running program be renamed, not
// overwritten) and the leftovers are removed at the next start (Cleanup).
// macOS: the Forma.app bundle is swapped for the new one.
//
// It has no window, so it is tested headlessly against a local server.
package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Repo is the GitHub repository releases come from.
var Repo = "pietromezzadri/Forma"

// APIBase is GitHub's API; $FORMA_UPDATE_API points it elsewhere (a local
// server serving a release, to try an update end to end).
var APIBase = "https://api.github.com"

// SumsName is the checksum file every release carries.
const SumsName = "SHA256SUMS.txt"

// oldSuffix marks a replaced file left for Cleanup.
const oldSuffix = ".forma-old"

// Release is a published release.
type Release struct {
	Version   string    // "0.7.1" (the tag without its v)
	Tag       string    // "v0.7.1"
	Name      string    // "Forma 0.7.1"
	Notes     string    // the release notes (Markdown)
	Page      string    // the release's web page
	Published time.Time // when it was published
	Assets    []Asset
}

// Asset is a file attached to a release.
type Asset struct {
	Name string
	URL  string // where it is downloaded from
	Size int64
}

// Client is what talks to GitHub; the zero value uses the real one.
type Client struct {
	HTTP *http.Client // default: a client with a 60 s timeout per request
	API  string       // default $FORMA_UPDATE_API, else APIBase
}

func (c Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 10 * time.Minute}
}

func (c Client) api() string {
	if c.API != "" {
		return strings.TrimRight(c.API, "/")
	}
	if v := os.Getenv("FORMA_UPDATE_API"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return APIBase
}

// Latest is the latest release (GitHub's: not a draft or a pre-release).
func (c Client) Latest(ctx context.Context) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", c.api()+"/repos/"+Repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Forma-updater")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("asking for the latest release: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("no release has been published")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("asking for the latest release: %s", resp.Status)
	}
	var gh struct {
		Tag       string    `json:"tag_name"`
		Name      string    `json:"name"`
		Body      string    `json:"body"`
		Page      string    `json:"html_url"`
		Published time.Time `json:"published_at"`
		Assets    []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&gh); err != nil {
		return nil, fmt.Errorf("reading the latest release: %v", err)
	}
	r := &Release{Version: strings.TrimPrefix(gh.Tag, "v"), Tag: gh.Tag, Name: gh.Name, Notes: gh.Body, Page: gh.Page, Published: gh.Published}
	for _, a := range gh.Assets {
		r.Assets = append(r.Assets, Asset{Name: a.Name, URL: a.URL, Size: a.Size})
	}
	if _, ok := parse(r.Version); !ok {
		return nil, fmt.Errorf("the latest release's tag %q is not a version", gh.Tag)
	}
	return r, nil
}

// version is a parsed MAJOR.MINOR.PATCH[-pre].
type version struct {
	n   [3]int
	pre string
}

func parse(s string) (version, bool) {
	var v version
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		if s[i] == '-' {
			v.pre = s[i+1:]
			if j := strings.IndexByte(v.pre, '+'); j >= 0 {
				v.pre = v.pre[:j]
			}
		}
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.n[i] = n
	}
	return v, true
}

// Compare orders two versions: -1, 0 or 1. A pre-release (0.8.0-dev) comes
// before its release (0.8.0) and after the one before (0.7.1); something
// that isn't a version comes before every version.
func Compare(a, b string) int {
	va, oka := parse(a)
	vb, okb := parse(b)
	switch {
	case !oka && !okb:
		return 0
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for i := range va.n {
		if va.n[i] != vb.n[i] {
			if va.n[i] < vb.n[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case va.pre == vb.pre:
		return 0
	case va.pre == "":
		return 1
	case vb.pre == "":
		return -1
	case va.pre < vb.pre:
		return -1
	}
	return 1
}

// Newer says whether latest is a newer version than current.
func Newer(latest, current string) bool { return Compare(latest, current) > 0 }

// Dev says whether a version is a build from source (0.8.0-dev): such a
// build can't be replaced (go run runs it from a temporary folder).
func Dev(v string) bool {
	p, ok := parse(v)
	return !ok || strings.Contains(p.pre, "dev")
}

// ArchiveName is the release archive for a system, as tools/release names
// it.
func ArchiveName(ver, goos, goarch string) (string, error) {
	switch {
	case goos == "windows" && goarch == "amd64":
		return "forma-" + ver + "-windows-x64.zip", nil
	case goos == "linux" && goarch == "amd64":
		return "forma-" + ver + "-linux-x64.tar.gz", nil
	case goos == "darwin" && (goarch == "amd64" || goarch == "arm64"):
		return "forma-" + ver + "-macos-universal.zip", nil
	}
	return "", fmt.Errorf("no Forma release is built for %s/%s", goos, goarch)
}

// Asset finds a release's file by name.
func (r *Release) Asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// Progress is told what is happening and how far through it (0..1, or -1
// when it can't tell).
type Progress func(stage string, frac float64)

// Installer replaces an installed Forma with a release.
type Installer struct {
	Client
	Exe    string // the running program (default os.Executable)
	GOOS   string // default runtime.GOOS
	GOARCH string // default runtime.GOARCH
}

func (in Installer) goos() string {
	if in.GOOS != "" {
		return in.GOOS
	}
	return runtime.GOOS
}

func (in Installer) goarch() string {
	if in.GOARCH != "" {
		return in.GOARCH
	}
	return runtime.GOARCH
}

func (in Installer) exe() (string, error) {
	p := in.Exe
	if p == "" {
		var err error
		if p, err = os.Executable(); err != nil {
			return "", err
		}
	}
	if q, err := filepath.EvalSymlinks(p); err == nil {
		p = q
	}
	return filepath.Abs(p)
}

// Target is what an update replaces: on macOS the Forma.app bundle the
// program runs from, elsewhere the program's folder.
func (in Installer) Target() (string, error) {
	exe, err := in.exe()
	if err != nil {
		return "", err
	}
	if in.goos() != "darwin" {
		return filepath.Dir(exe), nil
	}
	macos := filepath.Dir(exe)               // Forma.app/Contents/MacOS
	app := filepath.Dir(filepath.Dir(macos)) // Forma.app
	if filepath.Base(filepath.Dir(macos)) != "Contents" || !strings.HasSuffix(app, ".app") {
		return "", fmt.Errorf("Forma isn't running from an app bundle (%s)", exe)
	}
	if strings.Contains(filepath.ToSlash(app), "/AppTranslocation/") {
		return "", errors.New("macOS runs Forma from a read-only copy: move Forma.app into Applications (or any folder), open it from there and update again")
	}
	return app, nil
}

// Writable says why an update can't be put in place, or nil when it can.
func (in Installer) Writable() error {
	t, err := in.Target()
	if err != nil {
		return err
	}
	dir := t
	if in.goos() == "darwin" {
		dir = filepath.Dir(t)
	}
	f, err := os.CreateTemp(dir, ".forma-write-*")
	if err != nil {
		return fmt.Errorf("Forma can't write to %s: download the new version from the website instead", dir)
	}
	f.Close()
	os.Remove(f.Name())
	return nil
}

// Install downloads the release's archive for this system, checks its
// SHA-256 and puts it in place. Forma keeps running as it was; the new
// version is what starts next (Restart).
func (in Installer) Install(ctx context.Context, r *Release, progress Progress) error {
	if progress == nil {
		progress = func(string, float64) {}
	}
	name, err := ArchiveName(r.Version, in.goos(), in.goarch())
	if err != nil {
		return err
	}
	arch, ok := r.Asset(name)
	if !ok {
		return fmt.Errorf("release %s has no %s", r.Version, name)
	}
	sums, ok := r.Asset(SumsName)
	if !ok {
		return fmt.Errorf("release %s has no %s to check the download against", r.Version, SumsName)
	}
	target, err := in.Target()
	if err != nil {
		return err
	}
	if err := in.Writable(); err != nil {
		return err
	}

	progress("checking", -1)
	sb, err := in.fetch(ctx, sums.URL, 1<<20, nil)
	if err != nil {
		return err
	}
	want, err := sumFor(sb, name)
	if err != nil {
		return err
	}

	// the archive goes into a staging folder beside what it replaces (the
	// same disk, so the files are renamed into place, not copied)
	base := target
	if in.goos() == "darwin" {
		base = filepath.Dir(target)
	}
	stage, err := os.MkdirTemp(base, ".forma-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	ab, err := in.fetch(ctx, arch.URL, 2<<30, func(n, total int64) {
		if total <= 0 {
			total = arch.Size
		}
		if total > 0 {
			progress("downloading "+name, float64(n)/float64(total))
		} else {
			progress("downloading "+name, -1)
		}
	})
	if err != nil {
		return err
	}
	got := sha256.Sum256(ab)
	if hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("%s doesn't match its checksum: the download is damaged, nothing was changed", name)
	}

	progress("unpacking", -1)
	files := filepath.Join(stage, "files")
	if err := unpack(name, ab, files); err != nil {
		return fmt.Errorf("unpacking %s: %v", name, err)
	}
	root, err := topFolder(files)
	if err != nil {
		return err
	}
	progress("installing", -1)
	if in.goos() == "darwin" {
		return swapBundle(filepath.Join(root, "Forma.app"), target)
	}
	exe := "forma"
	if in.goos() == "windows" {
		exe = "forma.exe"
	}
	if st, err := os.Stat(filepath.Join(root, exe)); err != nil || st.IsDir() {
		return fmt.Errorf("%s has no %s", name, exe)
	}
	if err := replaceFiles(root, target); err != nil {
		return err
	}
	if in.goos() == "windows" {
		markInstalled(target, r.Version)
	}
	return nil
}

// fetch downloads a URL whole (at most max bytes), telling seen how much
// has come.
func (in Installer) fetch(ctx context.Context, url string, max int64, seen func(n, total int64)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Forma-updater")
	resp, err := in.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %v", path.Base(url), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: %s", path.Base(url), resp.Status)
	}
	if resp.ContentLength > max {
		return nil, fmt.Errorf("downloading %s: too big (%d bytes)", path.Base(url), resp.ContentLength)
	}
	var buf []byte
	chunk := make([]byte, 128<<10)
	for {
		n, err := resp.Body.Read(chunk)
		buf = append(buf, chunk[:n]...)
		if int64(len(buf)) > max {
			return nil, fmt.Errorf("downloading %s: too big", path.Base(url))
		}
		if seen != nil {
			seen(int64(len(buf)), resp.ContentLength)
		}
		if err == io.EOF {
			return buf, nil
		}
		if err != nil {
			return nil, fmt.Errorf("downloading %s: %v", path.Base(url), err)
		}
	}
}

// sumFor finds a file's SHA-256 in a SHA256SUMS listing ("<hex>  <name>",
// or "<hex> *<name>").
func sumFor(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(string(sums)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			if _, err := hex.DecodeString(f[0]); err == nil {
				return strings.ToLower(f[0]), nil
			}
		}
	}
	return "", fmt.Errorf("%s has no checksum for %s", SumsName, name)
}

// unpack writes a .zip or .tar.gz into dir, refusing names that would land
// outside it.
func unpack(name string, b []byte, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	place := func(n string) (string, error) {
		n = strings.ReplaceAll(n, `\`, "/") // Windows' Compress-Archive may write backslashes
		c := path.Clean("/" + n)
		if c == "/" {
			return "", nil
		}
		if strings.Contains("/"+n+"/", "/../") {
			return "", fmt.Errorf("%q leaves the archive", n)
		}
		return filepath.Join(dir, filepath.FromSlash(c[1:])), nil
	}
	write := func(p string, r io.Reader, mode fs.FileMode) error {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			return err
		}
		if _, err := io.Copy(f, r); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	link := func(p, to string) error {
		rel, _ := filepath.Rel(dir, p)
		if r := path.Join(path.Dir(filepath.ToSlash(rel)), to); path.IsAbs(to) || filepath.IsAbs(to) || r == ".." || strings.HasPrefix(r, "../") {
			return fmt.Errorf("link %q points outside the archive", to)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return os.Symlink(to, p)
	}
	perm := func(m fs.FileMode, n string) fs.FileMode {
		p := m.Perm()
		if p == 0 {
			p = 0o644
			if strings.HasSuffix(n, "/forma") || strings.HasSuffix(n, ".exe") {
				p = 0o755
			}
		}
		return p | 0o600
	}
	switch {
	case strings.HasSuffix(name, ".zip"):
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return err
		}
		for _, f := range zr.File {
			p, err := place(f.Name)
			if err != nil {
				return err
			}
			if p == "" {
				continue
			}
			m := f.Mode()
			switch {
			case m.IsDir() || strings.HasSuffix(strings.ReplaceAll(f.Name, `\`, "/"), "/"):
				if err := os.MkdirAll(p, 0o755); err != nil {
					return err
				}
			case m&fs.ModeSymlink != 0:
				rc, err := f.Open()
				if err != nil {
					return err
				}
				to, err := io.ReadAll(io.LimitReader(rc, 4096))
				rc.Close()
				if err != nil {
					return err
				}
				if err := link(p, string(to)); err != nil {
					return err
				}
			default:
				rc, err := f.Open()
				if err != nil {
					return err
				}
				err = write(p, rc, perm(m, f.Name))
				rc.Close()
				if err != nil {
					return err
				}
			}
		}
		return nil
	case strings.HasSuffix(name, ".tar.gz"):
		gz, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return err
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			p, err := place(h.Name)
			if err != nil {
				return err
			}
			if p == "" {
				continue
			}
			switch h.Typeflag {
			case tar.TypeDir:
				if err := os.MkdirAll(p, 0o755); err != nil {
					return err
				}
			case tar.TypeReg:
				if err := write(p, tr, perm(fs.FileMode(h.Mode), h.Name)); err != nil {
					return err
				}
			case tar.TypeSymlink:
				if err := link(p, h.Linkname); err != nil {
					return err
				}
			}
		}
	}
	return fmt.Errorf("unknown archive %s", name)
}

// topFolder is the one folder a release archive holds everything in
// (forma-0.7.1-windows-x64/…), or dir itself when it has more than that.
func topFolder(dir string) (string, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(es) == 1 && es[0].IsDir() {
		return filepath.Join(dir, es[0].Name()), nil
	}
	if len(es) == 0 {
		return "", errors.New("the archive is empty")
	}
	return dir, nil
}

// move is one file put in place: where, and where what was there went.
type move struct{ to, old string }

// replaceFiles puts every file under src in its place under dst, the file
// there first renamed aside; if one fails, all are put back as they were.
func replaceFiles(src, dst string) (err error) {
	var done []move
	defer func() {
		if err == nil {
			for _, m := range done {
				if m.old != "" {
					os.Remove(m.old) // a running program can't be removed: Cleanup, next start
				}
			}
			return
		}
		for i := len(done) - 1; i >= 0; i-- {
			m := done[i]
			os.Remove(m.to)
			if m.old != "" {
				os.Rename(m.old, m.to)
			}
		}
	}()
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			if st, err := os.Lstat(to); err == nil && !st.IsDir() {
				return fmt.Errorf("%s is a file where the new version has a folder", to)
			}
			return os.MkdirAll(to, 0o755)
		}
		m := move{to: to}
		if st, err := os.Lstat(to); err == nil {
			if st.IsDir() {
				return fmt.Errorf("%s is a folder where the new version has a file", to)
			}
			m.old = to + oldSuffix
			os.Remove(m.old) // one left from an update before (not running now)
			if err := os.Rename(to, m.old); err != nil {
				m.old = fmt.Sprintf("%s.%d%s", to, time.Now().UnixNano(), oldSuffix)
				if err := os.Rename(to, m.old); err != nil {
					return fmt.Errorf("can't move %s aside: %v", to, err)
				}
			}
		}
		if err := os.Rename(p, to); err != nil {
			if m.old != "" {
				os.Rename(m.old, to)
			}
			return fmt.Errorf("can't put %s in place: %v", to, err)
		}
		done = append(done, m)
		return nil
	})
}

// swapBundle puts the new Forma.app in place of the old one.
func swapBundle(app, target string) error {
	if st, err := os.Stat(filepath.Join(app, "Contents", "MacOS", "forma")); err != nil || st.IsDir() {
		return errors.New("the archive has no Forma.app")
	}
	old := target + oldSuffix
	os.RemoveAll(old)
	if err := os.Rename(target, old); err != nil {
		return fmt.Errorf("can't move %s aside: %v", target, err)
	}
	if err := os.Rename(app, target); err != nil {
		os.Rename(old, target)
		return fmt.Errorf("can't put the new Forma.app in place: %v", err)
	}
	os.RemoveAll(old) // macOS lets the running program's files go
	return nil
}

// Cleanup removes what an update left behind (the replaced files a running
// program kept from being removed). Call it at start.
func (in Installer) Cleanup() {
	t, err := in.Target()
	if err != nil {
		return
	}
	if in.goos() == "darwin" {
		os.RemoveAll(t + oldSuffix)
		return
	}
	filepath.WalkDir(t, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != t && strings.HasPrefix(d.Name(), ".forma-update-") {
				os.RemoveAll(p) // a staging folder a crash left
				return filepath.SkipDir
			}
			if rel, _ := filepath.Rel(t, p); strings.Count(rel, string(filepath.Separator)) >= 3 {
				return filepath.SkipDir // the release is shallow: don't wander
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), oldSuffix) {
			os.Remove(p)
		}
		return nil
	})
}

// Restart starts the installed Forma (the new version once Install has
// run) with args; the caller then quits.
func (in Installer) Restart(args ...string) error {
	if in.goos() == "darwin" {
		t, err := in.Target()
		if err != nil {
			return err
		}
		a := []string{"-n", t}
		if len(args) > 0 {
			a = append(a, "--args")
			a = append(a, args...)
		}
		return exec.Command("open", a...).Start()
	}
	exe, err := in.exe()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
