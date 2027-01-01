## ADDED Requirements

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

## MODIFIED Requirements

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
