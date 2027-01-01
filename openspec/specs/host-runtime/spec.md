# host-runtime Specification

## Purpose
How one SemTak process starts, runs, checks its configuration and stops: SemEngine over an embedded or an external NATS server, with the TAK listener on by default.
## Requirements
### Requirement: Single-binary host boot

`semtak run` SHALL start an embedded NATS server with JetStream in the data directory, connect to it, and boot SemEngine in the order its boot guide gives, with no other process required. A boot step that fails SHALL stop everything started before it and exit non-zero, naming the step.

#### Scenario: Boot with the built-in configuration

- **GIVEN** a certificate authority in its default directory, an empty data directory and no configuration file
- **WHEN** `semtak run` starts
- **THEN** the host reports ready, listens for TAK clients, and the JetStream store is under the data directory

#### Scenario: A boot step fails

- **GIVEN** a configuration whose HTTP port is already in use
- **WHEN** `semtak run` starts
- **THEN** it exits non-zero naming the failure, and the data directory can be used by the next start at once

### Requirement: External NATS server

With `-nats-url`, `semtak run` SHALL use that server, start no embedded server and create no data directory. Configured NATS URLs from a file or the environment SHALL be refused, naming the flag. A password in the URL SHALL NOT appear in output.

#### Scenario: Run against an external server

- **GIVEN** a running NATS server with JetStream
- **WHEN** `semtak run -nats-url` names it, becomes ready and is stopped
- **THEN** no data directory was created and the external server is still running

#### Scenario: NATS URLs set in the file

- **GIVEN** a configuration file that sets `nats.urls`
- **WHEN** `semtak run` or `semtak validate` reads it
- **THEN** it is refused with an error naming `-nats-url`

### Requirement: Embedded store durability and isolation

The embedded NATS server SHALL force each write to disk before acknowledging it, accept only loopback connections that carry a password generated for that run, and be the only user of its data directory.

#### Scenario: Write durability

- **GIVEN** a host running with the embedded server
- **WHEN** the server's JetStream configuration is read
- **THEN** it reports that every write is synced

#### Scenario: Connection without the password

- **GIVEN** a host running with the embedded server
- **WHEN** a local client connects without the run's password
- **THEN** the server refuses it

#### Scenario: Second host on one data directory

- **GIVEN** a host running on a data directory
- **WHEN** a second `semtak run` starts on the same directory
- **THEN** the second exits non-zero naming the directory, and the first stays ready

### Requirement: Readiness endpoint

The host SHALL answer `/readyz` with 200 once every service has started and is healthy, and SHALL NOT answer 200 before that or after shutdown begins. By default it SHALL listen on loopback only.

#### Scenario: Ready after boot

- **GIVEN** a host that is starting
- **WHEN** boot completes
- **THEN** `/readyz` answers 200

### Requirement: Ordered shutdown

On `SIGINT` or `SIGTERM` the host SHALL stop its services, configuration manager, NATS client and embedded server in that order within one fixed time limit, and exit 0. When the limit passes first, it SHALL exit non-zero naming what did not stop.

#### Scenario: Signal after ready

- **GIVEN** a ready host
- **WHEN** it receives `SIGINT` or `SIGTERM`
- **THEN** it exits 0 within the limit and no longer listens

#### Scenario: Shutdown exceeds the limit

- **GIVEN** a part that does not stop
- **WHEN** the limit passes
- **THEN** the host exits non-zero naming that part

### Requirement: Configuration file precedence

The host SHALL run on the settings of the named configuration file, or of the built-in document when none is named, on every start, whatever copy SemEngine has stored. The deployment's platform ID SHALL stay the one minted at its first start.

#### Scenario: Edited file with an unchanged version

- **GIVEN** a deployment that has run once
- **WHEN** a setting in the file changes, its version does not, and the host restarts
- **THEN** the new setting is in effect and the platform ID is unchanged

### Requirement: Offline validation

`semtak validate` SHALL judge the configuration as `semtak run` does before it boots, including service settings, without opening a socket or writing to disk. It SHALL NOT check that the certificate authority exists. It SHALL exit 0 when the configuration is valid and non-zero naming the fault when it is not.

#### Scenario: Valid configuration beside a running host

- **GIVEN** a host running on a configuration
- **WHEN** `semtak validate` reads the same configuration
- **THEN** it exits 0

#### Scenario: Misspelled service setting

- **GIVEN** a configuration with an unknown key in a service's settings
- **WHEN** `semtak validate` reads it
- **THEN** it exits non-zero naming the key

### Requirement: TAK listener by default

Listening for TAK clients SHALL be part of the built-in configuration, and of a configuration file that names no such component; a file SHALL be able to turn it off. A missing certificate authority SHALL fail the start, naming its directory and the command that creates one.

#### Scenario: No certificate authority

- **GIVEN** no certificate authority and a configuration that does not turn the TAK listener off
- **WHEN** `semtak run` starts
- **THEN** it exits non-zero naming the directory and `semtak ca init`

#### Scenario: Listener turned off

- **GIVEN** no certificate authority and a configuration file that disables the TAK listener
- **WHEN** `semtak run` starts
- **THEN** the host reports ready and does not listen for TAK clients

