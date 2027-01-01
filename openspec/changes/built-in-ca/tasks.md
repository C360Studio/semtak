# Tasks: built-in-ca

## 1. Approval

- [ ] 1.1 Proposal and design approved. Hold: OPEN-Q proposal awaits owner approval

## 2. Implementation

- [ ] 2.1 `internal/ca` issuing: an issuer of certificate plus `crypto.Signer`, the D3 profile (option B), D4 backdating, the cut to the issuer's end (premise: `docs/protocol/tls-and-pkcs12.md` *Keys*). Accept: tests with literal expected values check chain, key size, key usages, path lengths, validity window, distinct serials, and refusal by an issuer past its end; certificates from two same-named authorities in one trust store both verify; a signer that is not an RSA key type can issue.
- [ ] 2.2 `init`: D1 layout, temporary directory, sync and rename (premise: `go.mod` has no dependency, and none is added). Accept: modes are 0700 and 0600; a second run fails and every file is byte-identical; a failure before publication leaves no new authority at the path; with a successful rename followed by a parent sync error, the command exits non-zero, the diagnostic says the path was created but persistence is unconfirmed, the chain is complete, and a retry leaves every file unchanged.
- [ ] 2.3 `export-root`. Accept: the copy equals the original and `root.pem` is gone; an existing target, a destination in the authority directory or below it (direct, through a symlink, and through a symlinked parent), and a failed write, file sync, readback or destination directory sync each leave `root.pem` in place, and an in-tree destination is refused before anything is written; a failed removal of `root.pem` exits non-zero naming both copies; a second export is refused and writes nothing; `ca server` still works afterwards.
- [ ] 2.4 `ca server` and the `-host` check. Accept: the new certificate verifies for each given name and not for another; a URL, a port and `10.0.0.256` are refused; an ended issuer, or a failure at any step up to and including the rename, leaves the old `server.pem` unchanged.
- [ ] 2.5 `cmd/semtak`: one `ca` case, with help stating key type, size and lifetimes, two years as a maximum (premise: `cmd/semtak/main.go:12-19`; PR #17 changes the same lines, so merge `main` after it lands). Accept: the built binary runs the three commands, and an unknown one exits 2.
- [ ] 2.6 `README.md`: the commands and the offline root (premise: `README.md` *Status* says nothing is implemented). Accept: it says what ends after at most two years and after ten, and what to do about each.
- [ ] 2.7 `task verify` green on a clean tree; `ateam mutate` results and an `openssl verify` run against the built binary's files recorded on the pull request.

## 3. Close

- [ ] 3.1 After the approving review record, archive this change in a document-only commit with its spec synced, and hand off `holding`.
