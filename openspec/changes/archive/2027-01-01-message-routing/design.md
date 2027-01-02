# Design: message-routing

Drafted by claude (opus, medium) in the developer run, under the design skill. Every decision is open with a recommendation.

## Context

Read this session at `938a5e3`. No fact-only source was opened. bbops (permitted, MIT) was read at `06dbc6c39a6f370afef8b1abb7400547fc50d0b8`.

- `internal/takstream/takstream.go:62` `route func(from *Client, e cot.Event)`; `:97` sets it to discard, marked `shortcut:` for #11. `:284` calls it in the sender's read goroutine, so one client's events come in order and different clients' calls overlap. Control types reach it.
- `takstream.go:236` `converse` registers the client at `:239` and returns after the last `route` call and `writer.Wait()` at `:248`, whatever ended the connection. There is no join or leave call yet.
- `takstream.go:278` counts a bad event and logs the first per connection.
- `internal/takstream/client.go:43` `Send` keeps the slice, never waits for a client, and loses the oldest document when full.
- `internal/cot/detail.go:118` `Dests` matches `marti` and `dest` in the detail's own namespace. A `dest` with none of its four attributes comes back empty. `:96` `Contact` reads `callsign` and `endpoint`.
- `internal/cot/event.go:56` `Detail` is the raw element, and `:284` `Marshal` refuses over 65,536 bytes, which an event accepted on arrival can reach by being respelled.
- `docs/protocol/routing.md` and `cot-events.md`: the rules below marked *recorded*.
- bbops `internal/tak/share.go:387-402`: `contact` carries a callsign and no endpoint. `service.go` and `cot.go` name no `marti`, `dest` or chat type.

Measured with a throwaway Go 1.27.5 program: `<d>]]<m/>></d>` is accepted, and the same text with `<m/>` cut out, `<d>]]></d>`, is a syntax error. bbops reads with this decoder and closes its connection on a reader error (`cot-codec` design, Context). So a plain cut would let one client knock bbops off.

## Goals / Non-Goals

**Goals:** clients see each other and chat; one lock-protected table that #12 can add the latest positions to; no client able to delay another.
**Non-Goals:** as in `proposal.md`.

## Shape

`router` in `internal/takstream/router.go`: a mutex and `map[*Client]identity`, where identity is a callsign and a uid, both empty until learned. `join` and `leave` are called by `converse`; `route` parses, strips and writes the event before it takes the lock, then learns the identity, picks recipients and calls `Send` on each while holding it. Every client therefore sees events in one order, and #12 can record a position in the same step. `Send` does no I/O apart from one log line at a client's first loss.

`route` returns an error for an event that cannot be written; the read loop counts and logs it as the bad events it already counts.

Order, *recorded*: control types; then addressees; then `marti` removed; then delivery.

## Decisions

### D1. Learning who a connection is

- **A (recommended): the first event with a uid, a callsign and an endpoint sets both; later ones with the same uid update the callsign.** The type is not looked at, *recorded*. Events under another uid never change it, so a marker or a relayed report cannot rename the connection. Cost: one comparison more than B.
- **B: once per connection, *recorded* for TAK Server.** Relies on ATAK reconnecting when its callsign changes; for iTAK and WinTAK nothing is recorded, and a renamed user would be unreachable by the name others see.
- **C: accept a callsign without an endpoint.** Makes bbops addressable, but a marker with a callsign, or each of bbops's vehicles in turn, would claim the connection.
- **Adopter seam:** a client that never sends an endpoint gets broadcasts only. Chat sent to it comes back as failed.

### D2. One name, several connections

- **A (recommended): every connection whose callsign or uid matches, one copy each.** Recipients are found by walking the table, up to `max_connections` (default 500). Nothing needs restoring when one of them leaves. A phone that reconnects before its old connection is noticed is reached on the new one.
- **B: the latest to register, *recorded* for TAK Server.** Needs an index, and a rule for when the latest leaves. The earlier holder loses messages with no sign.
- **C: refuse a callsign in use.** A reconnecting phone would be locked out of its own name.
- Matching is exact, including case, *recorded*. The sender is not excluded if it is named, *recorded*.
- **Adopter seam:** key state by `*Client`. Neither callsign nor uid is unique or proven.

