# Design: client-certs

Drafted by claude (opus, medium) in the developer run, under the design skill. The owner has chosen that certificates can be cancelled (D6); every decision is open with a recommendation.

## Context

Read this session at `6aa6313`:

- `internal/ca/issue.go:38` `issue` signs any template, backdates it 24 hours and cuts its end to the issuer's; `issue.go:24` gives leaf certificates 730 days. `issue.go:98` `newServer` is the pattern for a leaf.
- `internal/ca/store.go:175` `resolveDir` is the shared path function; `:256` `loadIssuer`, `:269` `encode`, `:285` `writeNew` (owner-only, exclusive, synced) are reusable as they are. `store.go:24`: `ca.crt` holds the root and issuing certificates, no key.
- `internal/ca/command.go:54` `Main` takes no positional argument; `cmd/semtak/main.go:41` hands `ca` to it.
- `docs/protocol/tls-and-pkcs12.md`, *Keys*: client certificates are 2048-bit RSA, digital signature and key encipherment, client authentication only; the common name is the user name. *What the client verifies*: the trust store must hold both authority certificates. *PKCS#12 files*: the identity holds one certificate and its key; the trust store holds no key; legacy is 3DES for the key, 40-bit RC2 for certificates, a SHA-1 MAC, 2048 rounds; the customary password is `atakatak`. *What the server must allow for*: ATAK sends only its own certificate, so the chain in the identity file has no use.
- `docs/protocol/data-packages.md`, *Where the certificates are found*: the file name must match exactly.
- PR #21 (`openspec/changes/tak-stream-listener`, at `80d860c`): the listener reads the authority folder from `ca_dir` and takes the verified leaf's common name as identity. `internal/ca/issue.go:106`: the server's own certificate also passes as a client there.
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

- **A (recommended): `<authority>/users/<key>/<name>/<serial in hex>/`, one directory per certificate.** `<key>` is the name in ASCII lower case, and `<name>`, spelled exactly, is its only child (D3). Only a cancel changes a certificate's directory (D6). It holds `cert.pem` (the certificate) and either `client-<name>.p12` and `truststore.p12`, or `key.pem` and `ca.pem`. Directories 0700, files 0600. `cert.pem` **is** the record: user, serial and expiry are read from it, so no second file can disagree with it. Files are staged in a hidden directory under `users`, synced, and published by one rename: `add` renames the whole `<key>` tree, `renew` the serial directory. Hidden entries, such as those macOS adds, are ignored at every level. Cost: about 90 lines with the commands apart.
- **B: a ledger file (JSON) beside the certificates.** A second copy of what the certificate says, a lock for two runs at once, and a crash between the two writes to handle.
- **C: write to a directory the operator names and keep only the record.** The key leaves the box, but #9 would need the path typed again, and the issuing key beside the record is worth more than any client key.
- **D: the NATS store.** Ties a command that needs nothing running to the server.
- **Adopter seam:** #9 takes the first certificate under `users/<key>/<name>` in D2's order that is not cancelled, and uses the exact file names `client-<name>.p12` and `truststore.p12` in the package and its preferences. A user whose first was made with `-pem` has no PKCS#12 file there; #9 decides what to do. Backing up the authority directory backs up the users.

What is left when a step fails; each failure exits non-zero:

| Fails at | Left behind |
| --- | --- |
| a refused name, an unknown user, an existing one (found by the rename itself), an ended issuer | everything unchanged |
| any step up to and including the rename | no new user or certificate; earlier ones unchanged |
| directory sync after the rename | the complete certificate; the message says it exists and a power cut may lose it |
| killed mid-way | possibly a hidden staging directory, which `list` ignores |

### D2. A new certificate for an existing user

- **A (recommended): `add` refuses an existing user, and `user renew <name> [-pem]` adds a certificate to one.** Two people cannot end up as one identity by a repeated name, and a mistyped renewal cannot create a user. Cost: about 15 lines; both commands share one function and differ in the directory they rename.
- **B: `add` on an existing user issues another.** One command fewer, but the mistake above becomes silent.
- **C: `renew` replaces the old files.** Three PEM files cannot be replaced in one step, and the client is cut off until its new files arrive.
- `list` prints one row per certificate, users by name and, within a user, by descending start date, then by descending serial as a number, with serial and end date, and marks cancelled and ended ones. An entry it cannot read is named on stderr and the exit code is 1; the other rows are still printed.
- Start dates have whole seconds and serials are random (`internal/ca/issue.go:49`, `:57`), so two certificates issued in one second are listed in a fixed order that does not prove which came last. #9 uses the same order.
- **Adopter seam:** do nothing and the client stops connecting at its end date, which each command prints.

### D3. What a user name may be

- **A (recommended): `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`, and one user per name ignoring case.** The rename onto `users/<key>` (D1) enforces that on every disk, two runs at once included, with no lock and no check beforehand. 64 is the X.509 limit for a common name. The name cannot leave its directory, hide itself, or need escaping in #9's XML and zip paths. `renew` and `cancel` compare the name with the directory entry's exact spelling, also on a disk that ignores case. Cost: about 15 lines.
- **B: any text, encoded for the file name.** Takes spaces and accents, but needs an encoding, and no source confirms such a file name on a client.
- **Adopter seam:** #10 takes the common name as the identity. Callsigns come from the client's own reports and are not limited by this.

