# Design: built-in-ca

Drafted by claude (opus, medium) in the developer run, under the design skill. The owner has chosen D3; the other decisions are open with a recommendation.

## Context

Read this session at `e2a9c1b`:

- `cmd/semtak/main.go:12-19` handles `version` and exits 2 otherwise. `go.mod` has no dependency. `openspec/specs/` is empty.
- `docs/protocol/tls-and-pkcs12.md`, *Keys*: every source uses 2048-bit RSA with SHA-256; root 3652 days, issuing, server and client 730 days; the key usages of each; EC is not shown working on any client.
- Same file, *What the client verifies*: ATAK builds the chain only from its own trust store, so that store must hold the root **and** the issuing certificate. ATAK does not compare names; bbops does, against subject alternative names.
- Same file, *What the server must allow for*: ATAK sends only its own certificate, so the server must hold the issuing certificate.
- PR #17 adds `run` and `validate` to `cmd/semtak` and a default data folder `.semtak`, mode 0700.

Measured with a throwaway Go 1.27.5 program and OpenSSL 3.6.3 on the owner's Mac:

- Three 2048-bit keys and their certificates took 0.28 s.
- With no serial number given, `x509.CreateCertificate` generated random ones of 157 to 159 bits.
- `openssl verify` refused the server certificate with only the root or only the issuing certificate in the store, and accepted it with both.
- `os.Rename` of a directory onto an existing empty directory fails with "file exists".
- On FAT32 and exFAT disk images under macOS, syncing a file and its directory both succeeded, and mode 0600 read back as 0700.
- Two authorities with identical names in one trust store, in either order: Go's mutual TLS (client and server, each sending only its own certificate), OpenSSL 3.6.3 and LibreSSL 3.3.6 each verified certificates from both. OpenSSL and LibreSSL refused a certificate when only the other same-named authority was trusted.
- `tls.LoadX509KeyPair` reads key and chain from one file named twice.

## Goals / Non-Goals

**Goals:** an authority that #8 and #10 can build on; no state in which an interrupted command loses a key or leaves half an authority, apart from the power-cut limits under Risks.
**Non-Goals:** as in `proposal.md`.

## Decisions

### D1. Files, and how the root leaves the box

Layout, in `-dir` (default `.semtak/ca`), directory 0700 and files 0600: `root.pem` and `issuing.pem` (certificate and key), `server.pem` (key, certificate, issuing certificate), `ca.crt` (root and issuing certificates, no key). One file per key pair means a replacement is one atomic rename, never a key beside another key's certificate.

`init` builds the files in a temporary sibling directory, syncs them, renames it into place and syncs the parent directory. The rename is also the overwrite check: it fails on any existing directory, so two runs cannot both succeed. If `init` fails before publication it leaves no new authority at the requested path. If the rename succeeds but syncing the parent fails, leave the complete authority in place, exit non-zero and tell the operator the path was created but persistence is unconfirmed. Do not delete or replace it.

Every step that can fail, and what is left. Each failure exits non-zero.

| Command | Fails at | Left behind |
| --- | --- | --- |
| `init` | existing directory | that directory, unchanged |
| `init` | any step up to and including the rename | no new authority at the path |
| `init` | parent sync, after the rename | the complete authority; the message says persistence is unconfirmed, and a retry is refused and changes nothing |
| `export-root` | no `root.pem`, in-tree destination, or existing target | everything unchanged, nothing written |
| `export-root` | create, write, sync, close, readback or parent sync | `root.pem`; the message names the destination, which may hold a partial or complete copy |
| `export-root` | removing `root.pem` | two complete copies; the message names both |
| `ca server` | refused `-host`, ended issuer, or any step up to and including the rename | the old `server.pem` |

`ca server` writes and syncs a temporary file beside `server.pem`, and the rename is its last step that can fail.

- **A (recommended): `export-root -out <file>` moves `root.pem`.** Require a new destination outside the authority directory, checking the resolved parent including aliases and descendants. Refuse an in-tree destination before writing. Create the private copy exclusively, sync and close it, verify its bytes and sync its parent directory before removing `root.pem`. On any earlier failure retain `root.pem`. The check resolves symlinks in the parent, then compares it and each directory above it with the authority directory by file identity, not by path text, so a case-insensitive disk is covered too. An interrupted export retains at least one complete copy; a partial destination is possible. Cost: about 45 lines. The operator still chooses offline media: a path elsewhere on the same disk is accepted. The copy is plain PEM; on a FAT-formatted stick its owner-only mode has no effect.
- **B: `init` requires a path for the root and never stores it on the box.** Stronger, since the key never touches the box's card. But setup then needs the stick present, and the issue describes an export step.
- **C: as A with the copy encrypted by a password.** The standard library has no PKCS#8 encryption, so it needs a dependency or our own cryptography; the issue rules out the first.
- **Adopter seam:** do nothing and the root key stays on the box; `init` ends by naming the export command. A caller that needs the root certificate reads `ca.crt`, which stays.

