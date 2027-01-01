# Design: data-packages

Drafted by claude (opus, medium) in the developer run, under the design skill. Every decision is open with a recommendation.

## Context

Read this session at `34b80b4`:

- `internal/ca/user.go:251` `listClients` returns every user's certificates by descending start date, and beside them an error naming what it could not read. `:269` is the loop over one user's serials; nothing reads one user alone. `:292` `userHome` finds a user as spelled. `:325` `readRecord` reports a cancel even when the certificate is unreadable.
- `user.go:154` `clientFiles`: a certificate's folder holds `client-<name>.p12` and `truststore.p12`, or, made with `-pem`, `key.pem` and `ca.pem`. `:33`: one fixed password. `:362` `readCerts` reads `ca.crt`, root first.
- Reusable as they are: `store.go:175` `resolveDir`, `:200` `checkOutside`, `:285` `writeNew` (owner-only, exclusive, synced), `issue.go:149` `checkHost` (accepts IPv6, refuses a port), `user_command.go:134` `parseMixed`.
- `user.go` `visible` and its callers treat every unhidden name under `users/` as a user, a spelling or a serial, so a stray file there makes `list` and `cancel` report errors.
- `cmd/semtak/main.go:45` hands `user` to the package.
- PR #21 `design.md` D5: the listener's port is a setting, default 8089. That change adds a file to `internal/ca` and edits none there.
- `docs/protocol/data-packages.md`: *The manifest*; *Connection keys* (numbered; no unnumbered form of `connectString` is recorded); *Application keys* (the unnumbered certificate keys); *Where the certificates are found* (`cert/<file name>`, whatever the path in the zip); *Layouts*. ATAK's is `[P: A]`, read in its importer. iTAK's and WinTAK's are `[S]`, and `docs/protocol/README.md` says no fact was observed on a real client.
- iTAK's sources: no manifest in OpenTAKServer and mytecknet; a root `manifest.xml` in aerial-defence and Cloud-RF; one listing root paths in pytak. The first four use unnumbered certificate keys with `cert/<file name>`; pytak uses numbered ones without `cert/`.

Measured with throwaway Go 1.27.5 programs on files from the built binary:

- `DecodeChain` and `DecodeTrustStore` of go-pkcs12 refuse an empty file, one cut in half and one with a byte added. Of one flipped bit per byte, each misses exactly one (1 of 2387 and 1 of 2006). So decoding finds a damaged file.
- `zip.Writer.Create` without a time writes a date with month 0 and day 0. Setting `Modified` avoids relying on how each client reads that.

## Goals / Non-Goals

**Goals:** one command from an issued certificate to a file an app can import; no package that is known to be unusable when written.
**Non-Goals:** as in `proposal.md`.

## Decisions

### D1. Which certificate

- **A (recommended): in `listClients` order, skip cancelled, out-of-date and unreadable records, and a PEM-only issuance; use the first record left.** PEM-only means `key.pem` or `ca.pem` is there and neither PKCS#12 file is, the two layouts `clientFiles` writes. A missing PKCS#12 file alone never skips a record (D2). Checking both dates also passes over one dated ahead by a clock that was once wrong. With none left, refuse, say why no record qualified, and name `semtak user renew <name>` and this machine's clock. Cost: about 25 lines.
- **B: take the newest and refuse if it is PEM or ended.** A user with a phone and a later bbops certificate would need a needless renewal.
- **C: skip every record without `client-<name>.p12`.** One test fewer, but a renewal for phone B that lost that file would be passed over, and phone A's key packaged for B.
- **D: encode a PEM certificate into PKCS#12.** Never refuses, but puts bbops's key on a phone, so neither can be cancelled alone.
- **E: issue a new certificate for each package.** One step fewer and one certificate per device, but a command that reads would then write to the authority, and each retry would leave another live certificate.
- **Adopter seam:** a renewal alone does not promise a different key. Two packages without one share a certificate; two certificates issued in one second sort by random serial; and an unreadable renewal is skipped. So the command prints the serial it used, and the operator compares it with the one `renew` printed before giving the file to a second device, and does not distribute it if they differ.

### D2. Damage

- **A (recommended): name an unreadable record of this user on stderr and go on; exit 0 when a package is written.** `CheckClient` refuses a certificate whose record it cannot read, so that one is of no use on any device. Other users' records are not read. For the record D1 chose, require both PKCS#12 files: stop with the path and renewal advice if either is missing, unreadable or does not decode, if the identity is not the recorded certificate, or if the trust store is not exactly what `ca.crt` holds. Never try an older record after that. The last check catches a `users` folder copied in from another authority, which the README's advice on moving makes possible. Cost: about 20 lines, and the per-user loop of `listClients` becomes a function both use.
- **B: refuse on any unreadable record.** Renewing would not help, and cancelling would not either, as a cancelled damaged record still reads as damaged.
- **C: fall back to an older certificate when the chosen files are missing or damaged.** The operator may have renewed for exactly this device, and would get a certificate another device already uses.
- **Adopter seam:** the outcome for each record, in order. A later row applies only if no earlier one does.

