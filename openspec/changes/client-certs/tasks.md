# Tasks: client-certs

Touches no path `scripts/gate-files.sh` matches.

## 1. Approval

- [ ] 1.1 Hold: OPEN-Q proposal awaits owner approval

## 2. Implementation

- [ ] 2.1 Issue a client certificate (premise: `internal/ca/issue.go:38`, `:98`). Accept: tests with literal expected values check common name, RSA 2048, SHA-256, key usages, client authentication only, 730 days, and the cut to the issuer's end; it verifies for client use against `ca.crt`, and not for server use.
- [ ] 2.2 `add` and `renew` storage, D1 and D2 (premise: `internal/ca/store.go:175`, `:256`, `:285`). Accept: modes are 0700 and 0600; `add` on an existing name, and on one differing only in case, changes nothing; `renew` on an unknown name creates nothing, and on a known one leaves the earlier certificate byte-identical; a failed write, sync or rename leaves no new user or certificate; a failed directory sync after the rename exits non-zero and says the certificate exists; `-dir` through `link/..` reaches the directory the system does.
- [ ] 2.3 PKCS#12 output, D4 and D5 (premise: `go.mod:27`; `docs/protocol/tls-and-pkcs12.md` *PKCS#12 files*). Accept: decoding gives one certificate and its matching key, and a trust store of exactly the root and issuing certificates; the client certificate verifies using only that trust store; the algorithms in the file are the recorded legacy ones.
- [ ] 2.4 PEM output. Accept: `tls.LoadX509KeyPair` loads `cert.pem` and `key.pem`, and Go's mutual TLS completes against the authority's server certificate using only `ca.pem`.
- [ ] 2.5 `list`. Accept: one row per certificate with user, serial and end date, newest first within a user; an ended one is marked; a staging directory is ignored; an unreadable entry is named, the rest are printed and the exit code is 1; no users prints a line saying so.
- [ ] 2.6 Cancelling, D6 (premise: `internal/ca/store.go:39` `rename`, `:30` `syncDir`). Accept: all of a user's certificates, or the one named by serial, are cancelled and another's are not; `list` marks them; a damaged record can be cancelled; an unknown name or serial changes nothing; with one of two renames failing, the other is cancelled, the failure is named, the exit code is 1 and a second run finishes; a failed sync exits non-zero and says the cancel is in force but unconfirmed; `renew` then gives a certificate that passes.
- [ ] 2.7 `CheckClient` and `ErrCancelled`, D7. Accept: nil for a recorded certificate; `ErrCancelled` on the first call after a cancel, and when both files are present; an error that is not `ErrCancelled` for a missing folder, a damaged or unreadable record, a certificate that differs from its record, the server's own, and a common name that is a path.
- [ ] 2.8 `semtak user`: names per D3, flags before or after the name, help stating the lifetime as a maximum, where the files go and that they hold a private key (premise: `cmd/semtak/main.go:41`; `internal/ca/command.go:54`). Accept: the built binary runs the four commands; an unknown command, a missing or second name, and a refused name exit 2.
- [ ] 2.9 `README.md`: the commands, the files, ended certificates, lost devices, and cancelling again after a restore; correct the line that says there is no revocation (premise: `README.md:9`, `:30-49`).
- [ ] 2.10 `task verify` green on a clean tree; `ateam mutate` results and an `openssl pkcs12 -legacy` and `openssl verify` run on the built binary's files recorded on the pull request.

## 3. Close

- [ ] 3.1 After the approving review record, archive this change in a document-only commit with its spec synced, and hand off `holding`.
