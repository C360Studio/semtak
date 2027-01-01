package ca

import (
	"archive/zip"
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func runPackage(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = PackageMain(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// takRecord is record with the files for TAK apps. It returns their directory.
func takRecord(t *testing.T, dir, name string, serial int64, now time.Time) string {
	t.Helper()
	cert := record(t, dir, name, serial, now)
	issuing, err := loadIssuer(filepath.Join(dir, "issuing.pem"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := clientFiles(name, issuer{cert, issuing.signer}, certsIn(t, filepath.Join(dir, "ca.crt")), false)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "users", strings.ToLower(name), name, fmt.Sprintf("%x", serial))
	for file, data := range files {
		write(t, filepath.Join(path, file), data)
	}
	return path
}

// Dates: testNow is 2027-01-15 12:00, so a certificate made then is valid from
// the 14th and, after 730 days, until 2029-01-14 at 12:00.
//
// spec: data-packages / Packaged certificate
// spec: data-packages / Damaged certificate records and files
func TestPackagedCertificate(t *testing.T) {
	earlier, later := testNow.AddDate(0, -2, 0), testNow.AddDate(0, 0, 10)
	cancel := func(t *testing.T, dir, serial string) {
		if _, err := cancelClient(dir, "alice", serial); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		name   string
		now    time.Time
		setup  func(t *testing.T, dir string)
		serial string // empty if there must be none
		want   string // in the error, or in what is named as unreadable
	}{
		{"newest of two", testNow, func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xb, earlier)
			takRecord(t, dir, "alice", 0xa, testNow)
		}, "a", ""},
		{"newest cancelled", testNow, func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xa, earlier)
			takRecord(t, dir, "alice", 0xb, testNow)
			cancel(t, dir, "b")
		}, "a", ""},
		{"newest not valid yet", testNow, func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xa, testNow)
			takRecord(t, dir, "alice", 0xb, later)
		}, "a", ""},
		{"newest unreadable", testNow, func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xa, earlier)
			write(t, filepath.Join(takRecord(t, dir, "alice", 0xb, testNow), "cert.pem"), []byte("x"))
		}, "a", filepath.Join("b", "cert.pem")},
		{"another user's record unreadable", testNow, func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xa, testNow)
			write(t, filepath.Join(takRecord(t, dir, "bob", 0xb, testNow), "cert.pem"), []byte("x"))
		}, "a", ""},
		{"last valid second", day(2029, 1, 14), func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xa, testNow)
		}, "a", ""},
		{"a second later", day(2029, 1, 14).Add(time.Second), func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xa, testNow)
		}, "", "(ended)"},
		{"first valid second", day(2027, 1, 14), func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xa, testNow)
		}, "a", ""},
		{"a second sooner", day(2027, 1, 14).Add(-time.Second), func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xa, testNow)
		}, "", "(not valid yet)"},
		{"all cancelled", testNow, func(t *testing.T, dir string) {
			takRecord(t, dir, "alice", 0xa, testNow)
			takRecord(t, dir, "alice", 0xb, earlier)
			cancel(t, dir, "")
		}, "", "(cancelled)"},
		{"only unreadable", testNow, func(t *testing.T, dir string) {
			write(t, filepath.Join(takRecord(t, dir, "alice", 0xa, testNow), "cert.pem"), []byte("x"))
		}, "", "(unreadable)"},
		{"other capitals", testNow, func(t *testing.T, dir string) {
			takRecord(t, dir, "Alice", 0xa, testNow)
		}, "", `there is "Alice"`},
		{"unknown user", testNow, func(*testing.T, string) {}, "", `no user "alice"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := newDir(t)
			tt.setup(t, dir)
			c, unread, err := loadCredentials(dir, "alice", tt.now)
			if tt.serial == "" {
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("got error %v, want %q", err, tt.want)
				}
				if strings.HasPrefix(tt.want, "(") && !strings.Contains(err.Error(), "semtak user renew alice -dir ") {
					t.Errorf("no advice to renew: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", c.cert.SerialNumber); got != tt.serial {
				t.Errorf("serial %s, want %s", got, tt.serial)
			}
			stored, err := os.ReadFile(filepath.Join(dir, "users", "alice", "alice", tt.serial, "client-alice.p12"))
			if err != nil || !bytes.Equal(c.identity, stored) {
				t.Errorf("the identity is not the stored one (%v)", err)
			}
			if (unread == nil) != (tt.want == "") || unread != nil && !strings.Contains(unread.Error(), tt.want) {
				t.Errorf("named as unreadable: %v, want %q", unread, tt.want)
			}
		})
	}
}

// A real renewal with -pem, whole and with one of its own files lost.
//
// spec: data-packages / Packaged certificate
func TestPackageSkipsPEM(t *testing.T) {
	dir := newDir(t)
	takRecord(t, dir, "alice", 0xa, testNow.Add(-time.Hour))
	path, _ := renew(t, dir, "alice")
	check := func(state string) {
		t.Helper()
		c, unread, err := loadCredentials(dir, "alice", testNow)
		if err != nil || unread != nil || c.cert.SerialNumber.Int64() != 0xa {
			t.Errorf("%s: got %+v, unread %v, err %v", state, c.cert, unread, err)
		}
	}
	check("whole")
	for _, lost := range []string{"key.pem", "ca.pem"} {
		file, aside := filepath.Join(path, lost), filepath.Join(t.TempDir(), lost)
		if err := os.Rename(file, aside); err != nil {
			t.Fatal(err)
		}
		check("without " + lost)
		if err := os.Rename(aside, file); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := cancelClient(dir, "alice", "a"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadCredentials(dir, "alice", testNow); err == nil || !strings.Contains(err.Error(), "-pem") || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("only a PEM and a cancelled certificate: %v", err)
	}
}

// Each fault is in the newest certificate, with an older one that is whole.
//
// spec: data-packages / Damaged certificate records and files
func TestPackageStopsOnFaultyFiles(t *testing.T) {
	const identity, trust = "client-alice.p12", "truststore.p12"
	read := func(t *testing.T, path string) []byte {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	drop := func(files ...string) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			for _, f := range files {
				if err := os.Remove(filepath.Join(path, f)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	cut := func(file string, part int) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			data := read(t, filepath.Join(path, file))
			write(t, filepath.Join(path, file), data[:len(data)*part/2])
		}
	}
	for _, tt := range []struct {
		name  string
		fault func(t *testing.T, path string)
		want  string
	}{
		{"identity missing", drop(identity), identity},
		{"trust store missing", drop(trust), trust},
		{"both missing", drop(identity, trust), identity},
		{"identity cut", cut(identity, 1), identity},
		{"trust store cut", cut(trust, 1), trust},
		{"identity empty", cut(identity, 0), identity},
		{"trust store empty", cut(trust, 0), trust},
		{"identity of the older certificate", func(t *testing.T, path string) {
			write(t, filepath.Join(path, identity), read(t, filepath.Join(filepath.Dir(path), "a", identity)))
		}, identity},
		{"trust store of another authority", func(t *testing.T, path string) {
			root, issuing := newAuthority(t, testNow)
			data, err := p12.EncodeTrustStore([]*x509.Certificate{root.cert, issuing.cert}, "atakatak")
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(path, trust), data)
		}, trust},
		{"key of another certificate", func(t *testing.T, path string) {
			other, _ := newAuthority(t, testNow)
			data, err := p12.Encode(other.signer, certsIn(t, filepath.Join(path, "cert.pem"))[0], nil, "atakatak")
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(path, identity), data)
		}, identity},
		{"record and identity of another authority", func(t *testing.T, path string) {
			foreign := foreignRecord(t)
			for _, f := range []string{"cert.pem", identity} {
				write(t, filepath.Join(path, f), read(t, filepath.Join(foreign, f)))
			}
		}, identity},
		{"whole folder of another authority", func(t *testing.T, path string) {
			foreign := foreignRecord(t)
			for _, f := range []string{"cert.pem", identity, trust} {
				write(t, filepath.Join(path, f), read(t, filepath.Join(foreign, f)))
			}
		}, trust},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := newDir(t)
			now := time.Now()
			takRecord(t, dir, "alice", 0xa, now.AddDate(0, -1, 0))
			path := takRecord(t, dir, "alice", 0xb, now)
			tt.fault(t, path)
			t.Chdir(t.TempDir())
			code, out, errOut := runPackage("alice", "-client", "atak", "-host", "10.1.2.3", "-dir", dir)
			if code != 1 || !strings.Contains(errOut, filepath.Join("b", tt.want)) || !strings.Contains(errOut, "semtak user renew alice -dir ") {
				t.Errorf("exit %d, want 1 naming %s:\n%s%s", code, tt.want, out, errOut)
			}
			if left := files(t, "."); len(left) > 0 {
				t.Errorf("written: %q", left)
			}
		})
	}
}

// foreignRecord is a whole certificate b of alice from another authority.
func foreignRecord(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "ca")
	if _, err := create(dir, nil, testNow); err != nil {
		t.Fatal(err)
	}
	return takRecord(t, dir, "alice", 0xb, time.Now())
}

// pasted returns the arguments a shell gives to the semtak command that text
// prints on a line of its own.
func pasted(t *testing.T, text string) []string {
	t.Helper()
	for line := range strings.Lines(text) {
		if command, ok := strings.CutPrefix(line, "  semtak "); ok {
			out, err := exec.Command("sh", "-c", `printf '%s\0' `+command).Output()
			if err != nil {
				t.Fatalf("%s: %v", command, err)
			}
			return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
		}
	}
	t.Fatalf("no command in:\n%s", text)
	return nil
}

// Each command is pasted in another directory than the one that printed it.
//
// spec: data-packages / Package warnings
// spec: data-packages / Damaged certificate records and files
// spec: data-packages / Packaged certificate
func TestPrintedCommandsNameTheAuthority(t *testing.T) {
	work := t.TempDir()
	relative := "box's own  $HOME ca"
	dir := filepath.Join(work, relative)
	if err := os.Rename(newDir(t), dir); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	takRecord(t, dir, "alice", 0xa, now.AddDate(0, -1, 0))
	path := takRecord(t, dir, "alice", 0xb, now)
	run := func(text string, want ...string) {
		t.Helper()
		args := pasted(t, text)
		if !slices.Equal(args[:len(args)-1], want) {
			t.Fatalf("printed %q, want %q and the directory", args, want)
		}
		t.Chdir(t.TempDir())
		if code, _, errOut := runUser(args[1:]...); code != 0 {
			t.Fatalf("%q: exit %d: %s", args, code, errOut)
		}
		t.Chdir(work)
	}
	pack := func(want int) string {
		t.Helper()
		code, out, errOut := runPackage("alice", "-client", "itak", "-host", "box", "-dir", relative)
		if code != want {
			t.Fatalf("package: exit %d, want %d: %s", code, want, errOut)
		}
		return out + errOut
	}
	t.Chdir(work)

	run(pack(0), "user", "cancel", "alice", "-serial", "b", "-dir")
	records, err := listClients(dir)
	if err != nil || len(records) != 2 || !records[0].cancelled || records[1].cancelled {
		t.Fatalf("not exactly serial b is cancelled: %+v, %v", records, err)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(path), "a", "truststore.p12")); err != nil {
		t.Fatal(err)
	}
	run(pack(1), "user", "renew", "alice", "-dir") // a lost file
	_, out, _ := runUser("cancel", "alice", "-dir", relative)
	run(pack(1), "user", "renew", "alice", "-dir") // nothing usable
	run(out, "user", "renew", "alice", "-dir")
	if records, err = listClients(dir); err != nil || len(records) != 5 {
		t.Errorf("%d certificates after three renewals of two, err %v", len(records), err)
	}
}

// spec: certificate-authority / Client certificate issue
// spec: certificate-authority / User list
// spec: certificate-authority / Stated key profile
func TestPrintedCommandsQuoteTheAuthority(t *testing.T) {
	t.Chdir(t.TempDir())
	const relative = "my ca"
	wd, err := resolveDir(".")
	if err != nil {
		t.Fatal(err)
	}
	quoted := " -dir '" + filepath.Join(wd, relative) + "'\n"
	_, initOut, _ := runMain("init", "-dir", relative)
	_, serverOut, _ := runMain("server", "-dir", relative)
	_, listOut, _ := runUser("list", "-dir", relative)
	_, addOut, _ := runUser("add", "alice", "-dir", relative)
	_, _, againOut := runUser("add", "Alice", "-dir", relative)
	for _, tt := range []struct{ out, want string }{
		{initOut, "  semtak ca export-root -out <file on removable storage>"},
		{initOut, "  semtak ca server -host <address>"},
		{serverOut, "  semtak ca server -host <address>"},
		{listOut, "  semtak user add <name>"},
		{addOut, "  semtak user renew alice"},
		{againOut, "  semtak user renew <name>"},
	} {
		if !strings.Contains(tt.out, tt.want+quoted) {
			t.Errorf("no %q in:\n%s", tt.want+quoted, tt.out)
		}
	}
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	names, err := visible(dir)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// unzip returns the entries of a zip and checks their dates and that no path
// comes twice.
func unzip(t *testing.T, data []byte, made time.Time) map[string]string {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]string{}
	for _, f := range r.File {
		if _, twice := entries[f.Name]; twice {
			t.Errorf("%s comes twice", f.Name)
		}
		if d := f.Modified.Sub(made).Abs(); d > 2*time.Second {
			t.Errorf("%s is dated %s", f.Name, f.Modified)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		entries[f.Name] = string(content)
	}
	return entries
}

var uidValue = regexp.MustCompile(`name="uid" value="([^"]+)"`)

