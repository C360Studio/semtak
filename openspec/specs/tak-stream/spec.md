# tak-stream Specification

## Purpose
How SemTak admits TAK clients over mutual TLS, reads and queues their events, limits them, cuts off a cancelled one, and closes them all at shutdown.
## Requirements
### Requirement: Mutual TLS admission

The server SHALL listen for TAK clients with TLS 1.2 or later, on port 8089 by default, and SHALL admit only a client whose certificate verifies against the authority for client use and is recorded there as not cancelled. It SHALL take the certificate's common name as the client's identity. It SHALL refuse when it cannot read the record. A refusal SHALL be logged with its reason.

#### Scenario: Client with ATAK's cipher suites

- **GIVEN** a client with a certificate from the authority, sending only its own certificate and offering only TLS 1.2 suites ATAK offers
- **WHEN** it connects
- **THEN** the handshake completes and the client is known by its certificate's common name

#### Scenario: No certificate or a foreign one

- **GIVEN** a client with no certificate, and one whose certificate is from another authority with the same names
- **WHEN** each connects
- **THEN** both are refused and nothing they send is routed

#### Scenario: Cancelled certificate

- **GIVEN** a client whose certificate has been cancelled while the server runs
- **WHEN** it connects, with a new session or by resuming an earlier one
- **THEN** it is refused

#### Scenario: Certificate without a readable record

- **GIVEN** a certificate signed by the authority whose record is missing or cannot be read
- **WHEN** a client connects with it
- **THEN** it is refused and the log gives the reason

### Requirement: Cancellation of connected clients

The server SHALL start a check of every open connection's certificate every 10 seconds, or as soon as a longer one ends, without a restart, and SHALL close a connection whose certificate is cancelled. When it cannot tell, it SHALL keep the connection, log the fault and check again.

#### Scenario: Cancel while connected

- **GIVEN** two connected clients with different certificates
- **WHEN** one certificate is cancelled
- **THEN** the next check closes that client's connection, even if it has stopped reading, and the other stays connected

#### Scenario: Record unreadable while connected

- **GIVEN** a connected client whose record cannot be read
- **WHEN** the check runs
- **THEN** the client stays connected and the fault is logged

### Requirement: Event intake

The server SHALL read each client's events in order and hand each readable one to routing with the client's identity. An event that is over the size limit or cannot be read SHALL be dropped, and the connection SHALL stay open.

#### Scenario: Bad event between good ones

- **GIVEN** a connected client
- **WHEN** it sends a good event, an unreadable one, an oversized one and another good one
- **THEN** routing receives the two good events in order and the client is still connected

### Requirement: Slow client isolation

Each client SHALL have a bounded queue of outgoing events, and queueing SHALL NOT wait for any client. When a client's queue is full, its oldest queued event SHALL be dropped and the newest kept, and the loss SHALL be logged.

#### Scenario: One client stops reading

- **GIVEN** two connected clients, one of which has stopped reading
- **WHEN** more events are sent to both than a queue holds
- **THEN** the reading client receives every event, and the other keeps only its newest queued events

### Requirement: Connection limits

The server SHALL limit the number of connections, the size of an event, the time without a complete event and the number of queued events, each configurable, and SHALL refuse a setting outside its range by name. The size limit SHALL NOT exceed 65,536 bytes. A connection over the limit SHALL be closed at once without affecting the others.

#### Scenario: Bytes without a complete event

- **GIVEN** a connected client that keeps sending parts of an event that never ends
- **WHEN** the idle limit passes
- **THEN** it is disconnected

#### Scenario: Connection limit reached

- **GIVEN** as many connections as the limit allows
- **WHEN** another client connects, and again after one has left
- **THEN** the first attempt is closed and the second is admitted

### Requirement: Listener shutdown

Stopping SHALL close the listener and every connection, including one whose client has stopped reading and one that has not finished its handshake, within the time the host allows.

#### Scenario: Stop with a stuck client

- **GIVEN** a client that has stopped reading with a write in progress, and a connection with no handshake
- **WHEN** the server stops
- **THEN** both are closed, and the port can be used at once

