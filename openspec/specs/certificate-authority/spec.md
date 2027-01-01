# certificate-authority Specification

## Purpose
How SemTak creates and keeps the private certificate authority that TAK clients and the server prove themselves with: its files, certificate profile, root export and server certificate.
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

