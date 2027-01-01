# The client stream

Tags and source keys are explained in [README.md](README.md). The stream is TLS on port 8089 by convention `[S: O, F, W1, W3]`.

## XML framing

There is no length prefix and no delimiter byte. Events follow one another, and the receiver cuts the stream immediately after each literal `</event>` `[P: A, T]`.

**What a server must send**

- An XML declaration, a newline, then the event; nothing after `</event>`, so that the next byte starts the next declaration. ATAK's protocol description requires this of senders `[P: A]`.
- ATAK passes its XML parser everything since the previous `</event>`. Whitespace before an event without a declaration is accepted, and whitespace before a declaration makes the document invalid `[P: A, M]`. So a stray newline between events loses the next event if it has a declaration `[I]`.
- A declaration is not needed for ATAK to parse an event `[P: A, M]`.
- The end tag must be exactly `</event>`. ATAK does not see `</event >` or a self-closed `<event …/>` as the end of an event `[P: A]`.
- **An event must fit in 65,536 bytes.** That is ATAK's whole receive buffer for a stream, including any bytes before the event. When the buffer fills without an end tag, ATAK throws away the older half and continues, and the event is lost `[P: A]`.

**What a server must accept**

- Events split across reads at any byte, including inside the end tag, and several events in one read `[P: A, T]`.
- A missing declaration, and whitespace before or after an event. TAK Server finds the start by searching for `<event`, and discards anything before it `[P: T]`.
- An authentication document ahead of the first event: root `auth`, child `cot` with `username`, `password` and `uid`. ATAK sends it first, and only if the connection is set up with a user name and password. It ends in `</auth>`, with no trailing newline `[P: A]`. TAK Server skips it on inputs that do not use it `[P: T]`. It holds a password.
- TAK Server's own limit is 8,388,608 characters per event; a longer one is dropped and the connection is kept `[P: T]`.

A literal `</event>` inside a comment or CDATA section would be cut by these receivers `[I]`.

## Protocol negotiation

The stream starts as XML in both directions. It changes to protobuf only if the server offers, and the client asks, and the server agrees `[P: A, T]`:

1. The server sends `t-x-takp-v` with `detail/TakControl/TakProtocolSupport`, `version="1"`. At most once per connection.
2. The client sends `t-x-takp-q` with `detail/TakControl/TakRequest`, `version="1"`, and then sends no more XML until it is answered.
3. The server replies `t-x-takp-r` with `detail/TakControl/TakResponse`, `status` `true` or `false`.
4. On `true`, both sides switch. On `false`, both stay with XML.

**A server that never offers stays on XML.** ATAK must not ask unless it has seen an offer `[P: A]`. It waits 60 s after connecting, then settles on XML for that connection, sending and receiving XML normally meanwhile `[P: A]`. A client that has asked and hears nothing for 60 s disconnects `[P: A]`.

**For SemTak:** the XML-only Milestone 1 server sends no `t-x-takp-v`, and needs no negotiation code. The offer, request and answer each belong to one connection: if a client sends any of the three, the server must discard it and not forward it. A forwarded offer makes another ATAK ask to switch, and as nothing answers, it disconnects after 60 s `[I]`.

TAK Server adds a `TakServerVersionInfo` element with `serverVersion` and `apiVersion` to its offer `[P: T]`.

After the switch each message is the byte `0xBF`, the payload length as an unsigned protobuf varint, then the payload `[P: A]`. The protobuf messages are not recorded here; they belong to the Tier 2 work.

pytak's documentation warns that protobuf may not work reliably with all versions of iTAK `[S: Y]`.

## Timing in ATAK

All `[P: A]`:

| Event | Time |
| --- | --- |
| Connection attempt given up | 20 s, user-settable |
| First ping, after no complete message has arrived | 15 s |
| Ping repeated while still nothing arrives | every 4.5 s |
| Connection dropped, after no complete message has arrived | 25 s |
| Wait before reconnecting after any failure or drop | 15 s, fixed |
| Wait before repeating a failed name lookup | 30 s |

- The clock counts **messages received from the server**, not messages sent. Any complete event resets it, even one ATAK then fails to parse. Part of an event does not.
- The user can turn this monitoring off. It is on by default.
- ATAK reconnects all its streams when the user changes their callsign, and reports its position promptly after each connection.

**For SemTak:**

- Every ping must be answered within about 10 s, or ATAK disconnects `[I]`.
- ATAK does not ping while other traffic reaches it, so the absence of pings does not mean the client is gone `[I]`.
- With default settings a stationary ATAK reports its position to a server every 180 s, and a moving one every 2 to 20 s `[P: A]`. On a busy stream a healthy stationary client can therefore be silent for 180 s. A server that closes idle connections must wait longer than that `[I]`. goatak waits 5 minutes `[S: G]`.

A position report goes stale at twice its reporting interval plus 15 s: 375 s for a stationary client `[P: A]`.

goatak pings its clients every 15 s `[S: G]`; no source showed TAK Server doing so.
