// SPDX-License-Identifier: MIT
// Adapted from github.com/boxbotix/bbops, internal/host/runtime.go,
// commit 06dbc6c39a6f370afef8b1abb7400547fc50d0b8.
// Copyright (c) 2026 boxbotix

package host

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nats-io/nats-server/v2/server"
)

const (
	// natsUser is the one account of the embedded server; its password is
	// generated for each run.
	natsUser = "semtak"
	// natsReadyLimit bounds the embedded server's start, store recovery included.
	natsReadyLimit = 30 * time.Second
	// natsMaxPending is what SemEngine's docs/boot.md asks for: at the default
	// of 64 MiB the server drops a client that replays a large graph at boot.
	natsMaxPending = 512 << 20
)

// lockDataDir creates dir and takes its lock, which the kernel releases when
// the process ends. nats-server does not refuse a store that another server has
// open, and two on one store lose acknowledged writes.
func lockDataDir(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create the data directory: %w", err)
	}
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the data directory's lock: %w", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("data directory %s is in use by another semtak", dir)
		}
		return nil, fmt.Errorf("lock data directory %s: %w", dir, err)
	}
	return lock, nil
}

// startNATS starts the embedded server on a free loopback port and returns it
// with the password its one user needs.
func startNATS(storeDir string, logger *slog.Logger) (*server.Server, string, error) {
	password := rand.Text()
	srv, err := server.NewServer(&server.Options{
		ServerName: "semtak",
		Host:       "127.0.0.1",
		Port:       server.RANDOM_PORT,
		Username:   natsUser,
		Password:   password,
		NoSigs:     true,
		JetStream:  true,
		StoreDir:   storeDir,
		// Without this a power cut can lose acknowledged writes and leave the
		// graph wrong with no sign (SemEngine's docs/power-loss.md).
		SyncAlways: true,
		MaxPending: natsMaxPending,
	})
	if err != nil {
		return nil, "", fmt.Errorf("configure the embedded NATS server: %w", err)
	}
	srv.SetLoggerV2(natsLogger{logger}, false, false, false)
	srv.Start()
	if !srv.ReadyForConnections(natsReadyLimit) {
		srv.Shutdown()
		srv.WaitForShutdown()
		return nil, "", errors.New("the embedded NATS server did not become ready; the log has the cause")
	}
	return srv, password, nil
}

// stopNATS shuts the server down and waits for it until ctx ends.
func stopNATS(ctx context.Context, srv *server.Server) error {
	done := make(chan struct{})
	go func() {
		srv.Shutdown()
		srv.WaitForShutdown()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// natsLogger passes the embedded server's problems to the host's log; its
// notices, debug and trace lines are dropped.
type natsLogger struct{ log *slog.Logger }

func (l natsLogger) Warnf(format string, v ...any) {
	l.log.Warn("nats-server: " + fmt.Sprintf(format, v...))
}

func (l natsLogger) Errorf(format string, v ...any) {
	l.log.Error("nats-server: " + fmt.Sprintf(format, v...))
}

func (l natsLogger) Fatalf(format string, v ...any) { l.Errorf(format, v...) }

func (natsLogger) Noticef(string, ...any) {}
func (natsLogger) Debugf(string, ...any)  {}
func (natsLogger) Tracef(string, ...any)  {}