### D3. Directed, or for everyone

- **A (recommended): an event with any `dest` is directed.** Each `dest` counts by the first it has of callsign, publish, uid, mission, *recorded*; only callsign and uid can match. A `callsign` of `All Streaming` drops all callsign addressing, and the event is broadcast if no other `dest` is left, *recorded*. No `marti`, or one without `dest`, is a broadcast, *recorded*.
- **B: broadcast when no `dest` is usable, *recorded* for TAK Server,** which then limits it to the group named. Without groups, a message meant for a few would reach all.
- Risk of A: a client that puts an empty or group-only `dest` in everything it sends would be seen by nobody. None is recorded; #13 checks iTAK and WinTAK.
- **Adopter seam:** support for groups or missions starts here, and until then such events reach nobody.

### D4. Undeliverable chat

- **A (recommended): a directed event of type `b-t-f` that reached no connection goes back to its sender as `b-t-f-s`, without `marti`, otherwise unchanged.**
- **B: every type starting `b-t-f` except `b-t-f-s`, *recorded* for TAK Server.** ATAK sends delivery receipts by itself and would treat `b-t-f-s` as an incoming chat event (inferred). If it answers one with a receipt to the absent peer, that receipt fails too and returns another `b-t-f-s`, without end.
- **Adopter seam:** "reached" means queued for an open connection, not read.

### D5. Control types

- **A (recommended): a fixed list, compared without regard to case, *recorded*.** `t-x-c-t` is answered with the recorded pong. Consumed without effect: `t-x-c-t-r`, `t-x-takp-v`, `-q`, `-r`, `t-x-c-m`, `t-x-c-i-e`, `t-x-c-i-d`, `t-x-c-f`, `t-b`, `t-b-a`, `t-b-c`, `t-b-q`. Two more are dropped because only a server sends them: `t-x-g-c`, and everything starting `t-x-m-`. All are consumed before D1, so none sets an identity.
- **B: drop every `t-` type but the three ATAK draws.** Also stops control types nobody has recorded, but breaks any plugin that uses a `t-` type, silently.
- **Adopter seam:** #12 may want `t-x-c-i-e` and `-d`, which hide a client from replay. The geographic filter has no effect: a client that sets one still gets everything.

### D6. What changes before forwarding

- **A (recommended): cut every `marti` child of `detail` out of the raw text, and nothing else.** `Event.WithoutMarti` walks the detail with the decoder and matches names exactly as `Dests` does, so what was read as an address is what is removed. Insert one space at a removed element only if joining the retained text would form a literal `]]>` across the cut. Preserve all other bytes. This is judged on the combined result of repeated cuts, and the space goes at the last cut inside the sequence: `]<marti/>]<marti/>>` becomes `]] >`, and `]<marti/>x` becomes `]x`.
- **B: also add a `_flow-tags_` attribute, *recorded*.** ATAK removes it; its use is to stop loops between servers, and we connect to none.
- **C: replace `marti` by an empty one.** No text is joined, but every client would receive a trace of it, which no recorded server sends.
- **Adopter seam:** two SemTak servers bridged by a client that repeats events would loop. Add the tag with federation.

## Risks / Trade-offs

- One lock covers all fan-out. At tens of clients, with parsing and writing outside it, holding it is a walk and a few appends. Not measured at the default limit of 500 or above.
- Any admitted client can claim any callsign or uid and delete items from others' maps. TAK Server's default is the same.
- Generated tests: used. Routing is an order-dependent history, so random joins, reports, renames, broadcasts, directed events, pings, control types and leaves are compared with a model written from the spec, and the test fails unless each outcome is reached. A concurrent test checks order per sender. For `WithoutMarti`, the codec's existing fuzz target gains the law: the result has no addressees and keeps its other children, and it can be written and read again unless writing refuses it as over 65,536 bytes.

## Migration Plan

Nothing is deployed. Undo is a revert.

## Open Questions

None beyond D1 to D6, each with its recommended option above.
