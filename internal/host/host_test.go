package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/semengine/natsclient"
	"github.com/nats-io/nats-server/v2/server"
)

// bootLimit is how long a test waits for a host to become ready or to end.
const bootLimit = 30 * time.Second

// freePort returns a port that nothing listens on. SemEngine cannot be asked
// for a free port, so the configuration has to name one.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// writeConfig writes a configuration whose health page is on port, with no TAK
// listener.
func writeConfig(t *testing.T, port int) string {
	t.Helper()
	return writeFile(t, fmt.Sprintf(`{"version": "1.0.0", "platform": {"org": "test", "id": "box"}, "services": {
		"service-manager": {"enabled": true, "config": {"http_host": "127.0.0.1", "http_port": %d}},
		"metrics": {"enabled": false}},
		"components": {"tak-stream": {"type": "gateway", "name": "tak-stream", "enabled": false}}}`, port))
}

func writeFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "semtak.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// ready reports whether the host on port answers /readyz with 200.
func ready(port int) bool {
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/readyz", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// boot starts a host and stops it when the test ends, if the test did not.
func boot(t *testing.T, opts Options) *host {
	t.Helper()
	opts.Logger = slog.New(slog.DiscardHandler)
	h := &host{}
	t.Cleanup(func() { halt(t, h) })
	if err := h.start(t.Context(), opts); err != nil {
		t.Fatalf("start: %v", err)
	}
	return h
}

func halt(t *testing.T, h *host) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), bootLimit)
	defer cancel()
	if err := h.stop(ctx); err != nil {
		t.Errorf("stop: %v", err)
	}
	h.parts = nil
}

// spec: host-runtime / Single-binary host boot
// spec: host-runtime / Readiness endpoint
// spec: host-runtime / Ordered shutdown
func TestRunServesUntilItsContextEnds(t *testing.T) {
	port, dataDir := freePort(t), filepath.Join(t.TempDir(), "data")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		ended <- Run(ctx, Options{ConfigPath: writeConfig(t, port), DataDir: dataDir, Logger: slog.New(slog.DiscardHandler)})
	}()
	for deadline := time.Now().Add(bootLimit); !ready(port); time.Sleep(10 * time.Millisecond) {
		select {
		case err := <-ended:
			t.Fatalf("Run ended before it was ready: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the host did not become ready")
		}
	}
	if _, err := os.Stat(filepath.Join(dataDir, "nats", "jetstream")); err != nil {
		t.Errorf("JetStream store: %v", err)
	}
	cancel()
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("Run = %v, want nil", err)
		}
	case <-time.After(bootLimit):
		t.Fatal("Run did not end")
	}
	if ready(port) {
		t.Error("the host still answers after Run returned")
	}
}

// spec: host-runtime / Ordered shutdown
func TestRunStoppedDuringBootIsNotAFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := Run(ctx, Options{ConfigPath: writeConfig(t, freePort(t)), DataDir: t.TempDir(), Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Errorf("Run = %v, want nil", err)
	}
}

// spec: host-runtime / Single-binary host boot
func TestFailedBootReleasesEverything(t *testing.T) {
	// The garbage collector closes a lock file nobody stopped, which would hide the leak.
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	dataDir := t.TempDir()
	opts := Options{
		ConfigPath: writeConfig(t, taken.Addr().(*net.TCPAddr).Port),
		DataDir:    dataDir,
		Logger:     slog.New(slog.DiscardHandler),
	}
	if err := Run(t.Context(), opts); err == nil || !strings.Contains(err.Error(), "address already in use") {
		t.Fatalf("Run on a taken port = %v, want address already in use", err)
	}
	port := freePort(t)
	boot(t, Options{ConfigPath: writeConfig(t, port), DataDir: dataDir})
	if !ready(port) {
		t.Error("the next start on the same data directory is not ready")
	}
}

