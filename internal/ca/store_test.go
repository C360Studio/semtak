package ca

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var errDisk = errors.New("injected disk error")

// swap replaces one of the package's file-system steps for this test.
func swap[T any](t *testing.T, step *T, with T) {
	t.Helper()
	old := *step
	*step = with
	t.Cleanup(func() { *step = old })
}

// made holds the files of one created authority: making keys under the race
// detector is slow, so tests that only need an authority copy this one.
var made = sync.OnceValues(func() (map[string][]byte, error) {
	tmp, err := os.MkdirTemp("", "semtak-ca-test-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	dir := filepath.Join(tmp, "ca")
	if _, err := create(dir, nil, testNow); err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, name := range []string{"root.pem", "issuing.pem", "server.pem", "ca.crt"} {
		if files[name], err = os.ReadFile(filepath.Join(dir, name)); err != nil {
			return nil, err
		}
	}
	return files, nil
})

// newDir returns the directory of an existing authority.
func newDir(t *testing.T) string {
	t.Helper()
	files, err := made()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "new", "ca")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// snapshot returns every path under dir with its content.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			files[path] = "directory"
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			files[path], err = os.Readlink(path)
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func sameFiles(t *testing.T, dir string, before map[string]string) {
	t.Helper()
	after := snapshot(t, dir)
	for path, data := range before {
		if got, ok := after[path]; !ok || got != data {
			t.Errorf("%s changed or is gone", path)
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("%s was added", path)
		}
	}
}

func certsIn(t *testing.T, path string) []*x509.Certificate {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var certs []*x509.Certificate
	for block, rest := pem.Decode(data); block != nil; block, rest = pem.Decode(rest) {
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		certs = append(certs, cert)
	}
	return certs
}

// checkServer verifies the stored server pair for host against ca.crt.
func checkServer(t *testing.T, dir, host string) {
	t.Helper()
	path := filepath.Join(dir, "server.pem")
	if _, err := tls.LoadX509KeyPair(path, path); err != nil {
		t.Fatal(err)
	}
	authorities := certsIn(t, filepath.Join(dir, "ca.crt"))
	if len(authorities) != 2 {
		t.Fatalf("ca.crt holds %d certificates, want 2", len(authorities))
	}
	if err := verify(certsIn(t, path)[0], host, testNow, authorities...); err != nil {
		t.Error(err)
	}
}

// spec: certificate-authority / Authority creation
func TestCreate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "ca")
	if _, err := create(dir, nil, testNow); err != nil {
		t.Fatal(err)
	}
	checkServer(t, dir, "localhost")

	want := map[string]bool{"root.pem": true, "issuing.pem": true, "server.pem": true, "ca.crt": false}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(want) {
		t.Fatalf("%d files, err %v; want %d", len(entries), err, len(want))
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		hasKey, known := want[e.Name()]
		if !known || info.Mode() != 0o600 || bytes.Contains(data, []byte("PRIVATE KEY")) != hasKey {
			t.Errorf("%s: mode %v, or unexpected content", e.Name(), info.Mode())
		}
	}
	for _, d := range []string{dir, filepath.Dir(dir)} {
		if info, err := os.Stat(d); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v, err %v; want mode 0700", d, info.Mode(), err)
		}
	}
	if left := snapshot(t, filepath.Dir(dir)); len(left) != 6 {
		t.Errorf("temporary files left beside the authority: %d paths", len(left))
	}
}

// spec: certificate-authority / Authority creation
func TestCreateRefusesExisting(t *testing.T) {
	dir := newDir(t)
	before := snapshot(t, filepath.Dir(dir))
	for _, name := range []string{dir, dir + "/"} {
		if _, err := create(name, nil, testNow); err == nil || !strings.Contains(err.Error(), dir) {
			t.Errorf("got %v, want a refusal naming %s", err, dir)
		}
	}
	sameFiles(t, filepath.Dir(dir), before)

	empty := t.TempDir()
	if _, err := create(empty, nil, testNow); err == nil {
		t.Error("an empty existing directory was accepted")
	}
}

