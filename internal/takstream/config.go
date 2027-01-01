package takstream

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"time"

	"github.com/c360studio/semengine/component"

	"github.com/c360studio/semtak/internal/cot"
)

type settings struct {
	Host           string `json:"host"`
	Port           int    `json:"port"`
	CADir          string `json:"ca_dir"`
	MaxConnections int    `json:"max_connections"` // unfinished handshakes included
	MaxEventBytes  int    `json:"max_event_bytes"`
	IdleTimeout    string `json:"idle_timeout"` // without a complete event
	QueueEvents    int    `json:"queue_events"` // waiting for one client

	idle time.Duration
}

// parseSettings decodes a component configuration over the defaults. It does no
// I/O, so the authority is not looked for.
func parseSettings(raw json.RawMessage) (settings, error) {
	s := settings{
		Host:           "0.0.0.0",
		Port:           8089,
		CADir:          filepath.Join(".semtak", "ca"), // where semtak ca puts it
		MaxConnections: 500,
		MaxEventBytes:  cot.MaxEventBytes,
		IdleTimeout:    "5m", // a healthy stationary ATAK can be silent for 3m
		QueueEvents:    1000,
	}
	if err := component.DecodeConfig(raw, &s); err != nil {
		return s, err
	}
	var errs []error
	refuse := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if _, err := netip.ParseAddr(s.Host); err != nil {
		refuse("host %q is not an IP address", s.Host)
	}
	if s.Port < 1 || s.Port > 65535 {
		refuse("port %d is not between 1 and 65535", s.Port)
	}
	if s.CADir == "" {
		refuse("ca_dir is empty")
	}
	if s.MaxConnections < 1 {
		refuse("max_connections %d is not 1 or more", s.MaxConnections)
	}
	if s.MaxEventBytes < 1024 || s.MaxEventBytes > cot.MaxEventBytes { // ATAK loses a longer one
		refuse("max_event_bytes %d is not between 1024 and %d", s.MaxEventBytes, cot.MaxEventBytes)
	}
	var err error
	if s.idle, err = time.ParseDuration(s.IdleTimeout); err != nil || s.idle <= 0 {
		refuse("idle_timeout %q is not a duration above zero, such as 5m", s.IdleTimeout)
	}
	if s.QueueEvents < 1 {
		refuse("queue_events %d is not 1 or more", s.QueueEvents)
	}
	return s, errors.Join(errs...)
}

// declarePorts is the one derivation of the ports, for the offline check and
// the component alike.
func declarePorts(raw json.RawMessage, _ string) (component.PortConfig, error) {
	s, err := parseSettings(raw)
	if err != nil {
		return component.PortConfig{}, err
	}
	return component.PortConfig{Inputs: []component.PortDefinition{{
		Name:        "tak_clients",
		Description: "TAK clients over mutual TLS",
		External:    true,
		Config:      component.NetworkPort{Protocol: "tcp", Host: s.Host, Port: s.Port},
	}}}, nil
}