| Record | Outcome |
| --- | --- |
| Unreadable | Skipped, named on stderr |
| Cancelled, ended or not yet valid | Skipped |
| `key.pem` or `ca.pem` present, neither PKCS#12 file | Skipped |
| Either PKCS#12 file missing, unreadable or invalid, or only the record left | Stops: path and `semtak user renew` |
| Both good | Packaged |

If the broken one still sorts first after a renewal (same second, or a clock since set back), `semtak user cancel -serial` removes it from the choice.

### D3. Where the package is written

- **A (recommended): `<user>-<client>.zip` in the working directory, built in memory, written by `writeNew`.** An existing file is refused. A failed write is removed, or named if that fails. The working directory must be outside the authority (`checkOutside`). Cost: about 15 lines.
- **B: also `-out`.** Nobody has asked; `mv` does it, and the apps need the `.zip` ending, which `-out` could lose.
- **C: in the certificate's own folder.** Breaks #8's rule that only a cancel changes that folder, and hides the file under a serial number.
- **Adopter seam:** a power cut during the write can leave a partial zip, which the next run refuses to replace; delete it.

### D4. ATAK layout

- **A (recommended):** `MANIFEST/manifest.xml`, `semtak/config.pref`, `semtak/truststore.p12`, `semtak/client-<name>.p12`. The manifest has `uid` (random each time), `name`, `onReceiveImport` and `onReceiveDelete` `true`, and one `Content` with `ignore="false"` per file. The preferences are one `cot_streams` block: `count` 1, then `description0` (`SemTak <host>`), `enabled0`, `connectString0`, `caLocation0`, `caPassword0`, `certificateLocation0`, `clientPassword0`.
- **B: the nested form of D6 for ATAK too,** as OpenTAKServer does. Secondary evidence where primary exists.
- `displayServerConnectionWidget` and callsign keys are left out: nothing needs them, and they change the user's own settings.

### D5. iTAK layout

- **A (recommended): three files at the top, no manifest:** `config.pref`, `truststore.p12`, `client-<name>.p12`. Preferences: a `cot_streams` block with `count`, `description0`, `enabled0` and `connectString0`, and a `com.atakmap.app_preferences` block with the four unnumbered certificate keys and `cert/<file name>`. This is OpenTAKServer's and mytecknet's form, and the one `docs/protocol/` calls best supported. The connection keys stay numbered because no other form is recorded.
- **B: add a root `manifest.xml`** (two guides). As well supported on the manifest alone; more to be wrong.
- **C: pytak's form.** One source, against four on the keys.
- **D: a mixture,** both key forms at once. No source shows it.

### D6. WinTAK layout

- **A (recommended): an outer package holding only `semtak/<user>.zip`, which is the D4 package.** The outer manifest has `uid` and `name` only, and its `uid` differs. Numbered keys, as OpenTAKServer; FreeTAKServer nests too, but with unnumbered keys and an Android path that Windows does not have.
- **B: the ATAK package unchanged.** No extra code, and no source shows WinTAK taking one.
- **Adopter seam, D4 to D6:** if #13 finds a layout wrong, its one function and its test table change. A real client wins over the recorded text.

### D7. Saying what is untested

- **A (recommended): mark all three untested in the help, with their basis.** The issue asks for it where a layout "could not be confirmed on a real client", and none was. ATAK's stronger basis shows there. On success the command warns about the private key and gives the cancel command with the serial; it does not repeat the help.
- **B: mark iTAK and WinTAK only.** What `docs/protocol/data-packages.md` suggests, but it lets an untried ATAK package pass as tried.

### D8. Address and port

- **A (recommended): one `-host`, checked by `checkHost`, IPv6 refused with the reason, and `-port` from 1 to 65535, default 8089.** A second `-host` is refused: `semtak ca init` takes several, and keeping only the last in silence would mislead.
- **B: `-host address:port`.** `-host` refuses a port everywhere else.
- **C: no `-port`.** Then a server moved by #10's setting has no working package.
- **Adopter seam:** the command does not ask the server or its certificate about the address. A wrong one gives a package that imports and never connects.

### D9. Where the code goes

- **A (recommended): two new files in `internal/ca`, and one exported function for `cmd/semtak`.** It needs at least six unexported helpers there.
- **B: its own package.** Keeps app layouts out of the authority, at the price of exporting those helpers for one caller. Worth it when Tier 2 serves packages.

## Risks / Trade-offs

- iTAK and WinTAK may refuse these files; only #13 can tell.
- The package, its password and so the user's identity are readable by whoever holds the file. The command says so and how to cancel; its mode is lost on a USB stick.
- Until #10 lands, nothing refuses a cancelled certificate.
- Generated tests: none. There is no parser, the values that reach the XML are limited to letters, digits, dots, hyphens and underscores, and the choice in D1 is a filter covered by a table of named cases, both edges of the dates included.
- Not checked: any real client, and how each reads a zip written as a stream, as Go writes it.

## Migration Plan

None; nothing is deployed. Undo is a revert.

## Open Questions

None beyond D1 to D9, each with its recommended option above.