// takeUID returns the manifest's uid and the manifest with UID in its place.
func takeUID(t *testing.T, manifest string) (uid, rest string) {
	t.Helper()
	m := uidValue.FindStringSubmatch(manifest)
	if m == nil {
		t.Fatalf("no uid in:\n%s", manifest)
	}
	return m[1], strings.Replace(manifest, m[1], "UID", 1)
}

func checkEntries(t *testing.T, got map[string]string, want map[string]string) {
	t.Helper()
	if g, w := slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)); !slices.Equal(g, w) {
		t.Errorf("entries %q, want %q", g, w)
	}
	for name, data := range want {
		if got[name] != data {
			t.Errorf("%s holds\n%.2000q\nwant\n%.2000q", name, got[name], data)
		}
	}
}

// Written by hand from docs/protocol/data-packages.md.
const (
	wantATAKManifest = `<?xml version="1.0" encoding="UTF-8"?>
<MissionPackageManifest version="2">
  <Configuration>
    <Parameter name="uid" value="UID"></Parameter>
    <Parameter name="name" value="SemTak alice"></Parameter>
    <Parameter name="onReceiveImport" value="true"></Parameter>
    <Parameter name="onReceiveDelete" value="true"></Parameter>
  </Configuration>
  <Contents>
    <Content ignore="false" zipEntry="semtak/config.pref"></Content>
    <Content ignore="false" zipEntry="semtak/truststore.p12"></Content>
    <Content ignore="false" zipEntry="semtak/client-alice.p12"></Content>
  </Contents>
</MissionPackageManifest>`

	wantATAKPref = `<?xml version="1.0" encoding="UTF-8"?>
<preferences>
  <preference version="1" name="cot_streams">
    <entry key="count" class="class java.lang.Integer">1</entry>
    <entry key="description0" class="class java.lang.String">SemTak 10.1.2.3</entry>
    <entry key="enabled0" class="class java.lang.Boolean">true</entry>
    <entry key="connectString0" class="class java.lang.String">10.1.2.3:8089:ssl</entry>
    <entry key="caLocation0" class="class java.lang.String">cert/truststore.p12</entry>
    <entry key="caPassword0" class="class java.lang.String">atakatak</entry>
    <entry key="certificateLocation0" class="class java.lang.String">cert/client-alice.p12</entry>
    <entry key="clientPassword0" class="class java.lang.String">atakatak</entry>
  </preference>
</preferences>`

	wantITAKPref = `<?xml version="1.0" encoding="UTF-8"?>
<preferences>
  <preference version="1" name="cot_streams">
    <entry key="count" class="class java.lang.Integer">1</entry>
    <entry key="description0" class="class java.lang.String">SemTak box.local</entry>
    <entry key="enabled0" class="class java.lang.Boolean">true</entry>
    <entry key="connectString0" class="class java.lang.String">box.local:9000:ssl</entry>
  </preference>
  <preference version="1" name="com.atakmap.app_preferences">
    <entry key="caLocation" class="class java.lang.String">cert/truststore.p12</entry>
    <entry key="caPassword" class="class java.lang.String">atakatak</entry>
    <entry key="certificateLocation" class="class java.lang.String">cert/client-alice.p12</entry>
    <entry key="clientPassword" class="class java.lang.String">atakatak</entry>
  </preference>
</preferences>`

	wantWinTAKManifest = `<?xml version="1.0" encoding="UTF-8"?>
<MissionPackageManifest version="2">
  <Configuration>
    <Parameter name="uid" value="UID"></Parameter>
    <Parameter name="name" value="SemTak alice"></Parameter>
  </Configuration>
  <Contents>
    <Content ignore="false" zipEntry="semtak/alice.zip"></Content>
  </Contents>
</MissionPackageManifest>`
)

