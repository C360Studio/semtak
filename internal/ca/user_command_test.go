package ca

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func runUser(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = UserMain(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// spec: certificate-authority / Client certificate issue
// spec: certificate-authority / TAK client files
// spec: certificate-authority / PEM client files
// spec: certificate-authority / Client certificate cancellation
// spec: certificate-authority / User list
func TestUserCommands(t *testing.T) {
	dir := newDir(t)
	code, out, errOut := runUser("list", "-dir", dir)
	if code != 0 || !strings.Contains(out, "No client certificate") {
		t.Errorf("empty list: exit %d: %s%s", code, out, errOut)
	}

	code, out, errOut = runUser("add", "alice", "-dir", dir)
	records, err := listClients(dir)
	if code != 0 || err != nil || len(records) != 1 {
		t.Fatalf("add: exit %d, %d certificates, err %v: %s", code, len(records), err, errOut)
	}
	first := records[0].cert
	serial := fmt.Sprintf("%x", first.SerialNumber)
	for _, want := range []string{first.NotAfter.Format("2006-01-02"), serial, filepath.Join("users", "alice", "alice", serial), "client-alice.p12", "truststore.p12", "atakatak", "does not protect"} {
		if !strings.Contains(out, want) {
			t.Errorf("add does not print %q:\n%s", want, out)
		}
	}
	// A flag before the name, and one after it.
	if code, out, errOut = runUser("renew", "-pem", "alice", "-dir", dir); code != 0 || !strings.Contains(out, "key.pem") || strings.Contains(out, ".p12") {
		t.Errorf("renew: exit %d: %s%s", code, out, errOut)
	}
	if code, out, errOut = runUser("cancel", "alice", "-serial", serial, "-dir", dir); code != 0 || !strings.Contains(out, serial) {
		t.Errorf("cancel: exit %d: %s%s", code, out, errOut)
	}
	code, out, errOut = runUser("list", "-dir", dir)
	if code != 0 || strings.Count(out, "alice") != 2 || strings.Count(out, "cancelled") != 1 {
		t.Errorf("list: exit %d: %s%s", code, out, errOut)
	}
	for line := range strings.Lines(out) {
		if strings.Contains(line, serial) != strings.Contains(line, "cancelled") {
			t.Errorf("the wrong certificate is marked:\n%s", out)
		}
	}

	record(t, dir, "bob", 1, testNow)
	write(t, filepath.Join(dir, "users", "bob", "bob", "1", "cert.pem"), []byte("x"))
	code, out, errOut = runUser("list", "-dir", dir)
	if code != 1 || strings.Count(out, "alice") != 2 || !strings.Contains(errOut, filepath.Join("bob", "1", "cert.pem")) {
		t.Errorf("damaged record: exit %d: %s%s", code, out, errOut)
	}
}

// spec: certificate-authority / User list
func TestListMarksEnded(t *testing.T) {
	dir := newDir(t)
	record(t, dir, "alice", 0xaaa, testNow)
	record(t, dir, "alice", 0xbbb, testNow.AddDate(1, 0, 0))
	record(t, dir, "alice", 0xccc, testNow)
	if _, err := cancelClient(dir, "alice", "ccc"); err != nil {
		t.Fatal(err)
	}
	// The first and last end on 2029-01-14 at 12:00.
	for _, tt := range []struct {
		now  time.Time
		want map[string]string
	}{
		{day(2029, 1, 14), map[string]string{"aaa": "UTC aaa", "bbb": "UTC bbb", "ccc": "UTC cancelled ccc"}},
		{day(2029, 1, 14).Add(time.Second), map[string]string{"aaa": "UTC ended aaa", "bbb": "UTC bbb", "ccc": "UTC cancelled, ended ccc"}},
	} {
		var out bytes.Buffer
		if err := runList(&out, dir, tt.now); err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(out.String()), " ")
		for serial, want := range tt.want {
			if !strings.Contains(text, want) {
				t.Errorf("at %v: serial %s: no %q in\n%s", tt.now, serial, want, out.String())
			}
		}
	}
}

// spec: certificate-authority / User names
// spec: certificate-authority / Client certificate issue
// spec: certificate-authority / Client certificate cancellation
func TestUserCommandRefusals(t *testing.T) {
	dir := newDir(t)
	record(t, dir, "alice", 1, testNow)
	before := snapshot(t, filepath.Dir(dir))
	for _, tt := range []struct {
		code int
		want string
		args []string
	}{
		{2, "usage", nil},
		{2, `"remove"`, []string{"remove"}},
		{2, "one user name", []string{"add", "-dir", dir}},
		{2, "one user name", []string{"add", "bob", "carol", "-dir", dir}},
		{2, `"../bob"`, []string{"add", "../bob", "-dir", dir}},
		{2, `"a b"`, []string{"renew", "a b", "-dir", dir}},
		{2, "-serial", []string{"add", "bob", "-serial", "1", "-dir", dir}},
		{2, "the serial is empty", []string{"cancel", "alice", "-serial", "", "-dir", dir}},
		{2, `"alice"`, []string{"list", "alice", "-dir", dir}},
		{1, "already exists", []string{"add", "Alice", "-dir", dir}},
		{1, "no user", []string{"renew", "bob", "-dir", dir}},
		{1, `"2"`, []string{"cancel", "alice", "-serial", "2", "-dir", dir}},
		{1, "missing", []string{"add", "bob", "-dir", filepath.Join(dir, "missing")}},
		{1, "missing", []string{"list", "-dir", filepath.Join(dir, "missing")}},
	} {
		if code, _, errOut := runUser(tt.args...); code != tt.code || !strings.Contains(errOut, tt.want) {
			t.Errorf("%q: exit %d, want %d and %q: %s", tt.args, code, tt.code, tt.want, errOut)
		}
		sameFiles(t, filepath.Dir(dir), before)
	}
}

// spec: certificate-authority / Client certificate issue
// spec: certificate-authority / TAK client files
func TestUserHelp(t *testing.T) {
	if code, out, _ := runUser("-h"); code != 0 || !strings.Contains(out, "cancel <name>") {
		t.Errorf("exit %d: %s", code, out)
	}
	for _, command := range []string{"add", "renew"} {
		code, _, help := runUser(command, "-h")
		if code != 0 {
			t.Errorf("%s: exit %d", command, code)
		}
		for _, want := range []string{"at most 730 days", "'users'", "private key", "atakatak", "-pem"} {
			if !strings.Contains(help, want) {
				t.Errorf("%s: the help does not say %q", command, want)
			}
		}
	}
	if _, err := os.Stat(".semtak"); err == nil {
		t.Error("help wrote to the working directory")
	}
}
