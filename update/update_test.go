package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.7.1", "0.7.0", 1},
		{"v0.7.1", "0.7.1", 0},
		{"0.7.1", "0.8.0-dev", -1},
		{"0.8.0", "0.8.0-dev", 1},
		{"0.10.0", "0.9.9", 1},
		{"1.0.0-rc1", "1.0.0-beta", 1},
		{"1.0", "1.0.0", 0},
		{"junk", "0.0.1", -1},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if !Newer("0.7.2", "0.7.1") || Newer("0.7.1", "0.8.0-dev") {
		t.Error("Newer")
	}
	if !Dev("0.8.0-dev") || Dev("0.7.1") || Dev("1.0.0-rc1") {
		t.Error("Dev")
	}
}

func TestSumFor(t *testing.T) {
	h := strings.Repeat("ab", 32)
	sums := "0000  other.zip\n" + h + "  forma-1.0.0-linux-x64.tar.gz\n" + strings.Repeat("cd", 32) + " *forma-1.0.0-windows-x64.zip\n"
	if got, err := sumFor([]byte(sums), "forma-1.0.0-linux-x64.tar.gz"); err != nil || got != h {
		t.Fatalf("linux: %q %v", got, err)
	}
	if got, err := sumFor([]byte(sums), "forma-1.0.0-windows-x64.zip"); err != nil || got != strings.Repeat("cd", 32) {
		t.Fatalf("windows: %q %v", got, err)
	}
	if _, err := sumFor([]byte(sums), "forma-1.0.0-macos-universal.zip"); err == nil {
		t.Fatal("found a sum that isn't there")
	}
}

// entry is a file of a test archive (a trailing / makes a folder).
type entry struct {
	name, body string
	mode       os.FileMode
}

func zipOf(t *testing.T, es []entry) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, e := range es {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(e.body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func tgzOf(t *testing.T, es []entry) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, e := range es {
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if strings.HasSuffix(e.name, "/") {
			h.Typeflag, h.Mode, h.Size = tar.TypeDir, 0o755, 0
		}
		if e.mode != 0 {
			h.Mode = int64(e.mode)
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(e.body))
	}
	tw.Close()
	gz.Close()
	return b.Bytes()
}

// serve publishes a release of one archive, with its SHA256SUMS (or a
// wrong sum, when bad).
func serve(t *testing.T, ver, name string, archive []byte, bad bool) Client {
	sum := sha256.Sum256(archive)
	hexsum := hex.EncodeToString(sum[:])
	if bad {
		hexsum = strings.Repeat("0", 64)
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/"+Repo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v" + ver, "name": "Forma " + ver, "body": "## Fixes\n- a fix",
			"html_url": srv.URL + "/page",
			"assets": []map[string]any{
				{"name": name, "browser_download_url": srv.URL + "/dl/" + name, "size": len(archive)},
				{"name": SumsName, "browser_download_url": srv.URL + "/dl/" + SumsName, "size": 100},
			},
		})
	})
	mux.HandleFunc("/dl/"+name, func(w http.ResponseWriter, r *http.Request) { w.Write(archive) })
	mux.HandleFunc("/dl/"+SumsName, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(hexsum + "  " + name + "\n"))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return Client{API: srv.URL}
}

// tree reads a folder as name → contents ("/" after a folder's name).
func tree(t *testing.T, dir string) map[string]string {
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			out[rel+"/"] = ""
			return nil
		}
		b, _ := os.ReadFile(p)
		out[rel] = string(b)
		return nil
	})
	return out
}

func keys(m map[string]string) string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return strings.Join(ks, " ")
}

