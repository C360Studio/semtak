// Package host boots SemEngine, with an embedded or an external NATS server, in
// one process and stops it again.
package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"time"

	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semengine/metric"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/service"
	"github.com/c360studio/semengine/types"
	"github.com/nats-io/nats-server/v2/server"
)

// stopLimit bounds the whole shutdown, every part together.
const stopLimit = 10 * time.Second

// Options say what one run of the host uses.
type Options struct {
	ConfigPath string // empty: the built-in configuration
	DataDir    string // the embedded server's; unused with NATSURL
	NATSURL    string // empty: start an embedded server
	Logger     *slog.Logger
}

// Run boots the host, serves until ctx ends and stops what it started. A ctx
// that ends during the boot is a stop like any other, not a failure.
func Run(ctx context.Context, opts Options) error {
	h := &host{}
	err := h.start(ctx, opts)
	switch {
	case err == nil:
		opts.Logger.Info("semtak is running", "platform", h.platformID)
		<-ctx.Done()
		opts.Logger.Info("semtak is stopping")
	case ctx.Err() != nil:
		opts.Logger.Info("semtak was stopped while it started", "interrupted", err)
		err = nil
	}
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopLimit)
	defer cancel()
	return errors.Join(err, h.stop(stopCtx))
}

// part is one started thing and how to stop it.
type part struct {
	name string
	stop func(context.Context) error
}

type host struct {
	parts []part         // in start order
	nats  *server.Server // nil with an external server
	// platformID is the deployment's minted identity.
	platformID string
}

func (h *host) started(name string, stop func(context.Context) error) {
	h.parts = append(h.parts, part{name, stop})
}

// stop stops every part in reverse start order under one ctx, and names each
// that failed or did not stop in time.
func (h *host) stop(ctx context.Context) error {
	var failed []error
	for _, p := range slices.Backward(h.parts) {
		if err := p.stop(ctx); err != nil {
			failed = append(failed, fmt.Errorf("stop the %s: %w", p.name, err))
		}
	}
	return errors.Join(failed...)
}

// start boots in the order SemEngine's docs/boot.md gives; the numbers are its
// steps. After an error the caller still calls stop, for the parts that did start.
func (h *host) start(ctx context.Context, opts Options) error {
	cfg, err := loadConfig(opts.ConfigPath) // 1
	if err != nil {
		return err
	}
	metrics := metric.NewMetricsRegistry()
	client, err := h.connect(ctx, opts, metrics) // 2
	if err != nil {
		return err
	}
	manager, err := config.NewConfigManager(cfg.Clone(), client, opts.Logger) // 3
	if err != nil {
		return fmt.Errorf("create the configuration manager: %w", err)
	}
	h.started("configuration manager", manager.Stop)
	if err := manager.Start(ctx); err != nil {
		return fmt.Errorf("start the configuration manager: %w", err)
	}
	// 4. SemEngine would run on its stored copy unless the file's version was
	// raised, and say nothing. The file wins here: only the platform ID, minted
	// at the first boot, comes from the stored copy.
	boot := cfg.Clone()
	boot.Platform.ID = manager.GetConfig().Get().Platform.ID
	h.platformID = boot.Platform.ID

	if err := config.NewStreamsManager(client, opts.Logger).EnsureStreams(ctx, boot); err != nil { // 5
		return fmt.Errorf("create the streams: %w", err)
	}
	reg, err := newRegistries() // 6, 7
	if err != nil {
		return err
	}
	services := service.NewServiceManager(reg.services)
	if err := services.ConfigureFromServices(boot.Services, &service.Dependencies{ // 8
		NATSClient:        client,
		MetricsRegistry:   metrics,
		Logger:            opts.Logger,
		Platform:          types.PlatformMeta{Org: boot.Platform.Org, Platform: boot.Platform.ID},
		Manager:           manager,
		BootConfig:        boot,
		ComponentRegistry: reg.components,
		PayloadRegistry:   reg.payloads,
	}); err != nil {
		return fmt.Errorf("configure the services: %w", err)
	}
	h.started("services", services.StopAll) // before StartAll: a failed start may need it
	if err := services.StartAll(ctx); err != nil {
		return fmt.Errorf("start the services: %w", err)
	}
	return nil
}

// connect connects to the external server, or starts the embedded one and
// connects to that.
func (h *host) connect(ctx context.Context, opts Options, metrics *metric.MetricsRegistry) (*natsclient.Client, error) {
	url := opts.NATSURL
	clientOpts := []natsclient.ClientOption{natsclient.WithLogger(opts.Logger), natsclient.WithMetrics(metrics)}
	if url == "" {
		lock, err := lockDataDir(opts.DataDir)
		if err != nil {
			return nil, err
		}
		h.started("data directory lock", func(context.Context) error { return lock.Close() })
		srv, password, err := startNATS(filepath.Join(opts.DataDir, "nats"), opts.Logger)
		if err != nil {
			return nil, err
		}
		h.nats = srv
		h.started("embedded NATS server", func(ctx context.Context) error { return stopNATS(ctx, srv) })
		url = srv.ClientURL()
		clientOpts = append(clientOpts, natsclient.WithCredentials(natsUser, password))
	}
	client, err := natsclient.NewClient(url, clientOpts...)
	if err != nil {
		return nil, fmt.Errorf("create the NATS client: %w", err)
	}
	h.started("NATS client", client.Close)
	if err := client.Connect(ctx); err != nil {
		return nil, fmt.Errorf("connect to NATS: %w", err)
	}
	if err := client.WaitForConnection(ctx); err != nil {
		return nil, fmt.Errorf("wait for the NATS connection: %w", err)
	}
	return client, nil
}