### D2. The server certificate's names

- **A (recommended): `-host`, repeatable, on `init`, and `semtak ca server -host ...` to issue a replacement.** `localhost`, `127.0.0.1` and `::1` are always included. Each run gives the whole list; the command prints the names it wrote. A URL, a port or a malformed address is refused, since it would yield a certificate that matches nothing. Cost: about 20 lines over B, as `init` issues through the same function.
- **B: `-host` on `init` only, as the issue reads.** A new address then needs a new authority and every client brought on again. It also leaves no way to renew the server certificate.
- **C: read the addresses from the network interfaces.** Nothing to type, but it records whatever addresses the box had that minute and misses names.
- **Adopter seam:** omit `-host` and ATAK and a bbops on the same box are unaffected, by the recorded facts; a bbops elsewhere refuses the connection. A running server (#10) will need a restart to load a replaced file.

### D3. Key type, size and lifetimes

Owner's choice: **B**, in the words "ten years is fine" (coordinator conversation, 2027-01-01), given when asked whether the issuing authority should last two years or ten. It departs from the issue's "lifetimes follow `docs/protocol/`" for that one certificate.

- **A: the recorded profile throughout.** RSA 2048, SHA-256; 3652 days for the root, 730 for the rest. Everything ends 730 days after `init`, and a new issuing authority means a new trust store on each ATAK client.
- **B (chosen): as A, but the issuing authority lasts 3652 days, like the root.** `init` gives both the same end, and the cut below keeps the issuing authority from outlasting the root. Cost: a stolen issuing key stays useful for up to ten years.
- **C: larger keys for the two authorities.** No source shows a client with them.
- A certificate's end is cut to its issuer's, because past that the chain fails anyway and a later date would mislead. Under B 730 days is therefore a maximum, reached except in the authority's last two years. An issuer past its end is refused.
- What ends when: the server certificate at most 730 days after it is issued, renewed with `ca server` (D2) without touching clients; each client certificate at most 730 days after it is issued, replaced through #8; both authorities together at 3652 days, replaced by a new `init`.
- **No command replaces the issuing authority, and no issue is filed for one.** It would serve only a stolen issuing key, since the root ends at the same time. There it is no better than a new `init`: ATAK needs a new trust store either way, and with no revocation the stolen authority would still chain to the kept root. The exported root therefore has no routine use; moving it off means a stolen box cannot create further authorities.
- Path length is limited to 1 on the root and 0 on the issuing authority, so an issued certificate cannot act as an authority. Extended key usage is left non-critical, Go's default; the recorded profile marks it critical, but no recorded client behaviour depends on that.
- **Adopter seam:** #8 issues through the same function and gets the cut-off and backdating with no extra code.

### D4. Backdating

- **A (recommended): 24 hours, applied to the start only.** Covers a wrong time zone or a date off by one. No source records a figure.
- **B: one hour.** Covers drift only.
- **C: a year or more.** Covers a device that lost its clock, but makes the start date meaningless.
- **Adopter seam:** none; the issuing function applies it.

### D5. The signer interface

- **A (recommended): `crypto.Signer` from the standard library.** `x509.CreateCertificate` already takes it, and Go libraries for hardware keys provide it. An issuer is a certificate plus a `crypto.Signer`; only the file loader knows the key is a file.
- **B: our own interface.** An adapter for every key source, and nothing gained.
- **Adopter seam:** a hardware key needs a loader that returns a `crypto.Signer`; issuing does not change.

## Risks / Trade-offs

- A power cut just after a command reports success is covered for the exported copy and for `init`'s directory in its parent, but three things are not separately synced: a parent directory `init` had to create, the removal of `root.pem`, and the rename in `ca server`. The results are a missing authority, a root key still on the box, or the old server certificate. The help says to check the folder after an export.
- A wrong clock on the box at `init` gives wrong dates. The output prints them; the command cannot tell.
- A removed `root.pem` may be recoverable from flash storage. The help says so, and that `init` can run on another computer.
- Use the existing certificate serial to distinguish authorities with the same display name: names are fixed, and `init` prints both serials. This is for people. Software does not select by serial: each certificate carries its issuer's key identifier, which Go writes by default, and the measured verifiers handled the shared name. How iTAK, WinTAK and ATAK's own library handle it is not checked; #13 can.
- Key files are not encrypted: whoever reads `issuing.pem` can issue clients, and there is no revocation. The defence is file mode and D5.
- Generated tests: not used. There is no parser of untrusted data and no round-trip law; named cases cover the host check, each refusal and each interruption point.
- Not checked: any real TAK client (#13).

## Migration Plan

None; nothing is deployed. Undo is a revert.

## Open Questions

None beyond D1, D2, D4 and D5, each with its recommended option above. D3 is the owner's choice.
