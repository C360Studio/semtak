package takstream

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
)

// spec: tak-stream / Connection limits
// spec: tak-stream / Mutual TLS admission
func TestDefaultSettings(t *testing.T) {
	got, err := parseSettings(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := settings{Host: "0.0.0.0", Port: 8089, CADir: ".semtak/ca", MaxConnections: 500, MaxEventBytes: 65536,
		IdleTimeout: "5m", QueueEvents: 1000, idle: 300 * time.Second}
	if got != want {
		t.Errorf("defaults = %+v, want %+v", got, want)
	}
}

// spec: tak-stream / Connection limits
func TestSettingsAtAndOutsideTheirRange(t *testing.T) {
	for _, tc := range []struct{ config, refused string }{
		{`{"host": "::"}`, ""},
		{`{"host": "10.1.2.3"}`, ""},
		{`{"host": ""}`, "host"},
		{`{"host": "box.local"}`, "host"},
		{`{"port": 1}`, ""},
		{`{"port": 65535}`, ""},
		{`{"port": 0}`, "port"},
		{`{"port": 65536}`, "port"},
		{`{"ca_dir": ""}`, "ca_dir"},
		{`{"max_connections": 1}`, ""},
		{`{"max_connections": 0}`, "max_connections"},
		{`{"max_event_bytes": 1024}`, ""},
		{`{"max_event_bytes": 1023}`, "max_event_bytes"},
		{`{"max_event_bytes": 65536}`, ""},
		{`{"max_event_bytes": 65537}`, "max_event_bytes"},
		{`{"idle_timeout": "1ns"}`, ""},
		{`{"idle_timeout": "0s"}`, "idle_timeout"},
		{`{"idle_timeout": "-1s"}`, "idle_timeout"},
		{`{"idle_timeout": "300"}`, "idle_timeout"},
		{`{"queue_events": 1}`, ""},
		{`{"queue_events": 9000000000000000000}`, ""},
		{`{"queue_events": 0}`, "queue_events"},
		{`{"idle_timout": "5m"}`, "idle_timout"},
	} {
		// newListener has no authority here, so this also shows it looks for none.
		_, err := newListener([]byte(tc.config), slog.New(slog.DiscardHandler))
		_, portsErr := declarePorts([]byte(tc.config), "")
		for _, err := range []error{err, portsErr} {
			if tc.refused == "" && err != nil {
				t.Errorf("%s: %v, want it accepted", tc.config, err)
			}
			if tc.refused != "" && (err == nil || !strings.Contains(err.Error(), tc.refused)) {
				t.Errorf("%s: %v, want an error naming %s", tc.config, err, tc.refused)
			}
		}
	}
}

// spec: tak-stream / Connection limits
func TestPortIsDeclaredForConflictChecks(t *testing.T) {
	l, err := newListener([]byte(`{"host": "10.1.2.3", "port": 18089}`), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ports := l.InputPorts()
	if len(ports) != 1 || ports[0].Config.(component.NetworkPort) != (component.NetworkPort{Protocol: "tcp", Host: "10.1.2.3", Port: 18089}) {
		t.Errorf("ports = %+v, want tcp 10.1.2.3:18089", ports)
	}
}
