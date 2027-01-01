package host

import (
	"net"
	"strings"
	"testing"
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
		"not JSON":            {`{`, "parse"},
		"no platform":         {`{"version": "1.0.0"}`, "platform.org"},
		"unknown service":     {`{` + platform + `, "services": {"nope": {"enabled": true}}}`, "nope"},
		"unknown service key": {`{` + platform + `, "services": {"service-manager": {"enabled": true, "config": {"http_hots": "x"}}}}`, "http_hots"},
		"port out of range":   {`{` + platform + `, "services": {"service-manager": {"enabled": true, "config": {"http_port": 70000}}}}`, "70000"},
		"unknown component":   {`{` + platform + `, "components": {"c1": {"type": "input", "name": "nope", "enabled": true}}}`, "c1"},
		"NATS URLs":           {`{` + platform + `, "nats": {"urls": ["nats://localhost:4222"]}}`, "-nats-url"},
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
	t.Setenv("SEMENGINE_NATS_URLS", "nats://elsewhere:4222")
	if err := Validate(""); err == nil || !strings.Contains(err.Error(), "-nats-url") {
		t.Errorf("Validate with SEMENGINE_NATS_URLS = %v, want an error naming -nats-url", err)
	}
}
