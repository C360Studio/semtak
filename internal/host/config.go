// SPDX-License-Identifier: MIT
// Adapted from github.com/boxbotix/bbops, internal/host/config.go,
// commit 06dbc6c39a6f370afef8b1abb7400547fc50d0b8.
// Copyright (c) 2026 boxbotix

package host

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/composition"
	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/metric"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/payloadregistry"
	"github.com/c360studio/semengine/service"

	"github.com/c360studio/semtak/internal/takstream"
)

// defaultConfig is the configuration used when no file is named. Its HTTP port
// is clear of bbops (8080 to 8082, 9090), which runs on the same box, and
// metrics is off because its listener always binds every interface.
//
//go:embed default.json
var defaultConfig []byte

// Validate judges the configuration at path, or the built-in one when path is
// empty, exactly as Run does before it boots. It opens no socket and writes no
// file.
func Validate(path string) error {
	_, err := loadConfig(path)
	return err
}

// loadConfig reads and validates a configuration offline.
func loadConfig(path string) (*config.Config, error) {
	raw := defaultConfig
	if path != "" {
		var err error
		if raw, err = os.ReadFile(path); err != nil {
			return nil, fmt.Errorf("read configuration: %w", err)
		}
	}
	if err := refuseEnvironment(); err != nil {
		return nil, err
	}
	cfg, err := config.NewLoader().LoadFromBytes(raw)
	if err != nil {
		return nil, err
	}
	if err := refuseNATSURLs(raw); err != nil {
		return nil, err
	}
	if err := fillDefaults(cfg); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}
	if err := checkComposition(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// refuseEnvironment refuses the variables SemEngine's loader puts over the
// file's settings. One that changed the platform ID would give the deployment
// another identity for as long as it was set. SemEngine itself refuses the
// credential variables.
func refuseEnvironment() error {
	for _, name := range []string{"SEMENGINE_PLATFORM_ID", "SEMENGINE_PLATFORM_TYPE", "SEMENGINE_PLATFORM_REGION"} {
		if os.Getenv(name) != "" {
			return fmt.Errorf("%s is set: unset it, and set the platform in the configuration file", name)
		}
	}
	if os.Getenv("SEMENGINE_NATS_URLS") != "" {
		return errors.New("SEMENGINE_NATS_URLS is set: name an external server with -nats-url instead")
	}
	return nil
}

// fillDefaults gives cfg the built-in document's service settings where it leaves
// them out, and the built-in components it does not name. SemEngine's own service
// defaults open the HTTP and the metrics listener on every interface, on ports
// bbops uses.
func fillDefaults(cfg *config.Config) error {
	var builtIn config.Config
	if err := json.Unmarshal(defaultConfig, &builtIn); err != nil {
		return fmt.Errorf("parse the built-in configuration: %w", err)
	}
	for name, def := range builtIn.Components {
		named := false // under any instance name, and also when it is disabled
		for _, given := range cfg.Components {
			named = named || given.Name == def.Name
		}
		if named {
			continue
		}
		if given, taken := cfg.Components[name]; taken {
			return fmt.Errorf("component %s: its name is %q, not %q: correct the name, or give the entry another key", name, given.Name, def.Name)
		}
		if cfg.Components == nil {
			cfg.Components = config.ComponentConfigs{}
		}
		cfg.Components[name] = def
	}
	for name, def := range builtIn.Services {
		given, ok := cfg.Services[name]
		if !ok {
			cfg.Services[name] = def // never a nil map: the loader lists heartbeat
			continue
		}
		if len(def.Config) == 0 {
			continue
		}
		var settings, defaults map[string]json.RawMessage
		if err := json.Unmarshal(def.Config, &defaults); err != nil {
			return fmt.Errorf("parse the built-in %s config: %w", name, err)
		}
		if len(given.Config) > 0 {
			if err := json.Unmarshal(given.Config, &settings); err != nil {
				return fmt.Errorf("service %s config: %w", name, err)
			}
		}
		maps.Copy(defaults, settings)
		filled, err := json.Marshal(defaults)
		if err != nil {
			return fmt.Errorf("service %s config: %w", name, err)
		}
		given.Config = filled
		cfg.Services[name] = given
	}
	return nil
}

// refuseNATSURLs refuses server URLs set in the document, which
// the host would otherwise ignore without a word. It reads the document because
// the loader fills in a default URL that looks the same as a written one.
func refuseNATSURLs(raw []byte) error {
	var doc struct {
		NATS struct {
			URLs json.RawMessage `json:"urls"`
		} `json:"nats"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse configuration: %w", err)
	}
	if len(doc.NATS.URLs) > 0 {
		return errors.New("the configuration sets nats.urls: name an external server with -nats-url instead")
	}
	return nil
}

// checkComposition judges the components, then the service settings, which
// composition.Validate does not read: it constructs the services over a NATS
// client that is never connected.
func checkComposition(cfg *config.Config) error {
	reg, err := newRegistries()
	if err != nil {
		return err
	}
	result, err := composition.Validate(reg.components, cfg)
	if err != nil {
		return fmt.Errorf("validate composition: %w", err)
	}
	var findings []error
	for _, f := range result.Errors {
		findings = append(findings, fmt.Errorf("component %s: %s", f.Component, f.Message))
	}
	if err := errors.Join(findings...); err != nil {
		return err
	}

	logger := slog.New(slog.DiscardHandler)
	client, err := natsclient.NewClient("nats://127.0.0.1:4222", natsclient.WithLogger(logger))
	if err != nil {
		return fmt.Errorf("offline NATS client: %w", err)
	}
	// A clone, because the manager owns the configuration it is given.
	manager, err := config.NewConfigManager(cfg.Clone(), client, logger)
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	// shortcut: no Platform is given, as SemEngine refuses one before the manager has started, so a component that needs one fails here; upgrade when the first such component is registered
	return service.NewServiceManager(reg.services).ConfigureFromServices(cfg.Services, &service.Dependencies{
		NATSClient:        client,
		MetricsRegistry:   metric.NewMetricsRegistry(),
		Logger:            logger,
		Manager:           manager,
		BootConfig:        cfg,
		ComponentRegistry: reg.components,
		PayloadRegistry:   reg.payloads,
	})
}

type registries struct {
	components *component.Registry
	payloads   *payloadregistry.Registry
	services   *service.Registry
}

// newRegistries registers everything a configuration can name. Run and Validate
// both use it, so a component registered here is known to both.
func newRegistries() (registries, error) {
	reg := registries{
		components: component.NewRegistry(),
		payloads:   payloadregistry.New(),
		services:   service.NewServiceRegistry(),
	}
	if err := takstream.Register(reg.components); err != nil {
		return reg, fmt.Errorf("register components: %w", err)
	}
	if err := message.RegisterPayloads(reg.payloads); err != nil {
		return reg, fmt.Errorf("register payloads: %w", err)
	}
	if err := service.RegisterAll(reg.services); err != nil {
		return reg, fmt.Errorf("register services: %w", err)
	}
	return reg, nil
}
