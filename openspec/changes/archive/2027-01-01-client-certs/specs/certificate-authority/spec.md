## ADDED Requirements

### Requirement: Client certificate issue

`semtak user add <name>` SHALL issue a certificate signed by the issuing authority whose common name is the user name, usable for client authentication only, lasting at most 730 days and never longer than its issuer. It SHALL print where the files are and when the certificate ends. It SHALL refuse a name that already exists, ignoring case.

#### Scenario: New user

- **GIVEN** an authority with no user `alice`
- **WHEN** `semtak user add alice` runs
- **THEN** a certificate with common name `alice` verifies for client authentication against the authority, and does not verify for server authentication

#### Scenario: Name exists

- **GIVEN** a user `alice`
- **WHEN** `semtak user add alice` or `semtak user add Alice` runs
- **THEN** it exits non-zero and every file is unchanged

#### Scenario: Two names added at once

- **GIVEN** an authority on any disk, with no user `alice` in any spelling
- **WHEN** `semtak user add Alice` and `semtak user add alice` run at the same time
- **THEN** exactly one succeeds, and its user is complete

### Requirement: Client certificate storage

Each certificate SHALL be kept with its files in a new directory only the owner can enter, in files only the owner can read, and published in one step. When a command fails before that step completes, it SHALL add no user and no certificate. If only the directory sync after it fails, the certificate SHALL stay, and the command SHALL exit non-zero and say that it exists but may not survive a power cut.

#### Scenario: Failure before publication

- **GIVEN** a step up to or including the rename that fails
- **WHEN** `semtak user add alice` runs
- **THEN** it exits non-zero and there is no user `alice`

#### Scenario: Directory sync fails after publication

- **GIVEN** a user directory that fails to sync
- **WHEN** `semtak user add alice` runs
- **THEN** it exits non-zero saying the certificate exists and may not survive a power cut, and the files are complete

### Requirement: Client certificate renewal

`semtak user renew <name>` SHALL issue a further certificate to an existing user, with a new key, and SHALL leave the user's earlier certificates unchanged. It SHALL refuse a name that does not exist as spelled.

#### Scenario: Certificate about to end

- **GIVEN** a user `alice` with a certificate
- **WHEN** `semtak user renew alice` runs
- **THEN** `alice` has a second certificate with another serial, and the files of the first are unchanged

#### Scenario: Unknown user

- **GIVEN** no user `bob`
- **WHEN** `semtak user renew bob` runs
- **THEN** it exits non-zero and there is no user `bob`

#### Scenario: Other capitals

- **GIVEN** a user `Alice`
- **WHEN** `semtak user renew alice` or `semtak user cancel alice` runs
- **THEN** each exits non-zero and every file is unchanged, also on a disk that ignores case

#### Scenario: All certificates cancelled

- **GIVEN** a user `alice` whose every certificate is cancelled
- **WHEN** `semtak user renew alice` runs
- **THEN** `alice` has a new certificate that may be used, and the others stay cancelled

### Requirement: Client certificate cancellation

`semtak user cancel <name>` SHALL cancel every certificate of that user, or with `-serial` only the one named, permanently. Each certificate SHALL change in one step that needs no readable certificate. It SHALL report success only once the change is synced to disk, SHALL name each certificate it could not cancel and exit non-zero, and SHALL finish the work when run again. An unknown user or serial SHALL be refused, changing nothing; the name SHALL match as spelled.

#### Scenario: Lost phone

- **GIVEN** a user `alice` with two certificates
- **WHEN** `semtak user cancel alice` runs
- **THEN** both are cancelled and no other user's certificate is

#### Scenario: One of two devices

- **GIVEN** a user `alice` with two certificates
- **WHEN** `semtak user cancel alice -serial` runs with the serial of one
- **THEN** that one is cancelled and the other may still be used

#### Scenario: Cancel interrupted

