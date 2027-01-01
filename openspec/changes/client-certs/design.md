# Design: client-certs

Drafted by claude (opus, medium) in the developer run, under the design skill. Every decision is open with a recommendation.

## Context

Read this session at `6aa6313`:

- `internal/ca/issue.go:38` `issue` signs any template, backdates it 24 hours and cuts its end to the issuer's; `issue.go:24` gives leaf certificates 730 days. `issue.go:98` `newServer` is the pattern for a leaf.
- `internal/ca/store.go:175` `resolveDir` is the shared path function; `:256` `loadIssuer`, `:269` `encode`, `:285` `writeNew` (owner-only, exclusive, synced) are reusable as they are. `store.go:24`: `ca.crt` holds the root and issuing certificates, no key.
- `internal/ca/command.go:54` `Main` takes no positional argument; `cmd/semtak/main.go:41` hands `ca` to it.
- `docs/protocol/tls-and-pkcs12.md`, *Keys*: client certificates are 2048-bit RSA, digital signature and key encipherment, client authentication only; the common name is the user name. *What the client verifies*: the trust store must hold both authority certificates. *PKCS#12 files*: the identity holds one certificate and its key; the trust store holds no key; legacy is 3DES for the key, 40-bit RC2 for certificates, a SHA-1 MAC, 2048 rounds; the customary password is `atakatak`. *What the server must allow for*: ATAK sends only its own certificate, so the chain in the identity file has no use.
- `docs/protocol/data-packages.md`, *Where the certificates are found*: the file name must match exactly.
- Issue #9 builds a package from `<user>` alone, so it must find that user's files on the box.

Measured with throwaway Go 1.27.5 programs on the owner's Mac:

- go-pkcs12 v0.8.0, `LegacyRC2.WithIterations(2048)`: OpenSSL 3.6.3 reports exactly the legacy row above, and reads the identity and a two-certificate trust store with `-legacy`. macOS's LibreSSL 3.3.6 reads both. Without `-legacy`, OpenSSL 3.6.3 cannot; it can read the 3DES variant.
- The library marks each trust store entry with the attribute Java uses for trusted certificates.
- `os.Rename` of a directory onto an existing one fails with `fs.ErrExist`, also when the two names differ only in case on this disk.

## Goals / Non-Goals

**Goals:** certificates each client can import; no interruption that leaves half a user or replaces a working one; files #9 can find.
**Non-Goals:** as in `proposal.md`.

## Decisions

### D1. Where the files and the record live

- **A (recommended): `<authority>/users/<name>/<serial in hex>/`, one directory per certificate, never changed.** It holds `cert.pem` (the certificate) and either `<name>.p12` and `truststore.p12`, or `key.pem` and `ca.pem`. Directories 0700, files 0600. `cert.pem` **is** the record: user, serial and expiry are read from it, so no second file can disagree with it. Files are staged in a hidden sibling, synced, and published by one rename. Cost: about 90 lines with the commands apart.
- **B: a ledger file (JSON) beside the certificates.** A second copy of what the certificate says, a lock for two runs at once, and a crash between the two writes to handle.
- **C: write to a directory the operator names and keep only the record.** The key leaves the box, but #9 would need the path typed again, and the issuing key beside the record is worth more than any client key.
- **D: the NATS store.** Ties a command that needs nothing running to the server.
- **Adopter seam:** #9 takes the newest certificate under `users/<name>`. A user whose newest was made with `-pem` has no PKCS#12 file there; #9 decides what to do. Backing up the authority directory backs up the users.

What is left when a step fails; each failure exits non-zero:

| Fails at | Left behind |
| --- | --- |
| a refused name, an unknown or existing user, an ended issuer | everything unchanged |
| any step up to and including the rename | no new user or certificate; earlier ones unchanged |
| directory sync after the rename | the complete certificate; the message says it exists and a power cut may lose it |
| killed mid-way | possibly a hidden staging directory, which `list` ignores |

### D2. A new certificate for an existing user

- **A (recommended): `add` refuses an existing user, and `user renew <name> [-pem]` adds a certificate to one.** Two people cannot end up as one identity by a repeated name, and a mistyped renewal cannot create a user. Cost: about 15 lines; both commands share one function and differ in the directory they rename.
- **B: `add` on an existing user issues another.** One command fewer, but the mistake above becomes silent.
- **C: `renew` replaces the old files.** Three PEM files cannot be replaced in one step, and the list would hide a certificate that still works.
- `list` prints one row per certificate, users by name and newest first, with serial and end date, and marks ended ones. An entry it cannot read is named on stderr and the exit code is 1; the other rows are still printed.
- **Adopter seam:** do nothing and the client stops connecting at its end date, which each command prints.

### D3. What a user name may be

- **A (recommended): `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`, and no second name equal to an existing one ignoring case.** 64 is the X.509 limit for a common name. The name cannot leave its directory, hide itself, or need escaping in #9's XML and zip paths. `renew` needs the exact spelling. Cost: about 15 lines.
- **B: any text, encoded for the file name.** Takes spaces and accents, but needs an encoding, and no source confirms such a file name on a client.
- **Adopter seam:** #10 takes the common name as the identity. Callsigns come from the client's own reports and are not limited by this.

### D4. PKCS#12 parameters and password

- **A (recommended): the recorded legacy profile (RC2, 3DES, SHA-1, 2048 rounds), password `atakatak` for both files, no flag.** It is the one form the facts say clients expect. `truststore.p12` holds both authority certificates; `<name>.p12` holds the client's certificate and key only.
- **B: 3DES for the certificates too.** Current OpenSSL reads it without `-legacy`, but no recorded source shows a TAK client with it. Changing later is one word, if #13 finds a reason.
- **C: a `-password` flag or a random password.** #9 puts the password in the same zip as the file, so it protects nothing, and it would have to be stored.
- **Adopter seam:** a test against the files needs `openssl pkcs12 -legacy`. #9 uses the same constant.

### D5. The dependency

- **A (recommended): `software.sslmate.com/src/go-pkcs12` v0.8.0.** BSD-3-Clause, read in its `LICENSE`. Its only requirement is `golang.org/x/crypto`, already in our `go.mod:27`.
- **B: `golang.org/x/crypto/pkcs12`.** Cannot write files, only read them.
- **C: our own encoder, or running `openssl`.** Our own cryptography, or a program the box may not have.
- **Adopter seam:** none; one file in `internal/ca` imports it.

## Risks / Trade-offs

- There is no way to cancel a certificate (#7's non-goal). A lost phone stays able to connect for up to two years, or until a new authority. This change makes that real for the first time; the README says so.
- Client keys stay readable on the box to whoever can read the authority's directory.
- A wrong clock on the box gives wrong dates; each command prints the end date.
- On a disk that distinguishes case, two `add` runs at the same instant with names differing only in case could both succeed. Both certificates are valid and both are listed.
- Generated tests: a fuzz target is not used. The one parser is a single anchored expression, covered by named cases at each edge (64 and 65 characters, leading dot, separator, `..`); the PKCS#12 round trip is the library's law, checked on our output by decoding.
- Not checked: any real TAK client (#13), and Java's reader.

## Migration Plan

None; nothing is deployed. Undo is a revert, and the files under `users/` stay valid.

## Open Questions

None beyond D1 to D5, each with its recommended option above.
