package host

import (
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/semtak/internal/ca"
)

// takConfig writes a configuration with the given tak-stream settings.
func takConfig(t *testing.T, readyPort int, settings string) string {
	t.Helper()
	return writeFile(t, fmt.Sprintf(`{"version": "1.0.0", "platform": {"org": "test", "id": "box"},
		"services": {"service-manager": {"enabled": true, "config": {"http_port": %d}}},
		"components": {"tak-stream": {"type": "gateway", "name": "tak-stream", "enabled": true, "config": %s}}}`, readyPort, settings))
}

// spec: host-runtime / TAK listener by default
// spec: host-runtime / Single-binary host boot
func TestBootedHostAdmitsTAKClient(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	if code := ca.Main([]string{"init", "-dir", dir}, io.Discard, t.Output()); code != 0 {
		t.Fatalf("ca init: exit code %d", code)
	}
	if code := ca.UserMain([]string{"add", "-dir", dir, "-pem", "alice"}, io.Discard, t.Output()); code != 0 {
		t.Fatalf("user add: exit code %d", code)
	}
	certs, err := filepath.Glob(filepath.Join(dir, "users", "alice", "alice", "*", "cert.pem"))
	if err != nil || len(certs) != 1 {
		t.Fatalf("certificates: %v, %v", certs, err)
	}
	alice, err := tls.LoadX509KeyPair(certs[0], filepath.Join(filepath.Dir(certs[0]), "key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	port, takPort := freePort(t), freePort(t)
	h := boot(t, Options{ConfigPath: takConfig(t, port, fmt.Sprintf(`{"host": "127.0.0.1", "port": %d, "ca_dir": %q}`, takPort, dir)), DataDir: t.TempDir()})
	if !ready(port) {
		t.Error("the host is not ready")
	}
	conn, err := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", takPort), &tls.Config{InsecureSkipVerify: true, Certificates: []tls.Certificate{alice}, MaxVersion: tls.VersionTLS12})
	if err != nil { // over TLS 1.2 a refusal fails the client's handshake
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close()
	halt(t, h)
	_ = conn.SetDeadline(time.Now().Add(bootLimit))
	if _, err := conn.Read(make([]byte, 1)); err == nil || strings.Contains(err.Error(), "timeout") {
		t.Errorf("read after the host stopped = %v, want the connection closed", err)
	}
}

// spec: host-runtime / TAK listener by default
func TestMissingAuthorityFailsTheStart(t *testing.T) {
	t.Chdir(t.TempDir()) // where the default directory is looked for
	// No component is named, so this is the built-in one.
	path := writeFile(t, fmt.Sprintf(`{"version": "1.0.0", "platform": {"org": "test", "id": "box"},
		"services": {"service-manager": {"enabled": true, "config": {"http_port": %d}}}}`, freePort(t)))
	err := Run(t.Context(), Options{ConfigPath: path, DataDir: t.TempDir(), Logger: slog.New(slog.DiscardHandler)})
	for _, want := range []string{".semtak/ca", "semtak ca init"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Run = %v, want an error naming %s", err, want)
		}
	}
}

// spec: host-runtime / TAK listener by default
func TestFileDecidesAboutTheListener(t *testing.T) {
	for name, tc := range map[string]struct {
		components, instance, config string
		enabled                      bool
	}{
		"not named":    {``, "tak-stream", "", true},
		"turned off":   {`, "components": {"tak-stream": {"type": "gateway", "name": "tak-stream", "enabled": false}}`, "tak-stream", "", false},
		"own settings": {`, "components": {"tak-stream": {"type": "gateway", "name": "tak-stream", "enabled": true, "config": {"port": 9000}}}`, "tak-stream", `{"port":9000}`, true},
		"another name": {`, "components": {"field": {"type": "gateway", "name": "tak-stream", "enabled": true}}`, "field", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := loadConfig(writeFile(t, `{"version": "1.0.0", "platform": {"org": "test", "id": "box"}`+tc.components+`}`))
			if err != nil {
				t.Fatal(err)
			}
			got, ok := cfg.Components[tc.instance]
			if len(cfg.Components) != 1 || !ok || got.Enabled != tc.enabled || strings.ReplaceAll(string(got.Config), " ", "") != tc.config {
				t.Errorf("components = %+v, want only %s, enabled %v, with config %q", cfg.Components, tc.instance, tc.enabled, tc.config)
			}
		})
	}
}

// An entry under the built-in instance's key is the operator's, whatever it
// names: replacing it would listen on every address in place of what was asked.
//
// spec: host-runtime / Offline validation
// spec: host-runtime / TAK listener by default
func TestMisspelledListenerIsRefusedNotReplaced(t *testing.T) {
	for name, tc := range map[string]struct{ entry, want string }{
		"enabled":  {`{"type": "gateway", "name": "tak-strem", "enabled": true, "config": {"port": 9000}}`, `"tak-strem"`},
		"disabled": {`{"type": "gateway", "name": "tak-strem", "enabled": false}`, `"tak-strem"`},
		"null":     {`null`, `""`},
	} {
		t.Run(name, func(t *testing.T) {
			err := Validate(writeFile(t, `{"version": "1.0.0", "platform": {"org": "test", "id": "box"}, "components": {"tak-stream": `+tc.entry+`}}`))
			for _, want := range []string{"component tak-stream", tc.want} {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("Validate = %v, want an error with %s", err, want)
				}
			}
		})
	}
}

// Every setting a file gives a service is kept; only missing ones are filled.
//
// spec: host-runtime / Configuration file precedence
func TestServiceEntriesAreKept(t *testing.T) {
	cfg, err := loadConfig(writeFile(t, `{"version": "1.0.0", "platform": {"org": "test", "id": "box"}, "services": {
		"service-manager": {"enabled": true, "config": {"http_host": "10.1.2.3"}},
		"metrics": {"enabled": true, "config": {"port": 19090}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]struct {
		enabled bool
		config  string
	}{
		"service-manager": {true, `{"http_host":"10.1.2.3","http_port":8070}`},
		"metrics":         {true, `{"port":19090}`},
	} {
		got := cfg.Services[name]
		if got.Enabled != want.enabled || strings.ReplaceAll(string(got.Config), " ", "") != want.config {
			t.Errorf("%s = enabled %v, %s, want %v, %s", name, got.Enabled, got.Config, want.enabled, want.config)
		}
	}
}

// spec: host-runtime / Offline validation
func TestValidateJudgesTheListenerOffline(t *testing.T) {
	inUse, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer inUse.Close()
	good := fmt.Sprintf(`{"host": "127.0.0.1", "port": %d, "ca_dir": "/absent"}`, inUse.Addr().(*net.TCPAddr).Port)
	if err := Validate(takConfig(t, 8070, good)); err != nil {
		t.Errorf("Validate with the port in use and no authority = %v, want nil", err)
	}
	if err := Validate(takConfig(t, 8070, `{"max_conections": 5}`)); err == nil || !strings.Contains(err.Error(), "max_conections") {
		t.Errorf("Validate = %v, want an error naming max_conections", err)
	}
}
