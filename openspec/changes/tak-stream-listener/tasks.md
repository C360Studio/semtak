# Tasks: tak-stream-listener

Touches no path `scripts/gate-files.sh` matches.

## 1. Approval

- [ ] 1.1 Hold: OPEN-Q proposal awaits owner approval

## 2. Implementation

- [ ] 2.1 Merge `main` once PR #20 has landed (premise: `ca.CheckClient` and `ca.ErrCancelled` are only proposed there, `client-certs/design.md` D7). Accept: both exist with that signature and meaning; if not, stop and hand off.
- [ ] 2.2 `internal/ca`: load the server pair and the authority pool (premise: `internal/ca/store.go:20-25`; nothing exported reads them). Accept: a folder from `create` loads; a missing folder or file, and a `ca.crt` with no certificate, are errors naming the path.
- [ ] 2.3 `internal/takstream` settings, registration and ports from one function, per D5 (premise: SemEngine `component/registry.go:28`). Accept: each value just outside its range, an unknown key and a bad duration are refused by name; each boundary value is accepted; construction reads no file and opens no socket.
- [ ] 2.4 Listener and handshake, D3 (premise: `docs/protocol/tls-and-pkcs12.md` *TLS on the stream*). Accept: over real TLS, a client sending only its leaf completes with TLS 1.3 and with each of the five measured 1.2 suites alone, and its common name is the identity; no certificate, another authority's with the same names, an ended one, one signed by the authority but not recorded, the server's own, a cancelled one, one whose record cannot be read, and TLS 1.1 are refused and reach no routing; a cancelled certificate is refused on a resumed session too, in a test that first shows the session does resume; a peer that never starts a handshake is closed at the limit.
- [ ] 2.5 Read loop (premise: `internal/cot/reader.go:34`). Accept: events reach routing in order with the sender's identity; an unreadable and an oversized event are dropped and the next one is delivered; on a fake clock, trickled bytes of an unfinished event do not extend the idle limit and a complete event does.
- [ ] 2.6 Write queue, D4. Accept: a property test against a reference model; with explicit synchronisation and no sleep, a client that stops reading loses its oldest events while another receives every one; `-race` clean.
- [ ] 2.7 Connection limit and shutdown, D5 and D6 (premise: `internal/host/host.go:23`). Accept: the connection over the limit is closed and one is admitted after another leaves; `Stop` with an idle client, a blocked write and an unfinished handshake returns nil with every connection closed and the port free; `Stop` with an ended context still closes them all.
- [ ] 2.8 Checking open connections, D7 (premise: PR #20 D7). Accept: on a fake clock, a connection cancelled after its handshake is closed by the next pass, also while its write is blocked, and the user's other, uncancelled connection stays; an unreadable record keeps the connection, is logged once, and a cancel found after it clears closes it; over real TLS, #8's cancel command run against a live listener cuts the client off and its next attempt is refused; `Stop` ends the checking goroutine.
- [ ] 2.9 `internal/host`: register, built-in entry, and fill when a file has none (premise: `internal/host/config.go:92`, `:194`). Accept: a booted host completes a mutual TLS connection; without an authority the start fails naming the folder and `semtak ca init`; a file entry and `"enabled": false` are kept; `validate` passes with the component on, no authority and its port in use. Existing boot tests turn the listener off in their files (`internal/host/host_test.go:38`, `cmd/semtak/main_test.go:70`; #20 may change the second).
- [ ] 2.10 `README.md` *Status*, *Run it* and the `AGENTS.md` status line (premise: `README.md:9` says no TAK protocol is implemented; `AGENTS.md:9` says no client can connect). Accept: both say what works, that ATAK reconnects in a loop until #11, how soon a cancel takes effect, that user records move with the authority, and the settings; `task ateam:doctor` green.
- [ ] 2.11 `task verify` green on a clean tree; `ateam mutate` results and an `openssl s_client` run against the built binary recorded on the pull request.

## 3. Close

- [ ] 3.1 After the approving review record, archive this change in a document-only commit with its specs synced, and hand off `holding`.
