# Design: tak-stream-listener

Drafted by claude (opus, medium) in the developer run, under the design skill. Every decision is open with a recommendation.

## Context

Read this session at `6aa6313`; SemEngine paths at `v0.1.0-beta.3`.

- `internal/host/config.go:194` `newRegistries` registers no component; `internal/host/default.json` names none. `config.go:92` `fillServiceDefaults` fills services a file leaves out, and nothing fills components.
- `config.go` `checkComposition` passes no platform, so a component needing one fails `validate` (the `shortcut:` there). This component uses no platform ID, and SemEngine accepts an empty one (`service/component_manager.go:195`, `:287`), so the shortcut stays as it is.
- `internal/cot/reader.go:34` `Next` cuts events and discards what precedes them, a login document included. It does not return while an event never ends, and returns `ErrTooLarge` with the stream still usable. `internal/cot/event.go:20`: nothing over 65,536 bytes can be written.
- `internal/ca/store.go:20-25`: `server.pem` holds the server key, its certificate and the issuing certificate; `ca.crt` holds root and issuing, no key. No exported function reads them. `internal/ca/command.go:75`: the default folder is `.semtak/ca`. `internal/ca/issue.go:106`: the server certificate is also valid as a client.
- SemEngine: a factory does no I/O (`component/registry.go:19`), so files and sockets belong in `Start`. `component.Lifecycle` (`component/lifecycle_type.go:27`) supplies start once, rollback and repeatable stop; continuing work needs its own run context, ended by `Stop` (`component/lifecycle.go:50-55`). One failed `Start` fails the boot (`service/component_manager_lifecycle.go:78`). Ports come from one function shared by factory and declarer (`component/registry.go:28`).
- `internal/host/host.go:23`: the whole shutdown has 10 s, and services stop first.
- `docs/protocol/stream.md`: ATAK reconnects 15 s after a drop, drops after 25 s without a complete message, and a healthy stationary one can be silent for 180 s. `docs/protocol/tls-and-pkcs12.md`: TLS 1.2 and 1.3; ATAK offers its library's default suites and sends only its own certificate.

Measured with a throwaway Go 1.27.5 server, using an authority from `semtak ca init`, and OpenSSL 3.6.3 as client:

- With Go's default suites and a 1.2 minimum: TLS 1.3 completes; over 1.2, 5 of OpenSSL's 27 default suites complete one at a time (ECDHE-RSA with AES-128-GCM, AES-256-GCM, ChaCha20, AES-128-CBC and AES-256-CBC). The other 22 are ECDSA, DHE, plain RSA or CBC with SHA-2, none of which Go offers here. The full default list completes.
- No certificate, a self-signed one and TLS 1.1 are each refused. Over 1.3 the client sees the refusal only on its first read, after its own handshake has succeeded.
- A `Write` blocked on a peer that stopped reading returned at once when the TCP connection under it was closed. `tls.Conn.Close` instead can wait 5 s to send its alert.

## Goals / Non-Goals

**Goals:** the connection layer #11 and #12 build on; no client able to delay another or the shutdown.
**Non-Goals:** as in `proposal.md`.

## Shape

One goroutine accepts. Each connection has one goroutine that does the handshake and then reads, and one that writes. The reader parses each event and calls `route(from *Client, e cot.Event)`, whose only version now discards. `Client` carries `User` (the common name) and `Send(doc []byte)`, which never blocks. #11 supplies `route`; no interface or hook is added before it has a caller.

## Decisions

### D1. Starting without an authority

- **A (recommended): on by default, and a missing authority fails the start**, naming the folder and `semtak ca init`. A file with no component of this kind gets the built-in one; `"enabled": false` turns it off. Cost: `semtak run` in an empty folder stops working, and the `host-runtime` boot scenario changes.
- **B: on by default, warn and run without it.** `/readyz` answers 200 on a server no client can reach.
- **C: only when a file asks.** Every deployment then needs a file, and one that forgets it fails silently, as in B.
- **Adopter seam:** a file that lists the component replaces the built-in entry whole; settings it leaves out keep the component's defaults. `validate` does not look for the authority.