// spec: certificate-authority / Authority creation
func TestCreateTrailingSlash(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	if _, err := create(dir+"/", nil, testNow); err != nil {
		t.Fatal(err)
	}
	checkServer(t, dir, "localhost")
}

// spec: certificate-authority / Failed authority creation
func TestCreateFailsBeforePublication(t *testing.T) {
	failSync := func(*os.File) error { return errDisk }
	failDir := func(string) error { return errDisk }
	failRename := func(string, string) error { return errDisk }
	for name, inject := range map[string]func(*testing.T){
		"file sync":      func(t *testing.T) { swap(t, &syncFile, failSync) },
		"directory sync": func(t *testing.T) { swap(t, &syncDir, failDir) },
		"rename":         func(t *testing.T) { swap(t, &rename, failRename) },
	} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			inject(t)
			if _, err := create(filepath.Join(parent, "ca"), nil, testNow); !errors.Is(err, errDisk) {
				t.Errorf("got %v", err)
			}
			if left := snapshot(t, parent); len(left) != 1 {
				t.Errorf("left behind: %d paths", len(left)-1)
			}
		})
	}
}

// spec: certificate-authority / Failed authority creation
func TestCreateParentSyncFails(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "ca")
	realSync := syncDir
	swap(t, &syncDir, func(d string) error {
		if d == parent {
			return errDisk
		}
		return realSync(d)
	})
	_, err = create(dir, nil, testNow)
	if !errors.Is(err, errDisk) || !strings.Contains(err.Error(), dir+" was created") || !strings.Contains(err.Error(), "persistence is unconfirmed") {
		t.Errorf("got %v", err)
	}
	checkServer(t, dir, "localhost")
	before := snapshot(t, parent)
	if _, err := create(dir, nil, testNow); err == nil {
		t.Error("a retry was accepted")
	}
	sameFiles(t, parent, before)
}

