# Proposal: client-certs
Approved-by:
Judged-by: codex (gpt-6.3-astra, medium) sha256:45f293d3229d

## Track

`design`: it adds `certificate-authority` Requirements. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Every certificate you issue is kept in its own folder, inside the authority's private folder (D1).** Adding a user creates that user's folder; if anything fails first, no user is added. The files stay on the box, including the client's private key, so the next command (#9) can build a phone's package from them. Whoever can read them can also read the authority's own key, which is beside them. The server lets in only certificates recorded here, so if you issue on another computer, copy this folder to the box too. Copy the files to the client yourself; the command prints where they are.
- **Adding a name that exists is refused; a second command gives that user a new certificate (D2).** Client certificates last at most two years, so each user needs a new one before then, and also for a second device or a lost file. You run the renew command, not in the issue, and put the new files on the device. Renewing does not cancel the old certificate, so the user stays connected until the new files are in place. The list shows every certificate a user has, and which are cancelled or ended, newest first. Two issued within the same second are shown in a fixed order that does not tell you which came last.
- **A user name is 1 to 64 plain letters, digits, dots, hyphens and underscores, starting with a letter or digit (D3).** It becomes the identity in the certificate and a file name on the phone. Spaces and accented letters are refused with a message saying what is allowed. This is the login identity, not the callsign shown on the map, which has no such limit. A name that differs from an existing one only in capitals is refused, because some disks cannot tell them apart, even if two people add them at the same moment. To renew or cancel, type the name exactly as it was added.
- **Files for TAK apps use the old, weak encryption and the customary TAK password, `atakatak` (D4).** That is the format our protocol notes record the apps as expecting. The password protects nothing, since everyone knows it: treat the file like an unlocked key. The command says so. The user's file is named after the user with `client-` in front, so no user name can clash with the trust file beside it. You cannot choose another password.
- **You can cancel certificates (D6, your choice: "#8: certificates must be cancellable in M1").** This replaces the "no cancelling" settled in #7. You name a user, and all of that user's certificates are cancelled; to keep their other devices working, you can name one certificate by its serial number from the list. The list does not know which device holds which certificate. Cancelling is permanent, but the user stays, and the renew command gives them a new certificate at once. If a cancel is interrupted, each certificate is either cancelled or not, never in between; run it again to finish. If the disk refuses a change, for example because it is full, the command names each certificate it could not cancel. It reports success only once the change is safely on disk.
- **The server asks the folder each time, and lets nobody in when it cannot tell (D7).** A cancel takes effect on a running server without a restart. If a certificate's record is missing or unreadable, a new connection with it is refused and the log says why, so a damaged folder can lock out good users until you renew them; it cannot quietly let a cancelled one in. Refusing and disconnecting are built in #10. Restoring an old backup over the whole folder brings back what was cancelled since; cancel again after a restore.
- **One new library is added, under the BSD licence (D5).** It writes the TAK file format, which Go's standard library cannot.

## Why

#8: no client can connect without a certificate from our authority, and nothing issues them. #9 and #13 wait on this.

## What Changes

1. `internal/ca`: issue a client certificate, write it in either format, list and cancel what was issued, and answer whether a certificate may be used.
2. `semtak user add <name> [-pem]`, `semtak user renew <name> [-pem]`, `semtak user cancel <name> [-serial <serial>]` and `semtak user list`.
3. `cmd/semtak`: one added case that hands `user` to the package.
4. `go.mod`: `software.sslmate.com/src/go-pkcs12` v0.8.0, BSD-3-Clause.
5. `README.md`: the commands, where the files are, and what to do when a certificate ends or a device is lost.

## Scope & Non-Goals

- **Non-goals:** data packages (#9), the listener, including refusing a cancelled certificate and cutting its connections (#10), undoing a cancel, published revocation lists (CRL, OCSP), deleting a user, reminders before an end date, a choice of password, enrolment over the network (Tier 2).

## Definition of Done

- The issue's six points and cancelling hold, shown by tests that read each output back and verify it against the authority.
- `task verify` is green, mutation results are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