- **GIVEN** a user `alice` with two certificates, and a cancel that failed after the first
- **WHEN** `semtak user cancel alice` runs again
- **THEN** both are cancelled and it exits zero

#### Scenario: Sync fails

- **GIVEN** a certificate directory that fails to sync
- **WHEN** `semtak user cancel alice` runs
- **THEN** it exits non-zero saying the cancel is in force but a power cut may undo it

### Requirement: Client certificate check

The authority SHALL tell a caller whether a client certificate is recorded and usable, cancelled, or cannot be judged, reading the record on every call. A certificate whose record is missing, unreadable or different SHALL be reported as one that cannot be judged, never as usable. A cancellation SHALL win over any other record of the same certificate.

#### Scenario: Cancelled while the server runs

- **GIVEN** a running process that was told a certificate is usable
- **WHEN** another process cancels it and the first asks again
- **THEN** it is told the certificate is cancelled

#### Scenario: Record missing or damaged

- **GIVEN** a certificate signed by the authority whose record is missing or damaged
- **WHEN** a caller asks about it
- **THEN** it is told the certificate cannot be judged, with the reason

### Requirement: User names

A user name SHALL be 1 to 64 ASCII letters, digits, dots, hyphens and underscores, starting with a letter or digit. Any other name SHALL be refused, saying what is allowed.

#### Scenario: Name that is a path

- **GIVEN** an authority
- **WHEN** `semtak user add ../alice` runs
- **THEN** it exits non-zero naming the value and writes nothing

### Requirement: TAK client files

Unless `-pem` is given, `semtak user add` and `semtak user renew` SHALL write two PKCS#12 files with the password `atakatak`: an identity, `client-<name>.p12`, holding the client certificate and its key and no other certificate, and a trust store, `truststore.p12`, holding exactly the root and issuing certificates and no key. Both SHALL use the legacy algorithms recorded in `docs/protocol/tls-and-pkcs12.md`. The command SHALL say that the password does not protect the identity's private key.

#### Scenario: Files read back

- **GIVEN** the two files written for `alice`
- **WHEN** each is decoded with the password
- **THEN** the identity gives one certificate and its matching key, and that certificate verifies using only the certificates in the trust store

#### Scenario: User named after the trust store

- **GIVEN** an authority
- **WHEN** `semtak user add truststore` runs
- **THEN** `client-truststore.p12` decodes as the identity and `truststore.p12` as the trust store

### Requirement: PEM client files

With `-pem`, `semtak user add` and `semtak user renew` SHALL write the client certificate, its key and the two authority certificates as three PEM files only the owner can read, and no PKCS#12 file.

#### Scenario: Client using PEM files

- **GIVEN** the three files written for `bbops`
- **WHEN** a Go client loads them and connects to a server that uses the authority's server certificate and requires a client certificate from the authority
- **THEN** the handshake completes and the server sees the common name `bbops`

### Requirement: User list

`semtak user list` SHALL print each certificate issued to a user with the user name, serial number and end date, by descending start date within a user and then by descending serial number, and mark those that are cancelled or have ended. A record it cannot read SHALL be named, with a non-zero exit, and SHALL NOT hide the others.

#### Scenario: Renewed user

- **GIVEN** a user with an ended certificate and a renewed one
- **WHEN** `semtak user list` runs
- **THEN** both are shown with their serials and end dates, and only the first is marked as ended

#### Scenario: Equal start dates

- **GIVEN** a user with two certificates issued within the same second
- **WHEN** `semtak user list` runs
- **THEN** the one with the numerically higher serial is shown first

#### Scenario: Cancelled certificate

- **GIVEN** a user with a cancelled certificate and a usable one
- **WHEN** `semtak user list` runs
- **THEN** both are shown, and only the first is marked as cancelled

#### Scenario: Damaged record

- **GIVEN** two users, one with a damaged certificate file
- **WHEN** `semtak user list` runs
- **THEN** the other user is shown, the damaged file is named, and the exit code is non-zero