// spec: data-packages / Package command
// spec: data-packages / Package file
// spec: data-packages / ATAK package layout
// spec: data-packages / iTAK package layout
// spec: data-packages / WinTAK package layout
// spec: data-packages / Connection address
// spec: data-packages / Package warnings
func TestPackageLayouts(t *testing.T) {
	dir := newDir(t)
	now := time.Now()
	stored := takRecord(t, dir, "alice", 0xabc, now)
	before := snapshot(t, dir)
	identity, trust := before[filepath.Join(stored, "client-alice.p12")], before[filepath.Join(stored, "truststore.p12")]
	t.Chdir(t.TempDir())

	// Flags come before and after the user.
	pack := func(app string, args ...string) map[string]string {
		t.Helper()
		code, out, errOut := runPackage(append([]string{"-dir", dir, "alice", "-client", app}, args...)...)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: exit %d: %s", app, code, errOut)
		}
		end := now.Add(730 * 24 * time.Hour).UTC().Format("2006-01-02")
		for _, want := range []string{"alice-" + app + ".zip", "serial abc", end, "private key", "semtak user cancel alice -serial abc"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: the output does not say %q:\n%s", app, want, out)
			}
		}
		file := "alice-" + app + ".zip"
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %o", file, info.Mode().Perm())
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		return unzip(t, data, now)
	}
	checkATAK := func(entries map[string]string) (uid string) {
		t.Helper()
		uid, entries["MANIFEST/manifest.xml"] = takeUID(t, entries["MANIFEST/manifest.xml"])
		checkEntries(t, entries, map[string]string{
			"MANIFEST/manifest.xml":   wantATAKManifest,
			"semtak/config.pref":      wantATAKPref,
			"semtak/truststore.p12":   trust,
			"semtak/client-alice.p12": identity,
		})
		return uid
	}

	first := checkATAK(pack("atak", "-host", "10.1.2.3"))
	if second := checkATAK(pack("atak", "-host", "10.1.2.3")); first == second {
		t.Errorf("two packages have the uid %s", first)
	}
	checkEntries(t, pack("itak", "-host", "box.local", "-port", "9000"), map[string]string{
		"config.pref": wantITAKPref, "truststore.p12": trust, "client-alice.p12": identity,
	})

	outer := pack("wintak", "-host", "10.1.2.3")
	inner := outer["semtak/alice.zip"]
	outerUID, manifest := takeUID(t, outer["MANIFEST/manifest.xml"])
	outer["MANIFEST/manifest.xml"] = manifest
	checkEntries(t, outer, map[string]string{"MANIFEST/manifest.xml": wantWinTAKManifest, "semtak/alice.zip": inner})
	if innerUID := checkATAK(unzip(t, []byte(inner), now)); innerUID == outerUID {
		t.Errorf("both manifests have the uid %s", innerUID)
	}
	sameFiles(t, dir, before)
}