func put(t *testing.T, dir string, files map[string]string) {
	for n, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if strings.HasSuffix(n, "/") {
			os.MkdirAll(p, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(b), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// install lays out an installed Forma in a folder of its own.
func install(t *testing.T, files map[string]string) string {
	dir := filepath.Join(t.TempDir(), "forma-0.7.0-windows-x64")
	put(t, dir, files)
	return dir
}

func TestInstallWindowsFolder(t *testing.T) {
	dir := install(t, map[string]string{
		"forma.exe": "old exe", "assets/fonts/Inter.ttf": "old font", "LICENSE": "old licence", "notes.txt": "the user's",
	})
	name := "forma-0.7.2-windows-x64.zip"
	// backslashes, as Windows PowerShell 5's Compress-Archive writes them
	arch := zipOf(t, []entry{
		{name: `forma-0.7.2-windows-x64\forma.exe`, body: "new exe"},
		{name: `forma-0.7.2-windows-x64\assets\fonts\Inter.ttf`, body: "new font"},
		{name: `forma-0.7.2-windows-x64\assets\fonts\FontAwesome.otf`, body: "icons"},
		{name: `forma-0.7.2-windows-x64\LICENSE`, body: "licence"},
		{name: `forma-0.7.2-windows-x64\README.md`, body: "readme"},
	})
	c := serve(t, "0.7.2", name, arch, false)
	r, err := c.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "0.7.2" || r.Name != "Forma 0.7.2" || !strings.Contains(r.Notes, "a fix") {
		t.Fatalf("release %+v", r)
	}
	in := Installer{Client: c, Exe: filepath.Join(dir, "forma.exe"), GOOS: "windows", GOARCH: "amd64"}
	var stages []string
	err = in.Install(context.Background(), r, func(s string, f float64) {
		if len(stages) == 0 || stages[len(stages)-1] != s {
			stages = append(stages, s)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	got := tree(t, dir)
	want := map[string]string{
		"forma.exe": "new exe", "assets/": "", "assets/fonts/": "", "assets/fonts/Inter.ttf": "new font",
		"assets/fonts/FontAwesome.otf": "icons", "LICENSE": "licence", "README.md": "readme", "notes.txt": "the user's",
	}
	if keys(got) != keys(want) {
		t.Fatalf("files\n got %s\nwant %s", keys(got), keys(want))
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if !strings.Contains(strings.Join(stages, ","), "downloading "+name) || stages[len(stages)-1] != "installing" {
		t.Errorf("stages %v", stages)
	}
}

func TestInstallLinuxTarGz(t *testing.T) {
	dir := install(t, map[string]string{"forma": "old", "assets/fonts/Inter.ttf": "old font"})
	name := "forma-0.7.2-linux-x64.tar.gz"
	arch := tgzOf(t, []entry{
		{name: "forma-0.7.2-linux-x64/"},
		{name: "forma-0.7.2-linux-x64/forma", body: "new", mode: 0o755},
		{name: "forma-0.7.2-linux-x64/assets/"},
		{name: "forma-0.7.2-linux-x64/assets/fonts/"},
		{name: "forma-0.7.2-linux-x64/assets/fonts/Inter.ttf", body: "new font"},
	})
	c := serve(t, "0.7.2", name, arch, false)
	r, err := c.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	in := Installer{Client: c, Exe: filepath.Join(dir, "forma"), GOOS: "linux", GOARCH: "amd64"}
	if err := in.Install(context.Background(), r, nil); err != nil {
		t.Fatal(err)
	}
	got := tree(t, dir)
	if got["forma"] != "new" || got["assets/fonts/Inter.ttf"] != "new font" || len(got) != 4 {
		t.Fatalf("after: %v", got)
	}
}

func TestInstallMacBundle(t *testing.T) {
	apps := t.TempDir()
	app := filepath.Join(apps, "Forma.app")
	put(t, app, map[string]string{"Contents/MacOS/forma": "old", "Contents/Info.plist": "old plist", "Contents/Resources/old.icns": "x"})
	name := "forma-0.7.2-macos-universal.zip"
	arch := zipOf(t, []entry{
		{name: "forma-0.7.2-macos-universal/"},
		{name: "forma-0.7.2-macos-universal/Forma.app/Contents/MacOS/forma", body: "new", mode: 0o755},
		{name: "forma-0.7.2-macos-universal/Forma.app/Contents/Info.plist", body: "plist"},
		{name: "forma-0.7.2-macos-universal/LICENSE", body: "licence"},
	})
	c := serve(t, "0.7.2", name, arch, false)
	r, _ := c.Latest(context.Background())
	in := Installer{Client: c, Exe: filepath.Join(app, "Contents", "MacOS", "forma"), GOOS: "darwin", GOARCH: "arm64"}
	// the temporary folder may have another spelling (macOS' /var is a link
	// to /private/var, Windows may give its 8.3 short name): Target resolves it
	real, _ := filepath.EvalSymlinks(app)
	if tg, err := in.Target(); err != nil || tg != real {
		t.Fatalf("target %q %v, want %q", tg, err, real)
	}
	if err := in.Install(context.Background(), r, nil); err != nil {
		t.Fatal(err)
	}
	got := tree(t, app)
	if got["Contents/MacOS/forma"] != "new" || got["Contents/Info.plist"] != "plist" || got["Contents/Resources/old.icns"] != "" {
		t.Fatalf("bundle: %v", got)
	}
	if es, _ := os.ReadDir(apps); len(es) != 1 {
		t.Fatalf("left beside the bundle: %v", es)
	}
}

func TestInstallBadChecksumChangesNothing(t *testing.T) {
	files := map[string]string{"forma.exe": "old exe"}
	dir := install(t, files)
	name := "forma-0.7.2-windows-x64.zip"
	c := serve(t, "0.7.2", name, zipOf(t, []entry{{name: "f/forma.exe", body: "new"}}), true)
	r, _ := c.Latest(context.Background())
	in := Installer{Client: c, Exe: filepath.Join(dir, "forma.exe"), GOOS: "windows", GOARCH: "amd64"}
	err := in.Install(context.Background(), r, nil)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v", err)
	}
	if got := tree(t, dir); len(got) != 1 || got["forma.exe"] != "old exe" {
		t.Fatalf("after: %v", got)
	}
}

func TestInstallPutsBackOnFailure(t *testing.T) {
	// zzz is a folder here and a file in the release: the last file fails,
	// after the others were put in place
	dir := install(t, map[string]string{"forma.exe": "old exe", "assets/fonts/Inter.ttf": "old font", "zzz/": ""})
	name := "forma-0.7.2-windows-x64.zip"
	c := serve(t, "0.7.2", name, zipOf(t, []entry{
		{name: "f/forma.exe", body: "new exe"},
		{name: "f/assets/fonts/Inter.ttf", body: "new font"},
		{name: "f/zzz", body: "a file"},
	}), false)
	r, _ := c.Latest(context.Background())
	in := Installer{Client: c, Exe: filepath.Join(dir, "forma.exe"), GOOS: "windows", GOARCH: "amd64"}
	if err := in.Install(context.Background(), r, nil); err == nil {
		t.Fatal("no error")
	}
	got := tree(t, dir)
	if got["forma.exe"] != "old exe" || got["assets/fonts/Inter.ttf"] != "old font" || len(got) != 5 {
		t.Fatalf("not put back: %v", got)
	}
}

func TestUnpackRefusesEscapes(t *testing.T) {
	dir := t.TempDir()
	if err := unpack("x.zip", zipOf(t, []entry{{name: "f/../../evil", body: "x"}}), filepath.Join(dir, "out")); err == nil {
		t.Fatal("a name with .. was unpacked")
	}
	if _, err := os.Stat(filepath.Join(dir, "evil")); err == nil {
		t.Fatal("evil written")
	}
}

func TestNoArchiveForSystem(t *testing.T) {
	if _, err := ArchiveName("1.0.0", "linux", "arm64"); err == nil {
		t.Fatal("linux/arm64 has no build")
	}
	if n, _ := ArchiveName("1.0.0", "darwin", "arm64"); n != "forma-1.0.0-macos-universal.zip" {
		t.Fatal(n)
	}
}

func TestCleanup(t *testing.T) {
	dir := install(t, map[string]string{
		"forma.exe": "x", "forma.exe" + oldSuffix: "old", "assets/fonts/a.ttf" + oldSuffix: "old",
		".forma-update-123/files/forma.exe": "half", "keep.old": "the user's",
	})
	Installer{Exe: filepath.Join(dir, "forma.exe"), GOOS: "windows"}.Cleanup()
	got := tree(t, dir)
	if keys(got) != "assets/ assets/fonts/ forma.exe keep.old" {
		t.Fatalf("after cleanup: %s", keys(got))
	}
}

func TestTargetRefusesTranslocation(t *testing.T) {
	in := Installer{Exe: "/private/var/folders/x/AppTranslocation/ABC/d/Forma.app/Contents/MacOS/forma", GOOS: "darwin"}
	if _, err := in.Target(); err == nil {
		t.Fatal("a translocated app was taken as the target")
	}
}
