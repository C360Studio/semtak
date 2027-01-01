# Tasks: data-packages

Touches no path `scripts/gate-files.sh` matches.

## 1. Approval


## 2. Implementation

- [x] 2.1 Choose the certificate, D1 and D2 (premise: `internal/ca/user.go:154`, `:251`, `:269`, `:292`, `:325`). Accept: a table of users covers the newest of two; the newest cancelled, ended or not yet valid, each skipped for an older one that fits; a real `-pem` renewal over a TAK certificate, skipped, also with either of its PEM files lost; the last valid second and the next; none left, refused saying why and naming `semtak user renew`; an unknown name and other capitals; an unreadable record named on stderr with a package still written, also when it is the newest; another user's damage not mentioned. `list` is unchanged.
- [x] 2.2 Check the chosen files, D2 (premise: `user.go:154`, `:362`). Accept, each with an older usable certificate present: a missing identity, a missing trust store, both missing, either one cut or empty, an identity of another certificate, and a trust store of another authority are each refused naming the file and `semtak user renew`; nothing is written and the older certificate is never used.
- [x] 2.3 ATAK package, D4 (premise: `docs/protocol/data-packages.md` *The manifest*, *The preference file*, *ATAK*). Accept: a test opens the zip and compares entry names, every manifest parameter and content, and every preference key, class and value with literals; `<preferences` and `<entry key` are in the first 8192 characters; both PKCS#12 entries are byte for byte the stored ones; each `cert/<file name>` names an entry; two runs have different `uid` values; entry dates are valid.
- [x] 2.4 iTAK package, D5 (premise: the same file, *iTAK*). Accept: exactly three entries, none in a folder, and keys compared as in 2.3.
- [x] 2.5 WinTAK package, D6 (premise: the same file, *WinTAK*). Accept: the outer zip holds a manifest with `uid` and `name` only and the inner zip it names; the inner one passes 2.3's checks; the two `uid` values differ.
- [x] 2.6 Write the file, D3 (premise: `internal/ca/store.go:200`, `:285`). Accept: mode 0600; an existing file is unchanged and the exit code is 1; a failed write leaves no file; the authority's folder, one below it and a link to one are refused; the authority's files are unchanged by every run.
- [x] 2.7 `semtak package`, D7 and D8 (premise: `cmd/semtak/main.go:45`; `internal/ca/issue.go:149`; `internal/ca/user_command.go:134`). Accept: the built binary writes each package; the output warns of the private key and gives the cancel command with the serial, and prints the serial and end date; the help marks each layout untested with its basis; a missing or unknown `-client`, a missing, repeated, IPv6 or malformed `-host`, a port of 0 and 65536, and a missing or second user exit 2 and write nothing; flags work before and after the user.
- [x] 2.8 `README.md`: one section after *Client certificates* (premise: `README.md:60`, `:67`). Accept: it says to renew before packaging for a second device, to compare the package's serial with the renewal's and not to distribute the file if they differ, that the file holds a private key, and that the layouts are untested.
- [x] 2.9 `task verify` green on a clean tree; `ateam mutate` results, and `unzip -t`, `xmllint --noout` and `openssl pkcs12 -legacy` on the built binary's packages, recorded on the pull request.
- [x] 2.10 Review round 1: refuse an identity whose key does not belong to its certificate, or whose certificate this authority did not issue (premise: `internal/ca/package.go` `readCredentials`). Accept: each is refused naming the identity, with an older usable certificate present; a whole folder of another authority still names the trust store.
- [x] 2.11 Review round 1: print every command with the authority's path, quoted (premise: `internal/ca/store.go` `commandLine`). Accept: a printed cancel or renewal, pasted in a shell in another directory, acts on the authority that printed it, also with spaces and quotes in its path.
- [x] 2.12 Review round 1: refuse IPv6 addresses by their written form (premise: `internal/ca/package_command.go` `PackageMain`). Accept: mapped dotted, mapped hexadecimal and zoned forms exit 2 with the IPv6 reason and write nothing.

## 3. Close

- [x] 3.1 After the approving review record, archive this change in a document-only commit with its spec synced, and hand off `holding`.
