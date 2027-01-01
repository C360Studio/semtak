# Cursor on Target events

Tags and source keys are explained in [README.md](README.md).

## The `event` element

| Attribute | Required by ATAK | Content |
| --- | --- | --- |
| `version` | no, but always sent | `2.0` `[P: A]` |
| `uid` | yes | Identifies the thing described, not the sender, unless the event is a client's own position `[P: A]` |
| `type` | yes | Hyphen-separated type, for example `a-f-G-U-C` `[P: A]` |
| `how` | yes | How the position was obtained, for example `m-g`, `h-e`, `h-g-i-g-o` `[P: A]` |
| `time`, `start`, `stale` | yes | UTC, `YYYY-MM-DDThh:mm:ss.sssZ` as sent by ATAK and TAK Server `[P: A, T]` |
| `access`, `caveat`, `releasableTo` | no | Marking. ATAK sends `access="Undefined"` when nothing is set `[P: A]` |
| `qos`, `opex` | no | Carried when present `[P: A]` |

ATAK drops an event whose root is not `event`, that lacks an attribute marked required, whose three times do not parse, or that has no complete `point`. The connection stays up `[P: A]`.

ATAK also treats an event as invalid when `uid`, `type` or `how` is blank, latitude is outside ±90 or longitude outside ±180 `[P: A]`.

## The `point` element

A direct child of `event`. All five attributes are required by ATAK `[P: A]`:

| Attribute | Content |
| --- | --- |
| `lat`, `lon` | Degrees |
| `hae` | Height above ellipsoid, metres |
| `ce`, `le` | Circular and linear error, metres |

`9999999` in `hae`, `ce` or `le` means unknown `[P: A]`. The negotiation messages use `999999` (six nines) for `ce` and `le` `[P: A, T]`. A client whose user hides their location sends a zero point, so latitude 0, longitude 0 is a legal position report `[P: A]`.

## The `detail` element

`detail` is a direct child of `event` and may be missing; ATAK then behaves as if it were empty `[P: A]`. Its children are open-ended. A server must carry children it does not know unchanged `[I]`.

### `contact`

| Attribute | Content |
| --- | --- |
| `callsign` | The name other users see, and a key for directed delivery `[P: A, T]` |
| `endpoint` | `address:port:protocol`. ATAK builds it as its own IP, `4242`, `tcp`, and leaves it out when it has no IP. Its networking library replaces it with `*:-1:stcp` when sending to a server `[P: A]` |
| `phone`, `altphone`, `sipAddress`, `emailAddress`, `xmppUsername` | Optional, set by the user `[P: A]` |

- TAK Server treats an event as a client's position report when `uid`, `contact/@callsign` and `contact/@endpoint` are all present and non-empty. The event type is not considered `[P: T]`.
- On receipt from a server, ATAK overwrites any `endpoint` with `*:-1:stcp`, so the value a server forwards does not matter to ATAK `[P: A]`.
- The bbops client sends `contact` with `callsign` only, no `endpoint`, on the vehicle positions it exports `[P: B]`. Under TAK Server's rule these do not identify a client `[I]`.

### `__group`

| Attribute | Content |
| --- | --- |
| `name` | Team colour: White, Yellow, Orange, Magenta, Red, Maroon, Purple, `DarkBlue` (sent without a space), Blue, Cyan, Teal, Green, `DarkGreen`, Brown `[P: A]` |
| `role` | Team Member (the default), Team Lead, HQ, Sniper, Medic, Forward Observer, RTO, K9 `[P: A]` |
| `exrole`, `abbr`, `typeicon` | Optional custom role, its abbreviation, and `true` to draw the type's icon `[P: A]` |

This is the user's team colour. It is not an access-control group `[P: T]`.

### `takv`

`platform`, `version`, `device` and `os` describe the client software. ATAK sends it with its own position unless the user turns that off `[P: A]`.

### `marti`

Holds the addressees of a directed event: zero or more `dest` children. See [routing.md](routing.md) for the attributes and for its removal before forwarding.

### `_flow-tags_`

Added by TAK Server to record that it handled the event: one attribute named after the server, whose value is the time. TAK Server drops an event that already carries its own tag `[P: T]`. ATAK removes the element from every event it parses, because an echoed tag would make the server discard the event `[P: A]`.

## Types a server treats specially

