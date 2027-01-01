# Proposal: host-boot
Approved-by: Coby (2027-01-01) sha256:c7121ee21c48
Judged-by: codex (gpt-6.3-astra, medium) sha256:c7121ee21c48

## Track

`design`: it adds the boot path, a durability setting and the first `host-runtime` Requirements. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Your configuration file always wins (D1).** SemTak runs on built-in settings, or on a file you name. SemEngine keeps its own stored copy, and by default it silently ignores an edited file unless you also raise a version number in it; I reproduced that. SemTak will use the file's settings on every start and keep only the deployment's identity from the stored copy. The cost: after an edit, SemEngine's service status page can say a restart is needed when it is not.
- **A power cut does not lose acknowledged data (D2).** The built-in message store forces every write to disk before confirming it. This is much slower: on a slow card, SemEngine estimates about eight graph updates a second stored, and about three stored and indexed. Passing messages between TAK clients does not touch that store, so chat and positions are not slowed. If you run your own message server instead, this setting is yours to make there.
- **The check command catches bad service settings too (D3).** It goes through the same preparation as a real start, without connecting to anything or writing to disk, so a misspelled setting is reported before you deploy.
- **The built-in store is private to one SemTak (D4).** Only programs on the same machine can reach it, and they need a password that changes on every start. A second SemTak started on the same data folder refuses to start; without that, two of them lost confirmed data in my test. SemTak builds for Linux and macOS only for now.
- **The status page is on this machine only, on port 8070 (D5).** bbops already uses 8080 to 8082 and 9090 on the same box. The metrics page is off by default, because SemEngine can only open it to the whole network.

## Why

#5: `cmd/semtak/main.go:12-19` prints a version and exits, so no later Milestone 1 component has a host to run in.

## What Changes

1. `semtak run` with `-config`, `-data-dir` and `-nats-url`; `semtak validate` with `-config`; `semtak version` unchanged.
2. `internal/host`: prepare, boot, wait and stop, in the order SemEngine's `docs/boot.md` gives.
3. A built-in configuration with no components.
4. `go.mod`: `semengine` at `v0.1.0-beta.3` and `nats-server/v2` at `v2.15.4` (Apache-2.0), both exact.
5. `README.md` and the status line in `AGENTS.md`: what runs now, the flags, and the power-loss setting with its reason.

## Scope & Non-Goals

- **Non-goals:** any component, stream, TAK listener or certificate of our own; flags for ports (the file sets them); a service unit or installer; Windows.
- SemEngine is not changed. The gap behind D1 is filed there as an issue.

## Definition of Done

- The issue's six points hold, shown by tests that boot the real host on free ports, with the built-in server and with an external one.
- `task verify` is green, mutation results are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