// spec: data-packages / Package file
func TestPackageFile(t *testing.T) {
	dir := newDir(t)
	takRecord(t, dir, "alice", 1, time.Now())
	before := snapshot(t, dir)
	work := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Join(dir, "users"), link); err != nil {
		t.Fatal(err)
	}
	args := []string{"alice", "-client", "itak", "-host", "10.1.2.3", "-dir", dir}

	for _, inside := range []string{dir, filepath.Join(dir, "users", "alice"), link} {
		t.Chdir(inside)
		if code, _, errOut := runPackage(args...); code != 1 || !strings.Contains(errOut, "inside the authority") {
			t.Errorf("in %s: exit %d: %s", inside, code, errOut)
		}
	}
	sameFiles(t, dir, before)

	t.Chdir(work)
	old := syncFile
	swap(t, &syncFile, func(*os.File) error { return errors.New("disk full") })
	if code, _, errOut := runPackage(args...); code != 1 || !strings.Contains(errOut, "disk full") {
		t.Errorf("failed write: exit %d: %s", code, errOut)
	}
	if left := files(t, "."); len(left) > 0 {
		t.Errorf("a failed write left %q", left)
	}
	swap(t, &remove, func(string) error { return errors.New("stuck") })
	if code, _, errOut := runPackage(args...); code != 1 || !strings.Contains(errOut, "still in alice-itak.zip") {
		t.Errorf("failed removal: exit %d: %s", code, errOut)
	}
	syncFile = old

	write(t, "alice-itak.zip", []byte("mine"))
	if code, _, errOut := runPackage(args...); code != 1 || !strings.Contains(errOut, "alice-itak.zip already exists") {
		t.Errorf("existing file: exit %d: %s", code, errOut)
	}
	if data, err := os.ReadFile("alice-itak.zip"); err != nil || string(data) != "mine" {
		t.Errorf("the existing file now holds %q (%v)", data, err)
	}
}

