# Proposal: built-in-ca
Approved-by:

## Track

`design`: it adds the first `certificate-authority` Requirements. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **You move the root key off the box with one command (D1).** Setting up creates everything in one private folder, and refuses if that folder already exists. A second command writes the root key to a file you name, such as one on a USB stick, checks the copy, and then deletes the one on the box. The copy is not encrypted, because Go's standard library cannot do that, so keep the stick locked away. Deleting a file does not wipe a flash card; to keep the root key off the box entirely, run the setup on another computer and copy over everything but the root key.
- **You can replace the server's certificate when the box changes address (D2).** bbops refuses a server whose certificate does not list the address it connects to. You give the addresses at setup, and a small extra command, not in the issue, issues a new server certificate later. Without it, a changed address would mean a new authority and new certificates for every client.
- **Everything stops working two years after setup unless the authority is renewed, and nothing renews it yet (D3).** The root lasts ten years, and the issuing authority and certificates two, as in the official server and as the issue asks. A certificate never outlasts the authority that issued it, so a client added after 18 months gets six months. Renewing also means giving every ATAK client a new trust file. Setup prints the end date. If you approve, I file an issue for renewal, for you to place in a milestone.
- **Devices whose clock is up to a day behind can still connect (D4).** Each certificate is dated 24 hours before it is issued. A box whose own clock is wrong at setup gets wrong dates, so setup prints them for you to check.
- **A hardware-held key can be used later without changing how certificates are issued (D5).** Issuing uses Go's own standard signing interface. No hardware support is built now.

## Why

#7: TAK clients and the server prove themselves with certificates from a private authority, and nothing can issue them. #8 and #10 wait on this.

## What Changes

1. `internal/ca`: create the authority, export the root, issue the server certificate. Standard library only.
2. `semtak ca init`, `semtak ca export-root` and `semtak ca server`, with key type, size and lifetimes in the help.
3. `cmd/semtak`: one added case that hands `ca` to the package, kept small because #17 changes the same file.
4. `README.md`: what the commands do and which file to keep offline.

## Scope & Non-Goals

- **Non-goals:** client certificates and PKCS#12 files (#8), the listener (#10), renewing the issuing authority, revocation, encrypted key files, hardware keys, elliptic-curve keys (no source shows a TAK client using them).

## Definition of Done

- The issue's six points hold, shown by tests that read the files back and verify the chain.
- `task verify` is green, mutation results are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
