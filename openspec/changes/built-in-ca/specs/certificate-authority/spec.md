# Delta for certificate-authority

## ADDED Requirements

### Requirement: Authority creation

`semtak ca init` SHALL create a root authority, an issuing authority signed by it, and a server certificate signed by the issuing authority, in a directory only its owner can enter, with key files only their owner can read. It SHALL refuse when the directory already exists, changing nothing. A run that fails SHALL leave no authority at that path.

#### Scenario: New authority

- **GIVEN** no authority directory
- **WHEN** `semtak ca init` runs
- **THEN** the server certificate verifies through the issuing authority to the root, the directory has mode 0700 and each key file 0600

#### Scenario: Existing authority

- **GIVEN** an authority directory
- **WHEN** `semtak ca init` runs on it again
- **THEN** it exits non-zero naming the directory, and every file in it is unchanged

### Requirement: Certificate profile

Keys SHALL be 2048-bit RSA and signatures SHA-256. The root and the issuing authority SHALL last 3652 days from issue, and the server certificate 730 days, but no certificate SHALL end after its issuer. Each certificate SHALL be valid from 24 hours before it is issued and carry a random serial number.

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

### Requirement: Certificate purposes

Authority certificates SHALL be usable only to sign certificates and revocation lists. The server certificate SHALL be usable for server and client authentication and SHALL NOT be usable as an authority.

#### Scenario: Server certificate used as an authority

- **GIVEN** a certificate signed with the server certificate's key
- **WHEN** it is verified against the authority
- **THEN** verification fails

### Requirement: Stated key profile

The help of `semtak ca init` SHALL state the key type, key size and lifetimes, and a successful run SHALL print the date each certificate ends.

#### Scenario: Reading the help

- **GIVEN** the built binary
- **WHEN** the help of `semtak ca init` is requested
- **THEN** it names RSA, 2048 bits, 3652 days and 730 days

### Requirement: Root export

`semtak ca export-root` SHALL write the root certificate and key to a new file, confirm the copy, and only then remove the root key from the authority directory. When any step before the removal fails, the root key SHALL stay in the authority directory.

#### Scenario: Export

- **GIVEN** a new authority
- **WHEN** the root is exported
- **THEN** the file holds the root certificate and its key, the issuing key is the only authority key left in the directory, and the authority can still issue

#### Scenario: Target exists

- **GIVEN** a file at the export path
- **WHEN** the root is exported to it
- **THEN** the command exits non-zero, and both the file and the root key are unchanged

### Requirement: Server certificate names

The server certificate SHALL carry each name and address given with `-host`, plus `localhost`, `127.0.0.1` and `::1`, as subject alternative names. `semtak ca server` SHALL replace the server key and certificate with new ones for the names given, in one step, without the root key. A value that is not a host name or an IP address SHALL be refused.

#### Scenario: Box changes address

- **GIVEN** an authority whose root has been exported
- **WHEN** `semtak ca server -host 10.1.2.3` runs
- **THEN** the new server certificate verifies for `10.1.2.3` against the unchanged authority certificates

#### Scenario: Server certificate has ended

- **GIVEN** an authority whose server certificate has ended and whose issuing authority has not
- **WHEN** `semtak ca server` runs
- **THEN** the new server certificate verifies against the unchanged authority certificates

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