// spec: certificate-authority / Root export
func TestExportRoot(t *testing.T) {
	dir := newDir(t)
	original, err := os.ReadFile(filepath.Join(dir, "root.pem"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "offline.pem")
	wrote, err := exportRoot(dir, out)
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(out)
	if err != nil || !bytes.Equal(copied, original) {
		t.Errorf("the copy differs, err %v", err)
	}
	if info, err := os.Stat(wrote); err != nil || info.Mode() != 0o600 {
		t.Errorf("reported %s: %v, err %v", wrote, info, err)
	}
	if _, err := tls.LoadX509KeyPair(out, out); err != nil {
		t.Errorf("the copy is not a certificate with its key: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "root.pem")); !os.IsNotExist(err) {
		t.Errorf("root.pem: %v, want it gone", err)
	}

	if _, err := replaceServer(dir, []string{"10.1.2.3"}, testNow); err != nil {
		t.Fatal(err)
	}
	checkServer(t, dir, "10.1.2.3")

	again := filepath.Join(t.TempDir(), "again.pem")
	if _, err := exportRoot(dir, again); err == nil {
		t.Error("a second export was accepted")
	}
	if _, err := os.Lstat(again); !os.IsNotExist(err) {
		t.Error("a second export wrote a file")
	}
}

// spec: certificate-authority / Root export
func TestExportRefusesDestination(t *testing.T) {
	dir := newDir(t)
	elsewhere := t.TempDir()
	below := filepath.Join(dir, "below")
	if err := os.Mkdir(below, 0o700); err != nil {
		t.Fatal(err)
	}
	link := func(name, target string) string {
		path := filepath.Join(elsewhere, name)
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	existing := filepath.Join(elsewhere, "existing.pem")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	outs := map[string]string{
		"direct":                   filepath.Join(dir, "x.pem"),
		"below":                    filepath.Join(below, "x.pem"),
		"link to the directory":    filepath.Join(link("ca", dir), "x.pem"),
		"link to a folder below":   filepath.Join(link("below", below), "x.pem"),
		"link to its parent":       filepath.Join(link("parent", filepath.Dir(dir)), "ca", "x.pem"),
		"existing file":            existing,
		"existing directory":       elsewhere,
		"dangling link into it":    link("dangling.pem", filepath.Join(dir, "x.pem")),
		"missing parent directory": filepath.Join(elsewhere, "missing", "x.pem"),
	}
	// On a disk that ignores case, another spelling names the same directory.
	if other := filepath.Join(filepath.Dir(dir), "CA"); pathExists(other) {
		outs["other case"] = filepath.Join(other, "x.pem")
	}
	inDir, inElsewhere := snapshot(t, dir), snapshot(t, elsewhere)
	for name, out := range outs {
		if _, err := exportRoot(dir, out); err == nil {
			t.Errorf("%s: accepted", name)
		}
		sameFiles(t, dir, inDir)
		sameFiles(t, elsewhere, inElsewhere)
	}
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// spec: certificate-authority / Root export
func TestExportFailsBeforeRemoval(t *testing.T) {
	for name, inject := range map[string]func(*testing.T){
		"file sync": func(t *testing.T) { swap(t, &syncFile, func(*os.File) error { return errDisk }) },
		"readback":  func(t *testing.T) { swap(t, &readFile, func(string) ([]byte, error) { return nil, errDisk }) },
		"short readback": func(t *testing.T) {
			swap(t, &readFile, func(string) ([]byte, error) { return []byte("-----BEGIN"), nil })
		},
		"directory sync": func(t *testing.T) { swap(t, &syncDir, func(string) error { return errDisk }) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := newDir(t)
			before := snapshot(t, dir)
			out := filepath.Join(t.TempDir(), "offline.pem")
			inject(t)
			if _, err := exportRoot(dir, out); err == nil || !strings.Contains(err.Error(), "offline.pem may hold a partial or complete copy") {
				t.Errorf("got %v", err)
			}
			sameFiles(t, dir, before)
		})
	}
}

// spec: certificate-authority / Root export
func TestExportSyncsBeforeRemoval(t *testing.T) {
	dir := newDir(t)
	out := filepath.Join(t.TempDir(), "offline.pem")
	var steps []string
	realFile, realDir, realRead, realRemove := syncFile, syncDir, readFile, remove
	swap(t, &syncFile, func(f *os.File) error { steps = append(steps, "sync file"); return realFile(f) })
	swap(t, &readFile, func(p string) ([]byte, error) { steps = append(steps, "read back"); return realRead(p) })
	swap(t, &syncDir, func(d string) error { steps = append(steps, "sync directory"); return realDir(d) })
	swap(t, &remove, func(p string) error { steps = append(steps, "remove"); return realRemove(p) })
	if _, err := exportRoot(dir, out); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(steps, ", "); got != "sync file, read back, sync directory, remove" {
		t.Errorf("steps: %s", got)
	}
}

// spec: certificate-authority / Root export
func TestExportRemovalFails(t *testing.T) {
	dir := newDir(t)
	before := snapshot(t, dir)
	out := filepath.Join(t.TempDir(), "offline.pem")
	swap(t, &remove, func(string) error { return errDisk })
	root := filepath.Join(dir, "root.pem")
	if _, err := exportRoot(dir, out); err == nil || !strings.Contains(err.Error(), "offline.pem") || !strings.Contains(err.Error(), root) {
		t.Errorf("got %v, want both copies named", err)
	}
	sameFiles(t, dir, before)
	if copied, err := os.ReadFile(out); err != nil || string(copied) != before[root] {
		t.Errorf("the copy is not complete, err %v", err)
	}
}

// spec: certificate-authority / Server certificate names
func TestReplaceServer(t *testing.T) {
	dir := newDir(t)
	before := snapshot(t, dir)
	// Two years on the first certificate has ended; the authority has not.
	later := testNow.Add(731 * 24 * time.Hour)
	if _, err := replaceServer(dir, []string{"10.1.2.3"}, later); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "server.pem")
	pair, err := tls.LoadX509KeyPair(path, path)
	if err != nil {
		t.Fatal(err)
	}
	if len(pair.Certificate) != 2 {
		t.Errorf("server.pem holds %d certificates, want it and its issuer", len(pair.Certificate))
	}
	if err := verify(pair.Leaf, "10.1.2.3", later, certsIn(t, filepath.Join(dir, "ca.crt"))...); err != nil {
		t.Error(err)
	}
	after := snapshot(t, dir)
	if info, err := os.Stat(path); err != nil || info.Mode() != 0o600 || after[path] == before[path] {
		t.Errorf("server.pem was not replaced by an owner-only file: %v, err %v", info, err)
	}
	after[path] = before[path]
	if len(after) != len(before) {
		t.Errorf("%d paths, want %d", len(after), len(before))
	}
	for p := range before {
		if after[p] != before[p] {
			t.Errorf("%s changed", p)
		}
	}
}

// spec: certificate-authority / Server certificate names
func TestReplaceServerFails(t *testing.T) {
	dir := newDir(t)
	before := snapshot(t, dir)
	try := func(name string, hosts []string, now time.Time, want string) {
		t.Helper()
		if _, err := replaceServer(dir, hosts, now); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", name, err, want)
		}
		sameFiles(t, dir, before)
	}
	try("address with a port", []string{"10.1.2.3:8089"}, testNow, "10.1.2.3:8089")
	try("ended issuer", nil, testNow.Add(3652*24*time.Hour), "2037-01-14")
	t.Run("file sync", func(t *testing.T) {
		swap(t, &syncFile, func(*os.File) error { return errDisk })
		try("file sync", nil, testNow, errDisk.Error())
	})
	t.Run("rename", func(t *testing.T) {
		swap(t, &rename, func(string, string) error { return errDisk })
		try("rename", nil, testNow, errDisk.Error())
	})
}

// linkedTree makes a working directory in which the text and the system disagree
// about "..":
//
//	ca/            an authority        far/ca/   another authority
//	ca/sub/                            far/sub/
//	ca/out -> ../far/sub               in -> ca/sub     away -> far/sub
//
// "ca/out/.." and "away/.." are far, and "in/.." is ca, but cleaned as text they
// are ca, "." and ".".
func linkedTree(t *testing.T) {
	t.Helper()
	work, source := t.TempDir(), newDir(t)
	t.Chdir(work)
	for _, dir := range []string{"ca", "far/ca"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for path, data := range snapshot(t, source) {
			if path == source {
				continue
			}
			if err := os.WriteFile(filepath.Join(dir, filepath.Base(path)), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, dir := range []string{"ca/sub", "far/sub"} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"ca/out": "../far/sub", "in": "ca/sub", "away": "far/sub"} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
}

// changed returns the paths that differ between two snapshots.
func changed(before, after map[string]string) string {
	var paths []string
	for path, data := range after {
		if old, ok := before[path]; !ok || old != data {
			paths = append(paths, path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	return strings.Join(paths, " ")
}

// The paths are literal: filepath.Join would clean away what is tested.
//
// spec: certificate-authority / Root export
func TestExportFollowsLinksBeforeDotDot(t *testing.T) {
	for _, tt := range []struct {
		name, dir, out string
		ok             bool
		changed        string
	}{
		{"source is not an authority", "ca/out/..", "ca/offline.pem", false, ""},
		{"destination is in the authority", "ca", "in/../offline.pem", false, ""},
		{"destination is in the authority, absolute", "ca", "$PWD/in/../offline.pem", false, ""},
		{"no file name", "ca", "away/..", false, ""},
		{"folder name", "ca", "far/", false, ""},
		{"destination is outside", "ca", "away/../offline.pem", true, "ca/root.pem far/offline.pem"},
		{"source is the other authority", "away/../ca", "offline.pem", true, "far/ca/root.pem offline.pem"},
		{"other authority from inside the first", "ca/out/../ca", "offline.pem", true, "far/ca/root.pem offline.pem"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			linkedTree(t)
			before := snapshot(t, ".")
			_, err := exportRoot(tt.dir, strings.Replace(tt.out, "$PWD", os.Getenv("PWD"), 1))
			if (err == nil) != tt.ok {
				t.Errorf("got error %v, want success %v", err, tt.ok)
			}
			if got := changed(before, snapshot(t, ".")); got != tt.changed {
				t.Errorf("changed %q, want %q", got, tt.changed)
			}
		})
	}
}

// A shell that entered a link keeps the link's name in PWD, which Go reports as
// the working directory; ".." must still mean the real parent.
//
// spec: certificate-authority / Root export
func TestExportFromLinkedWorkingDirectory(t *testing.T) {
	linkedTree(t)
	work, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(work + "/in")
	t.Setenv("PWD", work+"/in")
	before := snapshot(t, work)
	if _, err := exportRoot(work+"/ca", "../offline.pem"); err == nil {
		t.Error("a destination in the authority was accepted")
	}
	sameFiles(t, work, before)
}

// spec: certificate-authority / Root export
func TestExportRefusesLinkedRoot(t *testing.T) {
	dir := newDir(t)
	root, moved := filepath.Join(dir, "root.pem"), filepath.Join(dir, "moved.pem")
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("moved.pem", root); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	if _, err := exportRoot(dir, filepath.Join(t.TempDir(), "x.pem")); err == nil {
		t.Error("exported, leaving the key behind the link")
	}
	sameFiles(t, dir, before)
}

// spec: certificate-authority / Authority creation
func TestCreateFollowsLinksBeforeDotDot(t *testing.T) {
	for _, tt := range []struct{ dir, want string }{
		{"away/../new", "far/new"},
		{"away/../new/", "far/new"},
		{"away/../deep/new", "far/deep/new"},
		{"new", "new"},
		{"away/../ca", ""},
		{"ca/.", ""},
		{"away/..", ""},
		{"", ""},
	} {
		t.Run(tt.dir, func(t *testing.T) {
			linkedTree(t)
			before := snapshot(t, ".")
			_, err := create(tt.dir, nil, testNow)
			if (err == nil) != (tt.want != "") {
				t.Errorf("got %v", err)
			}
			if tt.want == "" {
				sameFiles(t, ".", before)
				return
			}
			checkServer(t, tt.want, "localhost")
			for _, path := range strings.Fields(changed(before, snapshot(t, "."))) {
				if path != filepath.Dir(tt.want) && path != tt.want && filepath.Dir(path) != tt.want {
					t.Errorf("%s was touched", path)
				}
			}
		})
	}
}

// spec: certificate-authority / Server certificate names
func TestReplaceServerFollowsLinksBeforeDotDot(t *testing.T) {
	for _, tt := range []struct{ dir, changed string }{
		{"away/../ca", "far/ca/server.pem"},
		{"in/..", "ca/server.pem"},
		{"ca/out/..", ""}, // far, which is not an authority
	} {
		t.Run(tt.dir, func(t *testing.T) {
			linkedTree(t)
			before := snapshot(t, ".")
			if _, err := replaceServer(tt.dir, nil, testNow); (err == nil) != (tt.changed != "") {
				t.Errorf("got %v", err)
			}
			if got := changed(before, snapshot(t, ".")); got != tt.changed {
				t.Errorf("changed %q, want %q", got, tt.changed)
			}
		})
	}
}
