# certificate-authority Specification

## Purpose
How SemTak creates and keeps the private certificate authority that TAK clients and the server prove themselves with: its files, certificate profile, root export and server certificate, and the client certificates it issues, lists and cancels.
## Requirements
### Requirement: Authority creation

`semtak ca init` SHALL create a root authority, an issuing authority signed by it, and a server certificate signed by the issuing authority, in a directory only its owner can enter, with key files only their owner can read. It SHALL refuse when the directory already exists, changing nothing.

#### Scenario: New authority

- **GIVEN** no authority directory
- **WHEN** `semtak ca init` runs
- **THEN** the server certificate verifies through the issuing authority to the root, the directory has mode 0700 and each key file 0600

#### Scenario: Existing authority

- **GIVEN** an authority directory
- **WHEN** `semtak ca init` runs on it again
- **THEN** it exits non-zero naming the directory, and every file in it is unchanged

### Requirement: Failed authority creation

If `semtak ca init` fails before publication it SHALL leave no new authority at the requested path. If the rename that publishes it succeeds but syncing the parent directory fails, it SHALL leave the complete authority in place, exit non-zero and tell the operator the path was created but persistence is unconfirmed. It SHALL NOT delete or replace that authority.

#### Scenario: Failure before publication

- **GIVEN** no authority directory and a step before the rename that fails
- **WHEN** `semtak ca init` runs
- **THEN** it exits non-zero and nothing exists at the requested path

#### Scenario: Parent sync fails after the rename

- **GIVEN** a parent directory that fails to sync
- **WHEN** `semtak ca init` runs, and then runs again
- **THEN** the first run exits non-zero saying the path was created but persistence is unconfirmed, the chain there is complete, and the second run is refused with every file unchanged

### Requirement: Certificate profile

Keys SHALL be 2048-bit RSA and signatures SHA-256. The root and the issuing authority SHALL last 3652 days from issue, and the server certificate at most 730 days; no certificate SHALL end after its issuer. Each certificate SHALL be valid from 24 hours before it is issued and carry a random serial number.

#### Scenario: Device clock behind

- **GIVEN** a certificate just issued
- **WHEN** a device whose clock is 23 hours behind verifies it
- **THEN** it is valid

#### Scenario: New authority's end dates

- **GIVEN** an authority just created
- **WHEN** its certificates are read
- **THEN** the root and the issuing authority end together 3652 days after creation, and the server certificate after 730 days

#### Scenario: Issuer ends first

- **GIVEN** an issuing authority with 100 days left
- **WHEN** it issues a server certificate
- **THEN** that certificate ends when the issuing authority does

#### Scenario: Issuer has ended

- **GIVEN** an issuing authority past its end date
- **WHEN** a certificate is requested from it
- **THEN** the request is refused, naming the end date

### Requirement: Issuer identification

Authorities SHALL have fixed display names and be told apart by certificate serial number. Each certificate SHALL carry the key identifier of its issuer.

#### Scenario: Two authorities with the same names

- **GIVEN** a trust store holding two separately created authorities
- **WHEN** a certificate from either is verified against it
- **THEN** it verifies

### Requirement: Certificate purposes

Authority certificates SHALL be usable only to sign certificates and revocation lists. The server certificate SHALL be usable for server and client authentication and SHALL NOT be usable as an authority.

#### Scenario: Server certificate used as an authority

- **GIVEN** a certificate signed with the server certificate's key
- **WHEN** it is verified against the authority
- **THEN** verification fails

### Requirement: Stated key profile

The help of `semtak ca init` SHALL state the key type, key size and lifetimes, giving the server certificate's as a maximum, and a successful run SHALL print each certificate's end date and each authority's serial number.

#### Scenario: Reading the help

- **GIVEN** the built binary
- **WHEN** the help of `semtak ca init` is requested
- **THEN** it names RSA, 2048 bits, 3652 days, and 730 days as a maximum

### Requirement: Root export

`semtak ca export-root` SHALL write the root certificate and key to a new file outside the authority directory, and SHALL refuse a destination inside it, however named, before writing. It SHALL remove the root key from the authority directory only after the copy's bytes are verified and the copy and its parent directory are synced. On any earlier failure the root key SHALL stay. An interrupted export SHALL leave at least one complete copy.

#### Scenario: Export

- **GIVEN** a new authority
- **WHEN** the root is exported
- **THEN** the file holds the root certificate and its key, the issuing key is the only authority key left in the directory, and the authority can still issue

#### Scenario: Destination inside the authority directory

- **GIVEN** an authority directory and a symlink elsewhere that points to it
- **WHEN** the root is exported to a path in the directory, in a folder below it, or through the symlink
- **THEN** each is refused, no file is created, and the root key is unchanged

#### Scenario: Destination cannot be synced

- **GIVEN** a destination whose parent directory fails to sync
- **WHEN** the root is exported to it
- **THEN** the command exits non-zero and the root key stays in the authority directory

#### Scenario: Root key cannot be removed

- **GIVEN** a verified and synced copy, and a root key file whose removal fails
- **WHEN** the export reaches the removal
- **THEN** the command exits non-zero naming both copies, and both are complete

#### Scenario: Root already exported

- **GIVEN** an authority whose root has been exported
- **WHEN** the root is exported again
- **THEN** the command exits non-zero and writes nothing

#### Scenario: Target exists

- **GIVEN** a file at the export path
- **WHEN** the root is exported to it
- **THEN** the command exits non-zero, and both the file and the root key are unchanged

### Requirement: Server certificate names

The server certificate SHALL carry each name and address given with `-host`, plus `localhost`, `127.0.0.1` and `::1`, as subject alternative names. `semtak ca server` SHALL replace the server key and certificate with new ones for the names given, in one step, without the root key; when it fails, the old ones SHALL stay. A value that is not a host name or an IP address SHALL be refused.

#### Scenario: Box changes address

- **GIVEN** an authority whose root has been exported
- **WHEN** `semtak ca server -host 10.1.2.3` runs
- **THEN** the new server certificate verifies for `10.1.2.3` against the unchanged authority certificates

#### Scenario: Server certificate has ended

- **GIVEN** an authority whose server certificate has ended and whose issuing authority has not
- **WHEN** `semtak ca server` runs
- **THEN** the new server certificate verifies against the unchanged authority certificates

#### Scenario: Replacement fails

- **GIVEN** an authority and a step up to or including the rename that fails
- **WHEN** `semtak ca server` runs
- **THEN** it exits non-zero and the old server key and certificate are unchanged

#### Scenario: Address with a port

- **GIVEN** an authority
- **WHEN** `semtak ca server -host 10.1.2.3:8089` runs
- **THEN** it exits non-zero naming the value, and the old server certificate is still in place

### Requirement: Replaceable signing key

Certificates SHALL be issued through the standard signer interface, so that the issuing key need not be readable by SemTak.

#### Scenario: Key held elsewhere

- **GIVEN** an issuing authority whose signer exposes only its public key and a sign operation
- **WHEN** a certificate is issued
- **THEN** it verifies against that authority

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

