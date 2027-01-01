# Proposal: data-packages
Approved-by:
Judged-by: codex (gpt-6.3-astra, medium) sha256:0b87a2a747ad

## Track

`design`: it adds the first `data-packages` Requirements. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **The package uses the user's newest certificate that is not cancelled, is in date and was not made for another program (D1).** Certificates made for other programs, such as bbops, are passed over, so a user can have both. If none is left, no package is written; the message says why and names the renew command. The command never issues a certificate itself. Packaging twice puts the same certificate in both files. For a second phone, renew first, then package, and compare the serial number the package command prints with the one the renewal printed. If they differ, do not hand the file over: it holds another phone's certificate, and you could not cancel one phone without the other.
- **A damaged record does not stop a package; missing or damaged certificate files do (D2).** The server refuses a certificate whose record it cannot read, so that one is passed over and named in a warning. Once a certificate is chosen, both of its files for TAK apps must be there, intact and from this authority. Otherwise nothing is written, and the message names the file and the renew command. The command never falls back to an older certificate then, because that one may be on another phone.
- **The file is written where you run the command, named after the user and the app (D3).** Only you can read it. If a file of that name is already there it is refused, so you delete or move the old one yourself. Running the command inside the authority's own folder is refused, because a stray file there would break the user list. There is no option for another place or name.
- **The ATAK package follows what ATAK's own importer is recorded as accepting (D4).** ATAK is told to import it and then delete its copy, because it holds a private key. Your copies elsewhere stay until you delete them.
- **The iTAK package is a plain zip without folders or a contents list (D5).** The public sources disagree. This is the form one server generates and one published guide describes; other guides add a contents list. It may turn out wrong on a real phone.
- **The WinTAK package is a package inside a package (D6).** Two servers generate this; nobody confirms that WinTAK needs it or takes a plain one. It may also turn out wrong.
- **The help calls all three untested until someone tries them on real devices in #13 (D7).** It says what each rests on: ATAK on its own code, iTAK and WinTAK on second-hand sources that disagree. Each run warns about the private key and gives the command that cancels that certificate; it does not repeat that the layout is untested.
- **You give one address, as a name or an IPv4 address; the port is 8089 unless you say otherwise (D8).** IPv6 addresses are refused, because the apps' settings format cannot hold one; a name that leads to an IPv6 address is accepted. The port option exists because #10 lets you move the server's port. ATAK does not compare the address with the server's certificate. Whether the others do is unknown, so the help advises using an address you gave when you made that certificate.

## Why

#9: a box without internet cannot use QR enrolment, so a phone is brought on with a file. #13 needs these files to test real clients.

## What Changes

1. `internal/ca`: choose the certificate, check its files, and build the package for each app.
2. `semtak package <user> -client atak|itak|wintak -host <address> [-port <n>] [-dir <authority>]`.
3. `cmd/semtak`: one added case that hands `package` to it.
4. `README.md`: one short section. `AGENTS.md`, `internal/host` and `go.mod` are not touched.

## Scope & Non-Goals

- **Non-goals:** serving packages over HTTP (Tier 2), QR enrolment, several servers in one package, setting a callsign, team or role, packages for bbops, choosing an older certificate, a choice of password, and trying real devices (#13).

## Definition of Done

- The issue's four points hold. Tests open each zip, the inner WinTAK one included, and compare entries, manifest and preference keys with values written out by hand from `docs/protocol/data-packages.md`.
- `task verify` is green, mutation results and a reading of the built binary's files with other tools (`unzip`, `xmllint`, OpenSSL) are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
