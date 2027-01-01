# data-packages Specification

## Purpose
How SemTak packs a user's certificate, the authority's trust store and the connection settings into one file that brings ATAK, iTAK or WinTAK on without a network: which certificate it uses, when it refuses, and each app's layout.
## Requirements
### Requirement: Package command

`semtak package <user> -client <app> -host <address>` SHALL write one zip for ATAK, iTAK or WinTAK that holds the authority's trust store, the user's client certificate with its key, and the settings to connect to that address. It SHALL NOT change the authority directory.

#### Scenario: First phone

- **GIVEN** a user `alice` with a certificate made for TAK apps
- **WHEN** `semtak package alice -client atak -host 10.1.2.3` runs
- **THEN** `alice-atak.zip` exists with mode 0600, and the authority directory is unchanged

### Requirement: Package file

The package SHALL be written as `<user>-<app>.zip` in the working directory, readable only by its owner. The command SHALL refuse to replace an existing file and to write inside the authority directory. When it fails it SHALL leave no package.

#### Scenario: Package already there

- **GIVEN** a file `alice-atak.zip` in the working directory
- **WHEN** `semtak package alice -client atak -host 10.1.2.3` runs
- **THEN** it exits non-zero naming the file, which is unchanged

#### Scenario: Run inside the authority

- **GIVEN** a working directory in the authority directory, reached directly or through a link
- **WHEN** `semtak package` runs
- **THEN** it exits non-zero and writes nothing

### Requirement: Packaged certificate

The command SHALL take the user's certificates in the order of `semtak user list`, skip those that are cancelled, out of date, unreadable or PEM-only, and use the first one left. PEM-only means that a PEM key or authority file is present and no PKCS#12 file is. When none is left it SHALL write nothing, say why and name `semtak user renew`. The user name SHALL match as spelled. It SHALL print the serial number and end date of the certificate used.

#### Scenario: Renewed user

- **GIVEN** a user with two usable certificates
- **WHEN** a package is made
- **THEN** it holds the one with the later start date

#### Scenario: Newest made for another program

- **GIVEN** a user whose newest certificate was made with `-pem` and whose older one was not
- **WHEN** a package is made
- **THEN** it holds the older one

#### Scenario: Nothing usable

- **GIVEN** a user whose every certificate is cancelled, out of date, unreadable or made with `-pem`
- **WHEN** a package is made
- **THEN** it exits non-zero saying why and naming `semtak user renew`, and no file is written

### Requirement: Damaged certificate records and files

An unreadable record of the user SHALL be named on standard error and skipped. The chosen certificate SHALL have both PKCS#12 files: an identity holding that certificate, and a trust store holding exactly this authority's root and issuing certificates. When either is missing, unreadable or invalid, the command SHALL name the file and `semtak user renew`, write nothing, and never use an older certificate instead.

#### Scenario: Damaged record beside a good one

- **GIVEN** a user with a damaged record and a usable certificate
- **WHEN** a package is made
- **THEN** it holds the usable one, the damaged record is named, and the exit code is zero

#### Scenario: Renewed certificate lost a file

- **GIVEN** a user with an older usable certificate, and a newer one made for TAK apps that has lost its identity or its trust store
- **WHEN** a package is made
- **THEN** it exits non-zero naming the missing file and `semtak user renew`, and no package is written

#### Scenario: Damaged identity

- **GIVEN** a user whose chosen certificate has an identity file cut short
- **WHEN** a package is made
- **THEN** it exits non-zero naming the file, and no package is written

#### Scenario: User folder from another authority

- **GIVEN** a user folder copied from another authority
- **WHEN** a package is made for that user
- **THEN** it exits non-zero naming the trust store, and no package is written

### Requirement: ATAK package layout

An ATAK package SHALL hold `MANIFEST/manifest.xml`, and in one folder a preference file, the trust store and the identity. The manifest SHALL list the three files by their exact paths and ask ATAK to import the package and delete its copy afterwards. The preferences SHALL use the numbered connection keys of `docs/protocol/data-packages.md` for one enabled connection, giving each certificate as `cert/<file name>`.

#### Scenario: Package read back

- **GIVEN** a package made for `alice` and `10.1.2.3`
- **WHEN** it is opened
- **THEN** the manifest lists every other entry, `connectString0` is `10.1.2.3:8089:ssl`, and each certificate location names a file in the package

### Requirement: iTAK package layout

An iTAK package SHALL hold exactly `config.pref`, the trust store and the identity, at the top of the zip and without a manifest. The preferences SHALL give the connection with the numbered keys, and the certificates and passwords with the unnumbered application keys and `cert/<file name>`.

#### Scenario: Package read back

- **GIVEN** a package made for `alice` with `-client itak`
- **WHEN** it is opened
- **THEN** it has three entries, none in a folder, and `caLocation` is `cert/truststore.p12`

### Requirement: WinTAK package layout

A WinTAK package SHALL hold a manifest and, as its only content, an inner zip in the ATAK layout. The two manifests SHALL have different `uid` values, and the outer one only `uid` and `name`.

#### Scenario: Package read back

- **GIVEN** a package made for `alice` with `-client wintak`
- **WHEN** it and the inner zip are opened
- **THEN** the outer manifest names the inner zip, and the inner zip meets the ATAK layout

### Requirement: Connection address

`-host` SHALL take exactly one host name or IPv4 address, and `-port` a port from 1 to 65535, 8089 when left out. An IPv6 address SHALL be refused with the reason. A refused value SHALL write nothing.

#### Scenario: Server on another port

- **GIVEN** a user with a usable certificate
- **WHEN** a package is made with `-host box.local -port 9000`
- **THEN** its connection is `box.local:9000:ssl`

#### Scenario: IPv6 address

- **GIVEN** a user with a usable certificate
- **WHEN** a package is made with `-host fd00::1`
- **THEN** it exits non-zero saying the settings format cannot hold it, and no file is written

### Requirement: Package warnings

On success the command SHALL warn that the file holds a private key its password does not protect, and give the command that cancels that certificate by serial number. The help SHALL mark each layout not confirmed on a real client as untested and say what it rests on.

#### Scenario: Package made

- **GIVEN** a user with a usable certificate
- **WHEN** a package is made
- **THEN** the output says the file holds a private key, and gives the cancel command with the serial number

#### Scenario: Reading the help

- **GIVEN** the built binary
- **WHEN** the help of `semtak package` is requested
- **THEN** ATAK, iTAK and WinTAK are each marked as untested

