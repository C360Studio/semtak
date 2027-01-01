# Design: host-boot

Drafted by claude (opus, medium) in the developer run, under the design skill. The owner rules; every decision is open with a recommendation.

## Context

Read this session. SemEngine paths are at `v0.1.0-beta.3` (released 2027-01-01, the newest tag); bbops paths at `06dbc6c39a6f370afef8b1abb7400547fc50d0b8`.

- `cmd/semtak/main.go:12-19` handles `version` and exits 2 otherwise. `go.mod` has no dependency. `openspec/specs/` is empty.
- SemEngine `docs/boot.md:26-36` gives eleven ordered steps; `runStack` (`internal/smoke/stack_integration_test.go:272`) is the tested reference.
- `docs/boot.md:109-118`: a file whose `version` equals the stored one loses, logged only at debug. `docs/boot.md:152`: run-only changes go into the effective copy before step 5.
- `docs/boot.md:77`: the NATS server needs `max_pending` of 512 MiB. `docs/power-loss.md:11`: the only power-loss promise is nats-server 2.15.4 or later with sync always. SemEngine's own `go.mod` pins 2.15.4.
- `composition/validate.go:21` judges the document and components, not service settings. `service/service_manager.go:154` (`ConfigureFromServices`) constructs the services.
- `service/service_configs.go:90`: metrics is on at 9090 unless disabled. `docs/boot.md:246`: it always binds every interface; the main listener takes `http_host`.
- `config/config.go:489`: the loader fills `nats.urls` with `localhost:4222` when the file has none, and an environment variable can set it (`config/config.go:601`).
- bbops `internal/host/runtime.go:1304` starts an embedded server on a random loopback port with no credentials or sync setting; `runtime.go:1222` stops in reverse; `internal/host/config.go:430` constructs services against a client that never connects. bbops listens on 8080, 8081, 8082 and 9090 (`configs/bbops.json:35,51,240,271`).

Measured with throwaway programs outside the repository, on the owner's Mac:

- beta.3 boots with no components and answers `/readyz` 200: 0.8 s on a new store, 0.09 s on a warm one, sync always on. It stops in under 0.1 s.
- A port edited in the file without a version change was ignored: the old port was bound, with no warning.
- With the file's settings applied over the stored identity, the new port was bound. `/services` then reported `restart_required: true`, and `/readyz` stayed 200.
- `composition.Validate` passed a port of 70000, an unknown key and an unknown service; `ConfigureFromServices` with an unconnected client refused all three.
- Two nats-servers on one store directory: 110 writes acknowledged, 80 present after both stopped. nats-server does not refuse the second.
- Every module linked into the binary is MIT, BSD or Apache-2.0. The binary is 33 MB.

## Goals / Non-Goals

**Goals:** a host the next issues add components to; the same preparation for `run` and `validate`; no silent configuration or data loss.
**Non-Goals:** our own components, streams or listeners; port flags; Windows; tuning for a large graph.

## Decisions

### D1. Where settings come from, and which copy wins

- **A (recommended): a SemEngine JSON file named by `-config`, else a built-in document; the file wins every boot.** After `config.Manager.Start`, the boot copy is the file's configuration with only the minted `platform.id` taken from the effective one. Also covers a new SemTak release whose built-in document changed. Cost: a false `restart_required` on `/services` after an edit; settings stored through SemEngine's own configuration API do not survive a restart.
- **B: SemEngine's rule** (the newer version wins). No extra line, but an operator's edit, or our own next release, is ignored without a word.
- **C: refuse to boot when the two differ at one version.** Nothing silent, but a field box stays down over a forgotten number.
- A, B and C share one limit: `Start` still validates the stored copy, so a stored value a later SemEngine refuses stops the boot until the file's version is raised.
- `-nats-url` is the only way to choose an external server. A file or environment that sets `nats.urls` is refused, naming the flag, because it would otherwise be ignored.
- **Adopter seam:** add a component's settings to the built-in document and they apply at the next start. Code that reads the manager's live configuration instead of the boot copy gets the stored one.

### D2. Power loss

- **A (recommended): sync always, embedded server, no switch.** A field box loses power routinely, and its deployment identity and graph exist nowhere else. Cost by SemEngine's estimate (`docs/power-loss.md:97`): at 20 ms a sync, about 8 changes a second stored and 3 indexed. Client fan-out never waits on the graph, so only the projection is slowed; the issue that adds it must coalesce positions to fit.
- **B: the default (sync within two minutes).** Fast, but a power cut can leave a graph that is wrong with no sign, and can replace the deployment's identity.
- **C: a flag.** Adds an unsafe setting nobody has asked for. Can be added later without a migration, as the setting applies over an existing store.
- **Adopter seam:** a stream created in memory or with asynchronous persistence is outside the promise.

### D3. What `validate` checks

- **A (recommended): the shared preparation step:** load, `Validate`, `composition.Validate`, then construct the services against a client that never connects. `run` calls the same function before it touches the disk. Cost: about 20 lines; a service constructor that opened a socket would break the promise, so a test runs it with the configured port in use.
- **B: `composition.Validate` only.** Shorter, but passes the three bad settings above.
- **Adopter seam:** register a component in the one registration function and both commands see it.

### D4. The embedded server's reach and its store

- **A (recommended): loopback, random port, a random password per boot, and an exclusive `flock` on `<data-dir>/lock`.** The password stops another local account reading positions; the lock prevents the measured loss, which a service unit plus one manual `semtak run` would cause. The kernel drops the lock when the process dies. Cost: about 20 lines, and no Windows build.
- **B: as bbops:** loopback and random port only. Less code; keeps both problems.
- **C: no listener, in-process connection.** Best isolation, but SemEngine's client has no option for it (`natsclient/options.go`).
- **Adopter seam:** to inspect the store with the `nats` tool, run an external server and use `-nats-url`. The data folder (default `.semtak`) is created with mode 0700.

### D5. Default listeners

- **A (recommended): health on `127.0.0.1:8070`, metrics off.** Clear of bbops and of the planned TAK ports in `README.md`.
- **B: SemEngine's defaults.** Collides with bbops on the same box and opens both pages to the network.
- **Adopter seam:** a remote probe needs `http_host` set in a file. `/readyz` is the health endpoint: 200 once every service runs, 503 while starting or stopping.

## Risks / Trade-offs

- Shutdown shares one 10-second budget across services, configuration manager, client and server, in that order. Past it, `run` names what did not stop and exits 1. A second signal ends the process at once.
- A password in `-nats-url` is visible in the process list. SemEngine logs only scheme, host and port; a test checks that a failed connection does not print it.
- beta.3 is a pre-release; an upgrade is its own change.
- Generated tests: not used. Boot and stop form one fixed sequence with no stated law; named cases cover each refusal and a failure at each boundary.
- Not measured: an SD card or eMMC, a real power cut, a long run.

## Migration Plan

None; nothing is deployed. Undo is a revert.

## Open Questions

None beyond D1 to D5, each with its recommended option above.
