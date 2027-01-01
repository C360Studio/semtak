# Proposal: built-in-ca
Approved-by:
Judged-by: codex (gpt-6.3-astra, medium) sha256:8659541144f9

## Track

`design`: it adds the first `certificate-authority` Requirements. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **You move the root key off the box with one command (D1).** Setting up creates everything in one private folder, and refuses if that folder already exists. If setup fails before the folder is put in place, no new authority is left there. If the folder is in place but the disk will not confirm it was saved, setup reports an error, leaves the complete authority there and tells you it may not survive a power cut; it never deletes or replaces it. A second command writes the root key to a new file you name, such as one on a USB stick, checks the copy, and then deletes the one in that folder. It refuses a file inside the folder itself. If anything fails before the deletion, the root key stays in the folder, and if the deletion fails you are told that both copies exist. If it is interrupted, at least one complete copy remains; an incomplete file may be left where you were writing. The copy is not encrypted, because Go's standard library cannot do that, so keep the stick locked away. Deleting a file does not wipe a flash card; to keep the root key off the box entirely, run the setup on another computer and copy over everything but the root key.
- **You can replace the server's certificate when the box changes address, and every two years (D2).** bbops refuses a server whose certificate does not list the address it connects to. You give the addresses at setup, and a small extra command, not in the issue, issues a new server certificate later. Clients need nothing new when you run it, and if it fails the old certificate stays in use. Without it, a changed address or an ended certificate would mean a new authority and new certificates for every client.
- **The authority lasts ten years; the server's and clients' certificates last at most two (D3, your choice: "ten years is fine").** At most two years after setup, clients stop connecting unless you have replaced the server's certificate; nothing reminds you, but setup and each replacement print the end date. A client stops at most two years after its own certificate was issued and then needs a new one (#8). In the authority's last two years these certificates are shorter, because none outlasts the authority, and an ended authority issues nothing. At ten years the whole authority ends, and you set up a new one and bring every client on again. The cost of ten years: a stolen issuing key can be used to make working client certificates for that much longer. The only remedy is the same fresh start, so I no longer propose an issue for renewing the authority.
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

- **Non-goals:** client certificates and PKCS#12 files (#8), the listener (#10), replacing the issuing authority under the same root, revocation, encrypted key files, hardware keys, elliptic-curve keys (no source shows a TAK client using them).

## Definition of Done

- The issue's six points hold, shown by tests that read the files back and verify the chain.
- `task verify` is green, mutation results are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
