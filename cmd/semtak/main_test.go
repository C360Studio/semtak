package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// asCommand makes the test binary behave as semtak itself.
const asCommand = "SEMTAK_TEST_AS_COMMAND"

func TestMain(m *testing.M) {
	if os.Getenv(asCommand) != "" {
		main()
	}
	os.Exit(m.Run())
}

// semtak returns the command in an empty working directory, and its output.
func semtak(t *testing.T, args ...string) (*exec.Cmd, *bytes.Buffer) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, self, args...)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), asCommand+"=1")
	out := &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = out, out
	return cmd, out
}

func exitCode(t *testing.T, err error) int {
	t.Helper()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if exit == nil {
		return 0
	}
	return exit.ExitCode()
}

// spec: host-runtime / Single-binary host boot
// spec: host-runtime / Ordered shutdown
func TestRunExitsCleanlyOnEachSignal(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			port := l.Addr().(*net.TCPAddr).Port
			l.Close()
			cfg := filepath.Join(t.TempDir(), "semtak.json")
			body := fmt.Sprintf(`{"version": "1.0.0", "platform": {"org": "test", "id": "box"}, "services": {
				"service-manager": {"enabled": true, "config": {"http_host": "127.0.0.1", "http_port": %d}},
				"metrics": {"enabled": false}},
				"components": {"tak-stream": {"type": "gateway", "name": "tak-stream", "enabled": false}}}`, port)
			if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd, out := semtak(t, "run", "-config", cfg)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			ended := make(chan error, 1)
			go func() { ended <- cmd.Wait() }()
			for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/readyz", port))
				if err == nil {
					resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						break
					}
				}
				select {
				case err := <-ended:
					t.Fatalf("ended before it was ready: %v\n%s", err, out)
				default:
				}
				if time.Now().After(deadline) {
					t.Fatal("not ready in time")
				}
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			if code := exitCode(t, <-ended); code != 0 {
				t.Errorf("exit code %d, want 0\n%s", code, out)
			}
			if _, err := os.Stat(filepath.Join(cmd.Dir, ".semtak")); err != nil {
				t.Errorf("default data directory: %v", err)
			}
		})
	}
}

// spec: host-runtime / Offline validation
func TestCommandLineExitCodes(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`{"version": "1.0.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "usage"},
		{[]string{"serve"}, 2, `unknown command "serve"`},
		{[]string{"run", "-port", "1"}, 2, "-port"},
		{[]string{"run", "-nats-url", ""}, 2, "the URL is empty"},
		{[]string{"validate", "extra"}, 2, `unexpected argument "extra"`},
		{[]string{"validate", "-h"}, 0, "-config"},
		{[]string{"validate", "-config", bad}, 1, "platform.org"},
		{[]string{"validate"}, 0, ""},
		{[]string{"version"}, 0, "semtak dev"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			t.Parallel()
			cmd, out := semtak(t, tc.args...)
			if code := exitCode(t, cmd.Run()); code != tc.code || !strings.Contains(out.String(), tc.want) {
				t.Errorf("exit code %d, want %d with %q in:\n%s", code, tc.code, tc.want, out)
			}
			if left, err := os.ReadDir(cmd.Dir); err != nil || len(left) > 0 {
				t.Errorf("files left behind: %v, %v", left, err)
			}
		})
	}
}

// spec: host-runtime / External NATS server
func TestFailedConnectionPrintsNoPassword(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := l.Addr().String()
	l.Close()
	for _, address := range []string{closed, "127.0.0.1:port", "[::1"} {
		cmd, out := semtak(t, "run", "-nats-url", "nats://user:s3cret@"+address)
		if code := exitCode(t, cmd.Run()); code != 1 || out.Len() == 0 {
			t.Errorf("%s: exit code %d, want 1 with a message", address, code)
		}
		if strings.Contains(out.String(), "s3cret") {
			t.Errorf("%s: the password is in the output:\n%s", address, out)
		}
	}
}

// spec: certificate-authority / Authority creation
// spec: certificate-authority / Root export
// spec: certificate-authority / Server certificate names
func TestCertificateAuthorityCommands(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	usb := filepath.Join(t.TempDir(), "offline.pem")
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"ca", "init", "-dir", dir}, 0},
		{[]string{"ca", "init", "-dir", dir}, 1},
		{[]string{"ca", "export-root", "-dir", dir, "-out", usb}, 0},
		{[]string{"ca", "server", "-dir", dir, "-host", "10.1.2.3"}, 0},
		{[]string{"ca", "renew"}, 2},
	} {
		cmd, out := semtak(t, tc.args...)
		if code := exitCode(t, cmd.Run()); code != tc.code {
			t.Errorf("%q: exit code %d, want %d\n%s", tc.args, code, tc.code, out)
		}
	}
	if _, err := os.Stat(usb); err != nil {
		t.Error(err)
	}
}

// spec: certificate-authority / Client certificate issue
// spec: certificate-authority / Client certificate renewal
// spec: certificate-authority / Client certificate cancellation
// spec: certificate-authority / User list
func TestUserCommands(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"ca", "init", "-dir", dir}, 0, ""},
		{[]string{"user", "add", "alice", "-dir", dir}, 0, "client-alice.p12"},
		{[]string{"user", "renew", "alice", "-pem", "-dir", dir}, 0, "key.pem"},
		{[]string{"user", "cancel", "alice", "-dir", dir}, 0, "Cancelled alice"},
		{[]string{"user", "list", "-dir", dir}, 0, "cancelled"},
		{[]string{"user", "remove"}, 2, "unknown command"},
	} {
		cmd, out := semtak(t, tc.args...)
		if code := exitCode(t, cmd.Run()); code != tc.code || !strings.Contains(out.String(), tc.want) {
			t.Errorf("%q: exit code %d, want %d with %q in:\n%s", tc.args, code, tc.code, tc.want, out)
		}
	}
}

// spec: data-packages / Package command
// spec: data-packages / Package warnings
func TestPackageCommand(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	for _, args := range [][]string{{"ca", "init", "-dir", dir}, {"user", "add", "alice", "-dir", dir}} {
		if cmd, out := semtak(t, args...); cmd.Run() != nil {
			t.Fatalf("%q: %s", args, out)
		}
	}
	for _, app := range []string{"atak", "itak", "wintak"} {
		cmd, out := semtak(t, "package", "alice", "-client", app, "-host", "10.1.2.3", "-dir", dir)
		if code := exitCode(t, cmd.Run()); code != 0 || !strings.Contains(out.String(), "private key") {
			t.Errorf("%s: exit %d: %s", app, code, out)
		}
		if _, err := os.Stat(filepath.Join(cmd.Dir, "alice-"+app+".zip")); err != nil {
			t.Error(err)
		}
	}
	cmd, out := semtak(t, "package", "-h")
	if code := exitCode(t, cmd.Run()); code != 0 {
		t.Errorf("help: exit %d", code)
	}
	for _, app := range []string{"atak", "itak", "wintak"} {
		if !regexp.MustCompile(`(?m)^  ` + app + ` +UNTESTED`).MatchString(out.String()) {
			t.Errorf("the help does not mark %s as untested:\n%s", app, out)
		}
	}
}
