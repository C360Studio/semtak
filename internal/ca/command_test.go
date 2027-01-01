package ca

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runMain(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = Main(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// spec: certificate-authority / Stated key profile
func TestHelpStatesProfile(t *testing.T) {
	code, _, help := runMain("init", "-h")
	if code != 0 {
		t.Errorf("exit %d", code)
	}
	for _, want := range []string{"RSA", "2048 bits", "3652 days", "at most 730 days"} {
		if !strings.Contains(help, want) {
			t.Errorf("the help does not say %q", want)
		}
	}
}

// spec: certificate-authority / Stated key profile
// spec: certificate-authority / Root export
// spec: certificate-authority / Server certificate names
func TestCommands(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	code, out, errOut := runMain("init", "-dir", dir, "-host", "10.1.2.3", "-host", "tak.example.org")
	if code != 0 {
		t.Fatalf("init: exit %d: %s", code, errOut)
	}
	authorities := certsIn(t, filepath.Join(dir, "ca.crt"))
	server := certsIn(t, filepath.Join(dir, "server.pem"))[0]
	for _, want := range []string{
		authorities[0].NotAfter.Format("2006-01-02"), server.NotAfter.Format("2006-01-02"),
		fmt.Sprintf("%x", authorities[0].SerialNumber), fmt.Sprintf("%x", authorities[1].SerialNumber),
		"10.1.2.3", "tak.example.org", "export-root",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("init does not print %q:\n%s", want, out)
		}
	}

	file := filepath.Join(t.TempDir(), "offline.pem")
	if code, out, errOut = runMain("export-root", "-dir", dir, "-out", file); code != 0 || !strings.Contains(out, "offline.pem") {
		t.Errorf("export-root: exit %d: %s%s", code, out, errOut)
	}
	if _, err := os.Stat(file); err != nil {
		t.Error(err)
	}
	if code, out, errOut = runMain("server", "-dir", dir, "-host", "10.9.9.9"); code != 0 || !strings.Contains(out, "10.9.9.9") || strings.Contains(out, "10.1.2.3") {
		t.Errorf("server: exit %d: %s%s", code, out, errOut)
	}
}

// spec: certificate-authority / Authority creation
// spec: certificate-authority / Root export
// spec: certificate-authority / Server certificate names
func TestCommandRefusals(t *testing.T) {
	dir := newDir(t)
	before := snapshot(t, dir)
	for _, tt := range []struct {
		code int
		want string
		args []string
	}{
		{2, "usage", nil},
		{2, `"renew"`, []string{"renew"}},
		{2, `"extra"`, []string{"server", "-dir", dir, "extra"}},
		{2, "-out is required", []string{"export-root", "-dir", dir}},
		{2, "10.1.2.3:8089", []string{"server", "-dir", dir, "-host", "10.1.2.3:8089"}},
		{1, dir, []string{"init", "-dir", dir}},
		{1, "inside the authority", []string{"export-root", "-dir", dir, "-out", filepath.Join(dir, "x.pem")}},
		{1, "issuing.pem", []string{"server", "-dir", filepath.Join(dir, "missing")}},
	} {
		if code, _, errOut := runMain(tt.args...); code != tt.code || !strings.Contains(errOut, tt.want) {
			t.Errorf("%q: exit %d, want %d and %q: %s", tt.args, code, tt.code, tt.want, errOut)
		}
		sameFiles(t, dir, before)
	}
}