| Type | Meaning | What TAK Server does |
| --- | --- | --- |
| `t-x-c-t` | Ping | Answers the sender with a pong; not forwarded `[P: T]` |
| `t-x-c-t-r` | Pong | Consumed; not forwarded `[P: T]` |
| `t-x-takp-v` | Server announces protobuf support | Sent by the server to its own client. TAK Server does not list it as a control type to consume if a client sends it `[P: A, T]` |
| `t-x-takp-q` | Client asks to switch | Handled by the connection; not forwarded `[P: T]` |
| `t-x-takp-r` | Server answers the request | As for `t-x-takp-v` `[P: A, T]` |
| `t-x-d-d` | Delete or disconnect | Sent by the server when a client leaves. Received from a client, it is not a control type and is routed like any event `[P: T]` |
| `t-x-c-m` | Client metrics (battery, memory, frame rate) | Recorded; not forwarded `[P: T]` |
| `t-x-c-i-e`, `t-x-c-i-d` | Turn "incognito" on, off | Flags the connection, whose position is then left out of replay; not forwarded `[P: T]` |
| `t-x-c-f` | Set a geographic filter | Applied to the connection; not forwarded `[P: T]` |
| `t-b`, `t-b-a`, `t-b-c`, `t-b-q` | Subscription management | `t-b` adds or changes, `t-b-q` is ignored, the others delete; none forwarded `[P: T]` |
| `t-x-g-c` | Group membership changed | Sent by the server only `[P: T]` |
| `t-x-m-…` | Data Sync mission notices | Out of scope for Milestone 1 `[P: T]` |
| `b-t-f` | Chat message | Routed; see below `[P: T]` |
| `b-t-f-d`, `b-t-f-r`, `b-t-f-p` | Chat delivered, read, pending | Routed like chat `[P: T]` |
| `b-t-f-s` | Chat could not be delivered | Sent by the server to the chat's sender `[P: T]` |

TAK Server compares control types without regard to case `[P: T]`.

ATAK puts no `t-…` type on the map except `t-x-d-d`, `t-k-d` and `t-s-v-e` `[P: A]`. Other parts of ATAK still act on some of the rest, so a control event forwarded from one client to another can do harm:

| Forwarded by mistake | Effect on the receiving ATAK |
| --- | --- |
| `t-x-takp-v` with version 1, within 60 s of connecting | It asks to switch, stops sending, and disconnects after 60 s without an answer. Other traffic does not prevent this `[P: A]` |
| `t-x-takp-r` with `status="true"`, while it is waiting for an answer | It switches to protobuf and can no longer read the server's XML `[P: A]` |
| `t-x-takp-q` | Discarded `[P: A]` |
| `t-x-c-t`, `t-x-c-t-r` | No action. Like any event, it resets the receive clock `[P: A]` |
| `t-x-g-c` | The user is notified that channels were updated, unless the event `uid` contains the receiver's own uid `[P: A]` |

The effect of the remaining control types was not traced. The three `t-x-takp-…` types concern one connection and must never be passed to another `[I]`.

### Ping and pong

- ATAK's ping: type `t-x-c-t`, `how` `m-g`, `uid` the client's own uid followed by `-ping`, zero point, stale 10 s after `time`, empty `detail` `[P: A]`.
- TAK Server's pong: type `t-x-c-t-r`, `uid` `takPong`, `how` `h-g-i-g-o`, zero point with `ce` and `le` `9999999`, stale 20 s after `time`, no `detail` `[P: T]`.
- ATAK recognises a pong by its type alone and discards it. The `uid` need not match `[P: A]`.

### Delete and disconnect

`t-x-d-d` carries `detail/link` with `uid` (the thing that is gone), `type` (its last type) and `relation`. ATAK ignores the event unless all three are non-empty `[P: A]`. TAK Server sends `relation="p-p"`, `how="h-g-i-g-o"`, a fresh random event `uid`, a zero point and a stale time 20 s ahead `[P: T]`.

ATAK's response, unless the user has turned it off: it marks the contact stale at once, then removes a stale team member after 5 minutes by default `[P: A]`. A `__forcedelete` child of `detail` makes ATAK remove the item immediately `[P: A]`.

### Chat

A chat message sent by ATAK `[P: A]`:

- `type` `b-t-f`, `how` `h-g-i-g-o`, stale one day after `time`, `point` the sender's position or zero.
- `uid` is `GeoChat.<sender uid>.<conversation id>.<message id>`. The event `uid` is therefore not the sender's.
- `detail/__chat` has `id` (conversation), `messageId`, `senderCallsign`, `chatroom`, `parent` and `groupOwner`, with a `chatgrp` child: `id`, `uid0` (the sender), `uid1` and so on (the recipients).
- `detail/link` has the sender's `uid` and `type`, with `relation="p-p"`.
- `detail/remarks` holds the text, with `source` `BAO.F.ATAK.<sender uid>`, `time`, and for a one-to-one chat `to`.
- `detail/__serverdestination` has `destinations`, the sender's address in the form `address:4242:tcp:<sender uid>`. TAK Server does not route by it `[P: T]`.
- The everyone room is named `All Chat Rooms`.

A receipt has `type` `b-t-f-d` or `b-t-f-r`, `how` `m-g`, **the message id as its event `uid`**, and `__chatreceipt` in place of `__chat`. ATAK sends the delivered receipt itself on receiving a message `[P: A]`.

`b-t-f-s` is the undelivered message with only its type changed, so the `uid` and text come back to the sender `[P: T]`. ATAK 5.5.1 has statuses for delivered, read and pending, and none for failed `[P: A]`. It would handle the notice as an ordinary incoming chat event `[I]`; what the user sees is not confirmed.