// spec: data-packages / Damaged certificate records and files
func TestPackageNamesUnreadableRecord(t *testing.T) {
	dir := newDir(t)
	takRecord(t, dir, "alice", 1, time.Now())
	write(t, filepath.Join(dir, "users", "alice", "alice", "2", "cert.pem"), []byte("x"))
	t.Chdir(t.TempDir())
	code, out, errOut := runPackage("alice", "-client", "atak", "-host", "box", "-dir", dir)
	if code != 0 || !strings.Contains(out, "serial 1\n") || !strings.Contains(errOut, filepath.Join("2", "cert.pem")) {
		t.Errorf("exit %d: %s%s", code, out, errOut)
	}
}

// spec: data-packages / Connection address
// spec: data-packages / Package command
func TestPackageRefusals(t *testing.T) {
	dir := newDir(t)
	takRecord(t, dir, "alice", 1, time.Now())
	t.Chdir(t.TempDir())
	for _, tt := range []struct {
		code int
		want string
		args []string
	}{
		{2, "one user name", []string{"-client", "atak", "-host", "box"}},
		{2, "one user name", []string{"alice", "bob", "-client", "atak", "-host", "box"}},
		{2, `"../alice"`, []string{"../alice", "-client", "atak", "-host", "box"}},
		{2, "-client", []string{"alice", "-host", "box"}},
		{2, `"ATAK"`, []string{"alice", "-client", "ATAK", "-host", "box"}},
		{2, "-host is required", []string{"alice", "-client", "atak"}},
		{2, "not a host name", []string{"alice", "-client", "atak", "-host", ""}},
		{2, "not a host name", []string{"alice", "-client", "atak", "-host", "10.1.2.3:8089"}},
		{2, "one connection", []string{"alice", "-client", "atak", "-host", "box", "-host", "10.1.2.3"}},
		{2, "IPv6", []string{"alice", "-client", "atak", "-host", "fd00::1"}},
		{2, "IPv6", []string{"alice", "-client", "atak", "-host", "::ffff:192.0.2.1"}},
		{2, "IPv6", []string{"alice", "-client", "atak", "-host", "::ffff:c000:201"}},
		{2, "IPv6", []string{"alice", "-client", "atak", "-host", "fe80::1%eth0"}},
		{2, "-port is 0", []string{"alice", "-client", "atak", "-host", "box", "-port", "0"}},
		{2, "-port is 65536", []string{"alice", "-client", "atak", "-host", "box", "-port", "65536"}},
		{1, "no user", []string{"bob", "-client", "atak", "-host", "box"}},
	} {
		code, _, errOut := runPackage(append(tt.args, "-dir", dir)...)
		if code != tt.code || !strings.Contains(errOut, tt.want) {
			t.Errorf("%q: exit %d, want %d and %q: %s", tt.args, code, tt.code, tt.want, errOut)
		}
	}
	if left := files(t, "."); len(left) > 0 {
		t.Errorf("written: %q", left)
	}
	for _, port := range []string{"1", "65535"} {
		if code, _, errOut := runPackage("alice", "-client", "atak", "-host", "box", "-port", port, "-dir", dir); code != 0 {
			t.Errorf("port %s: exit %d: %s", port, code, errOut)
		}
		if err := os.Remove("alice-atak.zip"); err != nil {
			t.Error(err)
		}
	}
}
