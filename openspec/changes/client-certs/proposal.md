# Proposal: client-certs
Approved-by:

## Track

`design`: it adds `certificate-authority` Requirements. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Every certificate you issue is kept in its own folder, inside the authority's private folder (D1).** Adding a user creates that user's folder; if anything fails first, no user is added. The files stay on the box, including the client's private key, so the next command (#9) can build a phone's package from them. Anyone who can read them could already issue certificates, because the authority's key is beside them. Copy the files to the client yourself; the command prints where they are.
- **Adding a name that exists is refused; a second command gives that user a new certificate (D2).** Client certificates last at most two years, so each user needs a new one before then, and also for a second device or a lost file. You run the renew command, not in the issue, and put the new files on the device. The old certificate is not cancelled: it keeps working until its own end date, as does one on a lost phone, because the authority has no way to cancel certificates (settled in #7). The list therefore shows every certificate a user has, not just the newest.
- **A user name is 1 to 64 plain letters, digits, dots, hyphens and underscores, starting with a letter or digit (D3).** It becomes the identity in the certificate and a file name on the phone. Spaces and accented letters are refused with a message saying what is allowed. This is the login identity, not the callsign shown on the map, which has no such limit. Two names that differ only in capitals are refused, because some disks cannot tell them apart.
- **Files for TAK apps use the old, weak encryption and the customary TAK password, `atakatak` (D4).** That is the format our protocol notes record the apps as expecting. The password protects nothing, since everyone knows it: treat the file like an unlocked key. The command says so. You cannot choose another password.
- **One new library is added, under the BSD licence (D5).** It writes the TAK file format, which Go's standard library cannot.

## Why

#8: no client can connect without a certificate from our authority, and nothing issues them. #9 and #13 wait on this.

## What Changes

1. `internal/ca`: issue a client certificate, write it in either format, list what was issued.
2. `semtak user add <name> [-pem]`, `semtak user renew <name> [-pem]` and `semtak user list`.
3. `cmd/semtak`: one added case that hands `user` to the package.
4. `go.mod`: `software.sslmate.com/src/go-pkcs12` v0.8.0, BSD-3-Clause.
5. `README.md`: the commands, where the files are, and what to do when a certificate ends.

## Scope & Non-Goals

- **Non-goals:** data packages (#9), the listener (#10), cancelling a certificate, deleting a user, reminders before an end date, a choice of password, enrolment over the network (Tier 2).

## Definition of Done

- The issue's six points hold, shown by tests that read each output back and verify it against the authority.
- `task verify` is green, mutation results are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
