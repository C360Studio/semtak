# Routing

Tags and source keys are explained in [README.md](README.md). The behaviour below is TAK Server's unless another source is named. Access groups, missions and federation are left out, as they are outside Milestone 1.

## Order of work on a received event

Control types are consumed first. Other events are checked for the server's own flow tag, tagged, read for addressees, stripped of `marti`, and delivered `[P: T]`.

## Broadcast

An event with no usable addressee goes to every other connected client the sender's groups allow. It is not sent back on the connection it came from `[P: T]`. goatak does the same `[S: G]`.

## Directed delivery

Addressees are `detail/marti/dest` elements, one per addressee. ATAK writes `callsign` for a contact it knows through the server `[P: A]`. TAK Server reads these attributes `[P: T]`:

| `dest` attribute | Meaning |
| --- | --- |
| `callsign` | Deliver to the client with this callsign |
| `uid` | Deliver to the client with this uid |
| `publish` | An explicit network endpoint. Read, but matches nobody |
| `group` | Limit the event to an access group |
| `mission`, `mission-guid`, `path`, `after` | Data Sync missions |

- If one `dest` has several of these, only the first in the order `callsign`, `publish`, `uid`, `mission` is used `[P: T]`.
- If any `callsign` is `All Streaming`, callsign addressing is dropped for that event, so with no other addressee it is broadcast `[P: T]`.
- A client named more than once, by callsign, uid or both, receives one copy `[P: T]`.
- No rule was seen that stops a client addressing itself `[P: T]`.
- Addressees that cannot be found are skipped; the others still receive the event `[P: T]`.
- A directed event that reaches nobody is **not** broadcast `[P: T]`.
- An empty `marti` element means broadcast `[P: T]`.

## What changes before forwarding

| Change | Source |
| --- | --- |
| The whole `marti` element is removed, for broadcast and directed events alike | `[P: T]` |
| A `_flow-tags_` attribute for this server is added. The setting for this filter governs only the check on arrival | `[P: T]` |
| `contact/@endpoint` is forwarded as received | `[P: T]` |

Removing `marti` hides only that list of addressees. The rest of `detail` is forwarded unchanged, so a recipient may still learn who else was addressed: an ATAK group chat names the sender and every recipient by uid in `__chat/chatgrp` `[I]`. A server must not strip that, as it is part of the chat. ATAK does not need the flow tag and removes it `[P: A]`.

## The callsign table

- The server learns a connection's callsign and uid from **the first event on it that has `contact/@endpoint`**, whatever its type `[P: T]`. Until then the client cannot be addressed `[I]`.
- Delivery looks up the callsign exactly, including case `[P: T]`.
- Callsigns are not unique. The table keeps one connection per callsign, and the latest to register replaces the earlier, which can then be reached only by uid `[P: T]`. goatak instead delivers to every client with that callsign `[S: G]`.
- TAK Server reads the callsign once per connection `[P: T]`. That suffices because ATAK reconnects when its callsign changes `[P: A]`.
- The uid is what the client claims. TAK Server can check it against the client's certificate, which is off by default `[P: T]`.

## Undeliverable chat

When an event whose type starts with `b-t-f`, other than `b-t-f-s`, is directed and reaches **nobody**, TAK Server returns a copy to the sender with the type changed to `b-t-f-s` and everything else kept, apart from `marti` and the flow tag `[P: T]`.

- If at least one addressee was reached, no notice is sent `[P: T]`.
- The rule also covers delivery and read receipts, since their types start with `b-t-f` `[P: T]`.
- Any other undeliverable directed event is dropped silently `[P: T]`.
- TAK Server can instead store chat for clients that are offline. That is a separate, optional feature `[P: T]`.

See [cot-events.md](cot-events.md#chat) for what is known of ATAK's reaction.

## When a client connects

In this order, as soon as the connection is accepted and before the client has sent anything `[P: T]`:

1. The latest position report of every other connected client it may see, each sent as last received (original `uid` and times). Clients in incognito mode are left out.
2. The protobuf offer `t-x-takp-v`, on inputs that support it.

There is no greeting and no list of contacts. Replay is a setting: off in the configuration schema, on in the example configuration `[P: T]`.

Only a client's own position report is kept: the event must have `uid`, `callsign` and `endpoint`, and its `uid` must be the one the connection registered with. Markers, chat and other events are not replayed `[P: T]`.

## When a client disconnects

Every client that could see it is sent one `t-x-d-d` naming its uid and last type (fields in [cot-events.md](cot-events.md#delete-and-disconnect)). It is sent only if replay is on and the client had registered a callsign and a uid `[P: T]`.

**For SemTak:** a client that reconnects before the server notices the old connection is dead has two connections under one uid. A disconnect notice sent when the old one is closed would mark the live client stale until its next report, up to 180 s later `[I]`. No source was seen handling this.