### D2. Finding the authority

- **A (recommended): a `ca_dir` setting, default `.semtak/ca`,** relative to the working directory as `semtak ca -dir` is. Cost: someone who moves both folders says so twice; a miss is a start error that names the folder.
- **B: `ca` under `-data-dir`.** One setting, but that folder is unused with `-nats-url`, `validate` has no such flag, and the host would have to pass it around SemEngine's configuration.
- **Adopter seam:** certificates are read once, at start. `semtak ca server` needs a restart, as the README already says.

### D3. Who gets in

- **A (recommended): Go's verification against `ca.crt`, TLS 1.2 or later, Go's default suites; identity is the verified leaf's common name, blank refused.** Several connections may share a name. The server's own certificate also passes; only someone holding its key could use it.
- **B: also refuse a second connection for a name.** A phone that reconnects before its dead connection is noticed would lock itself out.
- **C: also require a record of the certificate** (#8's folders). Gives a kind of cancelling, but #8 is not merged and #7 settled that there is none.
- An ended server certificate is logged as a warning and does not stop the start: a field box can boot with a wrong clock, and refusing would make that an outage.
- **Adopter seam:** the event `uid` is the client's claim and is not checked against the certificate.

### D4. A client that stops reading

- **A (recommended, from the issue): keep it and drop its oldest queued event.** The queue is a channel of 1000 documents (`queue_events`); a full one loses its head under the client's lock. Documents are shared between queues, not copied. The first drop is logged, and the total when the connection ends.
- **B: disconnect it.** It would reconnect to a fresh picture once #12 exists, but the issue rules otherwise.
- **Adopter seam:** `Send` keeps the slice; do not change it afterwards. Chat and positions drop alike.

### D5. Limits

| Setting | Default | Allowed |
| --- | --- | --- |
| `host`, `port` | `0.0.0.0` (IPv4 only; `::` is both), 8089 | any address; 1 to 65535 |
| `max_connections` | 500, unfinished handshakes included | 1 or more |
| `max_event_bytes` | 65536 | 1024 to 65536 |
| `idle_timeout` | `5m` | above zero |
| `queue_events` | 1000 | 1 or more |

- **Idle counts complete events.** The read deadline is set before each `Next` and not extended by bytes. An oversized or unreadable event is complete, so it counts, is logged once per connection, and the connection stays. The alternative, disconnecting on a bad event, turns one bad plugin into a reconnect loop.
- **At the connection limit the newest is closed at once.** Leaving it unaccepted would hang the client for 20 s with nothing in the log. 500 leaves room for the dead connections that flapping radios leave until Go's default TCP keep-alive (about 150 s) or the idle limit ends them.
- A handshake gets 10 s, not configurable.

### D6. Shutdown

- **A (recommended): close the listener, end the run context, close each TCP connection, then wait for the goroutines within `Stop`'s context.** No TLS goodbye, so no 5 s wait. Queued events are lost.
- **B: drain queues first.** One client that stopped reading would use up the budget every part shares.

## Risks / Trade-offs

- Anyone who can reach the port can hold slots for 10 s at a time without a certificate, and enough of them keep new clients out; connected ones are unaffected. A separate limit would only move that line. A firewall is the answer for now.
- Running out of file descriptors fails `Accept`; it is retried after 1 s and logged, so the listener recovers by itself.
- Generated tests: the queue is an order-dependent history, so a property test compares random send and take sequences with a reference model (a slice cut to its last N). Handshakes and limits are named cases at each boundary.
- Not measured: a real TAK client (#13), EC certificates, hundreds of connections on small hardware.

## Migration Plan

Nothing is deployed. Undo is a revert, or `"enabled": false`.

## Open Questions

None beyond D1 to D6, each with its recommended option above.