### D4. PKCS#12 parameters and password

- **A (recommended): the recorded legacy profile (RC2, 3DES, SHA-1, 2048 rounds), password `atakatak` for both files, no flag.** It is the one form the facts say clients expect. `truststore.p12` holds both authority certificates; `client-<name>.p12` holds the client's certificate and key only. The prefix keeps a user named `truststore`, or `TrustStore` on a disk that ignores case, from claiming the other file's name.
- **B: 3DES for the certificates too.** Current OpenSSL reads it without `-legacy`, but no recorded source shows a TAK client with it. Changing later is one word, if #13 finds a reason.
- **C: a `-password` flag or a random password.** #9 puts the password in the same zip as the file, so it protects nothing, and it would have to be stored.
- **Adopter seam:** a test against the files needs `openssl pkcs12 -legacy`. #9 uses the same constant.

### D5. The dependency

- **A (recommended): `software.sslmate.com/src/go-pkcs12` v0.8.0.** BSD-3-Clause, read in its `LICENSE`. Its only requirement is `golang.org/x/crypto`, already in our `go.mod:27`.
- **B: `golang.org/x/crypto/pkcs12`.** Cannot write files, only read them.
- **C: our own encoder, or running `openssl`.** Our own cryptography, or a program the box may not have.
- **Adopter seam:** none; one file in `internal/ca` imports it.

### D6. Cancelling

Owner's choice, in the words "#8: certificates must be cancellable in M1" (coordinator conversation, 2027-01-01). It replaces the revocation non-goal of `built-in-ca`.

- **A (recommended): rename the record, `cert.pem` to `cancelled.pem`.** One rename is the whole change, so a reader sees it before or after. The command then syncs the directory and only then reports success. The rename needs no certificate contents, so a damaged record can be cancelled too. Updating the directory can still fail, for lack of space among other reasons; that is reported as below. Cost: about 35 lines with the command.
- **B: one file listing cancelled serials.** Rewritten on each cancel, needs a lock, and a damaged file puts every user in doubt at once.
- **C: a CRL.** A signed file with its own end date, to re-issue on a schedule, for the one server that can read the folder anyway. No client needs it.
- **What is named:** `user cancel <name>` cancels all of the user's certificates, the safe default when a device is lost; `-serial` limits it to one, as `list` prints it. The name needs its exact spelling. An unknown name or serial changes nothing. Cancelling again succeeds and syncs again.
- **Interrupted, or one rename fails:** the others are still tried, each serial that failed is named and the exit code is 1; running it again finishes. If only a sync fails, the message says the cancel is in force but a power cut may undo it, and to run it again.
- **Afterwards:** `renew` works as before; `add` still refuses the name. There is no undo, as `renew` does that job.

### D7. How the listener asks

```go
// CheckClient returns nil if cert is recorded in the authority at dir and not
// cancelled, ErrCancelled if it is cancelled, and another error if it cannot tell.
func CheckClient(dir string, cert *x509.Certificate) error
```

- **A (recommended): read the one record on every call, keep nothing in memory.** It checks the common name against D3, then looks in `users/<key>/<common name>/<serial>/`, found as `renew` finds it: `cancelled.pem` present is `ErrCancelled`, even beside a `cert.pem` that a partial restore put back; a `cert.pem` holding exactly `cert` is nil; anything else, a missing record included, is another error. It expects a certificate already verified against the authority. Cost: about 25 lines.
- **B: ask only whether it is cancelled, and let a missing record pass.** A deleted folder would then silently let a cancelled certificate in.
- **C: tell the running server of a cancel,** by signal, NATS message or file watching. Another channel that can fail while the command reports success.
- **For #10:** call it after every handshake, resumed ones included (Go's `VerifyConnection` runs on those, `VerifyPeerCertificate` does not), and refuse on any error. For connections already open, call it again on a short timer, a few small file reads per client: close on `ErrCancelled`; on any other error log and keep the connection, since one failed read must not disconnect the whole team. The period is #10's decision.
- **Adopter seam:** certificates not recorded here are refused, among them the server's own and any forged with a stolen issuing key by someone who cannot write to this folder. An authority moved between computers must bring `users/` along. A listener that never calls the function ignores every cancel.

## Risks / Trade-offs

- Until #10 lands, a cancel is recorded and nothing acts on it.
- Restoring an old copy of the whole folder forgets later cancels; the README says to cancel again.
- While the whole folder cannot be read (a failing disk), a cancel cannot be made or seen: connections already open stay, the log repeats the error, and new ones are refused.
- Client keys stay readable on the box to whoever can read the authority's directory.
- A wrong clock on the box gives wrong dates; each command prints the end date.
- Generated tests: a fuzz target is not used. The one parser is a single anchored expression, covered by named cases at each edge (64 and 65 characters, leading dot, separator, `..`); the PKCS#12 round trip is the library's law, checked on our output by decoding.
- Not checked: any real TAK client (#13), and Java's reader.

## Migration Plan

None; nothing is deployed. Undo is a revert, and the files under `users/` stay valid.

## Open Questions

None beyond D1 to D7, each with its recommended option above.
