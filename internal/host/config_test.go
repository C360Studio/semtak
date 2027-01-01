package host

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// spec: host-runtime / Offline validation
func TestValidateAcceptsAConfigurationInUse(t *testing.T) {
	inUse, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer inUse.Close()
	if err := Validate(writeConfig(t, inUse.Addr().(*net.TCPAddr).Port)); err != nil {
		t.Errorf("Validate = %v, want nil", err)
	}
	if err := Validate(""); err != nil {
		t.Errorf("Validate of the built-in configuration = %v, want nil", err)
	}
}

// spec: host-runtime / Offline validation
// spec: host-runtime / External NATS server
func TestValidateRefusesAndNamesTheFault(t *testing.T) {
	const platform = `"platform": {"org": "test", "id": "box"}`
	for name, tc := range map[string]struct{ body, want string }{
		"not JSON":             {`{`, "parse"},
		"no platform":          {`{"version": "1.0.0"}`, "platform.org"},
		"unknown service":      {`{` + platform + `, "services": {"nope": {"enabled": true}}}`, "nope"},
		"unknown service key":  {`{` + platform + `, "services": {"service-manager": {"enabled": true, "config": {"http_hots": "x"}}}}`, "http_hots"},
		"key in capitals":      {`{` + platform + `, "services": {"service-manager": {"enabled": true, "config": {"HTTP_HOST": "x"}}}}`, "HTTP_HOST"},
		"null host":            {`{` + platform + `, "services": {"service-manager": {"enabled": true, "config": {"http_host": null}}}}`, "http_host is null"},
		"config not an object": {`{` + platform + `, "services": {"service-manager": {"enabled": true, "config": 7}}}`, "service-manager"},
		"port out of range":    {`{` + platform + `, "services": {"service-manager": {"enabled": true, "config": {"http_port": 70000}}}}`, "70000"},
		"unknown component":    {`{` + platform + `, "components": {"c1": {"type": "input", "name": "nope", "enabled": true}}}`, "c1"},
		"NATS URLs":            {`{` + platform + `, "nats": {"urls": ["nats://localhost:4222"]}}`, "-nats-url"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := Validate(writeFile(t, tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Validate = %v, want an error naming %q", err, tc.want)
			}
		})
	}
	if err := Validate(t.TempDir() + "/absent.json"); err == nil {
		t.Error("Validate of an absent file = nil, want an error")
	}
}

// spec: host-runtime / Readiness endpoint
func TestPartialFileKeepsTheListenerDefaults(t *testing.T) {
	const loopback8070 = `{"http_host":"127.0.0.1","http_port":8070}`
	for name, tc := range map[string]struct {
		services, manager string
		metrics           bool
	}{
		"no services":        {``, loopback8070, false},
		"another service":    {`, "services": {"heartbeat": {"enabled": false}}`, loopback8070, false},
		"manager, no config": {`, "services": {"service-manager": {"enabled": true}}`, loopback8070, false},
		"null config":        {`, "services": {"service-manager": {"enabled": true, "config": null}}`, loopback8070, false},
		"port only": {`, "services": {"service-manager": {"enabled": true, "config": {"http_port": 18070}}}`,
			`{"http_host":"127.0.0.1","http_port":18070}`, false},
		"host only": {`, "services": {"service-manager": {"enabled": true, "config": {"http_host": "0.0.0.0"}}}`,
			`{"http_host":"0.0.0.0","http_port":8070}`, false},
		"metrics on": {`, "services": {"metrics": {"enabled": true, "config": {"port": 19090}}}`, loopback8070, true},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := loadConfig(writeFile(t, `{"version": "1.0.0", "platform": {"org": "test", "id": "box"}`+tc.services+`}`))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.ReplaceAll(string(cfg.Services["service-manager"].Config), " ", ""); got != tc.manager {
				t.Errorf("service-manager config = %s, want %s", got, tc.manager)
			}
			metrics, listed := cfg.Services["metrics"] // SemEngine turns on a metrics service that is not listed
			if !listed || metrics.Enabled != tc.metrics {
				t.Errorf("metrics listed %v, enabled %v, want it listed and enabled %v", listed, metrics.Enabled, tc.metrics)
			}
		})
	}
}

// spec: host-runtime / Configuration file precedence
// spec: host-runtime / External NATS server
func TestEnvironmentOverridesAreRefused(t *testing.T) {
	named := writeConfig(t, freePort(t))
	for _, name := range []string{"SEMENGINE_PLATFORM_ID", "SEMENGINE_PLATFORM_TYPE", "SEMENGINE_PLATFORM_REGION", "SEMENGINE_NATS_URLS"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "other")
			for _, path := range []string{"", named} {
				if err := Validate(path); err == nil || !strings.Contains(err.Error(), name) {
					t.Errorf("Validate(%q) = %v, want an error naming %s", path, err, name)
				}
				dataDir := filepath.Join(t.TempDir(), "data")
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second) // ends a host that did start
				err := Run(ctx, Options{ConfigPath: path, DataDir: dataDir, Logger: slog.New(slog.DiscardHandler)})
				cancel()
				if err == nil || !strings.Contains(err.Error(), name) {
					t.Errorf("Run(%q) = %v, want an error naming %s", path, err, name)
				}
				if _, err := os.Stat(dataDir); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("Run(%q) touched the data directory: %v", path, err)
				}
			}
		})
	}
}