// spec: host-runtime / Embedded store durability and isolation
func TestEmbeddedStoreIsDurableAndPrivate(t *testing.T) {
	dataDir, port := t.TempDir(), freePort(t)
	h := boot(t, Options{ConfigPath: writeConfig(t, port), DataDir: dataDir})

	if !h.nats.JetStreamConfig().SyncAlways {
		t.Error("the server does not sync every write")
	}
	if vars, err := h.nats.Varz(nil); err != nil || vars.MaxPending != 536870912 { // SemEngine's docs/boot.md, step 2
		t.Errorf("max_pending = %+v, %v, want 512 MiB", vars, err)
	}
	if host := h.nats.Addr().(*net.TCPAddr).IP; !host.IsLoopback() {
		t.Errorf("the server listens on %v, want loopback", host)
	}
	client, err := natsclient.NewClient(h.nats.ClientURL(), natsclient.WithLogger(slog.New(slog.DiscardHandler)))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(t.Context())
	if err := client.Connect(t.Context()); err == nil || !strings.Contains(err.Error(), "Authorization") {
		t.Errorf("connect without a password = %v, want an authorization error", err)
	}

	second := Options{ConfigPath: writeConfig(t, freePort(t)), DataDir: dataDir, Logger: slog.New(slog.DiscardHandler)}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second) // ends a second host that did start
	defer cancel()
	if err := Run(ctx, second); err == nil || !strings.Contains(err.Error(), dataDir+" is in use") {
		t.Errorf("second host = %v, want the data directory named as in use", err)
	}
	if !ready(port) {
		t.Error("the first host is no longer ready")
	}
}

// spec: host-runtime / External NATS server
func TestExternalServerIsUsedAndLeftRunning(t *testing.T) {
	srv, err := server.NewServer(&server.Options{Host: "127.0.0.1", Port: server.RANDOM_PORT, NoLog: true, NoSigs: true,
		JetStream: true, StoreDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	srv.Start()
	defer srv.Shutdown()
	if !srv.ReadyForConnections(bootLimit) {
		t.Fatal("the external server is not ready")
	}
	dataDir, port := filepath.Join(t.TempDir(), "data"), freePort(t)
	h := boot(t, Options{ConfigPath: writeConfig(t, port), DataDir: dataDir, NATSURL: srv.ClientURL()})
	if !ready(port) {
		t.Error("the host is not ready")
	}
	if srv.NumClients() == 0 {
		t.Error("the host is not connected to the external server")
	}
	halt(t, h)
	if _, err := os.Stat(dataDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("data directory: %v, want it absent", err)
	}
	if !srv.Running() {
		t.Error("the host stopped the external server")
	}
}

// spec: host-runtime / Configuration file precedence
func TestEditedFileWinsAndPlatformIDStays(t *testing.T) {
	dataDir, before, after := t.TempDir(), freePort(t), freePort(t)
	h := boot(t, Options{ConfigPath: writeConfig(t, before), DataDir: dataDir})
	id := h.platformID
	if !strings.HasPrefix(id, "box-") {
		t.Errorf("platform ID = %q, want the declared ID with a suffix", id)
	}
	halt(t, h)

	h = boot(t, Options{ConfigPath: writeConfig(t, after), DataDir: dataDir}) // the version is unchanged
	if !ready(after) {
		t.Error("the edited port is not in effect")
	}
	if got := h.platformID; got != id {
		t.Errorf("platform ID = %q after a restart, want %q", got, id)
	}
}

// spec: host-runtime / Ordered shutdown
func TestStopRunsInReverseAndNamesWhatHangs(t *testing.T) {
	var order []string
	h := &host{}
	for _, name := range []string{"server", "client", "services"} {
		h.started(name, func(ctx context.Context) error {
			order = append(order, name)
			if name == "client" {
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		})
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	err := h.stop(ctx)
	if want := "stop the client: context deadline exceeded"; err == nil || err.Error() != want {
		t.Errorf("stop = %v, want %q", err, want)
	}
	if want := []string{"services", "client", "server"}; !slices.Equal(order, want) {
		t.Errorf("stop order = %v, want %v", order, want)
	}
}

// spec: host-runtime / Ordered shutdown
func TestStopNATSWaitsForTheServer(t *testing.T) {
	srv, _, err := startNATS(t.TempDir(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if err := stopNATS(t.Context(), srv); err != nil {
		t.Errorf("stopNATS = %v, want nil", err)
	}
	if srv.Running() {
		t.Error("the server still runs")
	}
}
