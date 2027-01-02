# message-routing Specification

## Purpose
How SemTak passes events between connected TAK clients: who receives a broadcast or an addressed event, how a client becomes addressable, what is removed before forwarding, what happens to chat that reaches nobody, and which types are consumed.
## Requirements
### Requirement: Broadcast

An event without addressees SHALL be sent to every other connected client and not to the connection it came from. An event has no addressees when it has no `marti` element, or one without `dest`. Delivery SHALL NOT wait for any client, for NATS or for the graph, and the events of one sender SHALL reach each recipient in the order they were sent.

#### Scenario: Position report

- **GIVEN** three connected clients
- **WHEN** one sends its position
- **THEN** the other two each receive it once and the sender does not

### Requirement: Client identity

The server SHALL take a connection's uid and callsign from the first event on it that has a uid, a `contact` callsign and a `contact` endpoint, none of them empty, whatever its type. A later such event with the same uid SHALL update the callsign, and one with another uid SHALL change nothing. The identity SHALL be forgotten when the connection ends.

#### Scenario: Callsign changed while connected

- **GIVEN** a client that has reported its position as `ALPHA`
- **WHEN** it reports the same uid as `BRAVO`
- **THEN** an event addressed to `BRAVO` reaches it and one addressed to `ALPHA` does not

#### Scenario: Marker with a callsign

- **GIVEN** a client that has reported its position as `ALPHA`
- **WHEN** it sends a marker with another uid and the callsign `HOUSE`, with or without an endpoint
- **THEN** it is still reached as `ALPHA` and not as `HOUSE`

#### Scenario: Addressee has left

- **GIVEN** a client that reported its position and then disconnected
- **WHEN** another client addresses an event to its callsign or uid
- **THEN** the event reaches nobody

### Requirement: Directed delivery

An event with any `dest` SHALL be sent only to the connections it names, one copy to each, and SHALL NOT be broadcast when it names nobody who is connected. Every connection with a named callsign or uid SHALL receive the event, the sender's own included. Both SHALL be compared exactly.

#### Scenario: Addressed by callsign and uid

- **GIVEN** three other clients with known callsigns
- **WHEN** an event names the first by callsign and by uid, and the second by uid
- **THEN** the first two receive one copy each and the third receives none

#### Scenario: Two clients with one callsign

- **GIVEN** two clients that both report the callsign `ALPHA`
- **WHEN** an event is addressed to `ALPHA`
- **THEN** both receive it

### Requirement: Addressee forms

A `dest` SHALL count by the first it has of `callsign`, `publish`, `uid` and `mission`, and only a callsign or a uid can name a connection. When any `callsign` is `All Streaming`, callsign addressing SHALL be ignored for that event, and the event SHALL be broadcast if no other `dest` is left.

#### Scenario: Unsupported addressee

- **GIVEN** three connected clients
- **WHEN** one sends an event whose only `dest` names a mission, a group or a network endpoint
- **THEN** nobody receives it

#### Scenario: All Streaming

- **GIVEN** three connected clients
- **WHEN** one sends an event addressed to `All Streaming` and to another callsign
- **THEN** both others receive it

### Requirement: Forwarded content

Every `marti` element directly inside `detail` SHALL be removed before an event is sent to anyone. The rest of the detail SHALL be sent byte for byte, except that one space SHALL stand at a removed `marti` if joining the text around it would form `]]>`, and only then. An event that cannot be written within the codec's size limit SHALL be dropped and counted as a bad event, and the sender SHALL stay connected.

#### Scenario: Group chat

- **GIVEN** a chat event addressed to two clients
- **WHEN** it is forwarded
- **THEN** neither copy has a `marti` element and both keep the chat's own list of members

#### Scenario: Text around the address list

- **GIVEN** an event whose detail has `]]` before its `marti` and `>` after it
- **WHEN** it is forwarded
- **THEN** the recipient can read it, with one space where the `marti` was

#### Scenario: Harmless text around the address list

- **GIVEN** an event whose detail is `<detail>]<marti/>x</detail>`
- **WHEN** it is forwarded
- **THEN** its detail is `<detail>]x</detail>`

### Requirement: Undeliverable chat

When a directed event of type `b-t-f` reaches no connection, the server SHALL return it to its sender with the type `b-t-f-s`, without `marti` and otherwise unchanged. It SHALL send no notice when at least one connection was reached, nor for any other type.

#### Scenario: Nobody reached

- **GIVEN** a client that sends chat to a callsign nobody has
- **WHEN** it is routed
- **THEN** the sender alone receives it back as `b-t-f-s` with the same uid and text

#### Scenario: One of two reached

- **GIVEN** chat addressed to one connected client and one absent one
- **WHEN** it is routed
- **THEN** the connected client receives it and the sender receives nothing

#### Scenario: Undeliverable receipt

- **GIVEN** a delivery receipt addressed to a client that has left
- **WHEN** it is routed
- **THEN** nobody receives anything

### Requirement: Control types

The server SHALL consume control types before any other rule, comparing them without regard to case, and SHALL forward none of them. It SHALL answer `t-x-c-t` to its sender only, with type `t-x-c-t-r`, uid `takPong` and a stale time 20 seconds ahead. It SHALL drop `t-x-c-t-r`, `t-x-takp-v`, `t-x-takp-q`, `t-x-takp-r`, `t-x-c-m`, `t-x-c-i-e`, `t-x-c-i-d`, `t-x-c-f`, `t-b`, `t-b-a`, `t-b-c`, `t-b-q`, `t-x-g-c` and every type starting `t-x-m-`. Any other type SHALL be routed.

#### Scenario: Ping

- **GIVEN** two connected clients
- **WHEN** one sends a ping
- **THEN** it receives one pong and the other receives nothing

#### Scenario: Protocol offer from a client

- **GIVEN** two connected clients
- **WHEN** one sends `t-x-takp-v`, `t-x-takp-q` or `t-x-takp-r`, addressed or not
- **THEN** nobody receives anything

#### Scenario: Delete

- **GIVEN** two connected clients
- **WHEN** one sends `t-x-d-d`
- **THEN** the other receives it

