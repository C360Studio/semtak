# Tasks: host-boot

## 1. Approval

- [ ] 1.1 Hold: OPEN-Q proposal awaits owner approval

## 2. Implementation

- [ ] 2.1 Pin `semengine v0.1.0-beta.3` and `nats-server/v2 v2.15.4` in `go.mod` (premise: `go.mod` has no dependency). Accept: `go mod tidy` leaves no diff, and every linked module's licence is MIT, BSD, Apache-2.0 or ISC.
- [ ] 2.2 `internal/host` preparation: built-in document, `-config` file, the refusal of `nats.urls`, and the offline service check (premise: SemEngine `composition/validate.go:21` does not judge service settings). Accept: a bad port, an unknown key, an unknown service and a set `nats.urls` are each refused by name; validation passes with the configured port in use and creates no data folder.
- [ ] 2.3 Embedded server: loopback, random port and password, sync always, 512 MiB pending, and the data folder lock (premise: bbops `internal/host/runtime.go:1304`; an adapted file carries the SPDX header `PROVENANCE.md` § 4 asks for). Accept: the server's own report shows sync always; a client without the password is refused; a second host on the folder is refused while the first keeps serving.
- [ ] 2.4 Boot and stop in `docs/boot.md:26-36` order with the D1 boot copy. Accept: an edited file with an unchanged version takes effect, the platform ID survives a restart, and a failed boot stops what it started.
- [ ] 2.5 `cmd/semtak`: `run`, `validate`, `version`, signals and exit codes (premise: `cmd/semtak/main.go:12-19`). Accept: the built binary reaches ready and exits 0 on `SIGINT` and on `SIGTERM`; an unknown command or flag exits 2.
- [ ] 2.6 Integration tests on free ports, embedded and with `-nats-url` against a server the test owns (premise: `Taskfile.yml` `test` runs `go test -race ./...`, so no build tag). Accept: the external case leaves that server running and creates no data folder; a failed connection prints no password.
- [ ] 2.7 `README.md` status and usage, including the power-loss setting and its reason, and the `AGENTS.md` status line (premise: `AGENTS.md:9` says the binary only prints its version). Accept: `task ateam:doctor` green.
- [ ] 2.8 File the D1 gap against `C360Studio/semengine` with mechanism, file and line, and our workaround. Accept: the issue link is on the pull request.
- [ ] 2.9 `task verify` green on a clean tree; `ateam mutate` results recorded on the pull request.

## 3. Close

- [ ] 3.1 After the approving review record, archive this change in a document-only commit with its spec synced, and hand off `holding`.
