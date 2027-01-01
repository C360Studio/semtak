# Tasks: message-routing

Touches no path `scripts/gate-files.sh` matches.

## 1. Approval

- [ ] 1.1 Owner approves `proposal.md` and `design.md`. Hold: OPEN-Q proposal awaits owner approval

## 2. Implementation

- [ ] 2.1 `cot.Event.WithoutMarti`, D6 (premise: `internal/cot/detail.go:118` `Dests`, `internal/cot/event.go:56` `Detail`). Accept: every other byte of the detail is unchanged, for `marti` first, last, repeated, self-closed and alone; a `marti` deeper down or in another namespace stays, as `Dests` ignores it; exact output for each join: `<detail>]<marti/>x</detail>` gives `<detail>]x</detail>`, `]]<marti/>>` gives `]] >`, `]<marti/>]>` gives `] ]>`, and the consecutive removals `]]<marti/><marti/>>` and `]<marti/>]<marti/>>` both give `]] >`; the fuzz law in the design holds, its size exception included, and its seeds reach a removal and an inserted space.
- [ ] 2.2 `router` with `join`, `leave` and `route`, D1 to D5 (premise: `internal/takstream/takstream.go:62`, `:97`, `:284`; `internal/takstream/client.go:43`). Accept: named cases for each rule in the spec, the pong's recorded fields on a fake clock, each control type in two letter cases, and an event that cannot be written is counted as bad and the next one is delivered.
- [ ] 2.3 Call `join` and `leave` from `converse` (premise: `takstream.go:236-248`). Accept: over real TLS, a position reaches the other clients and not its sender, a ping is answered to its sender only, and chat to a client that has disconnected comes back as `b-t-f-s`; the `shortcut:` is gone.
- [ ] 2.4 Reference model over generated histories, and a concurrent test (premise: design, Risks). Accept: as the design says, under `-race`, and a mutant of each routing rule is detected.
- [ ] 2.5 `README.md` *Status* and the `AGENTS.md` status line (premise: `README.md:9` and `AGENTS.md:9` say nothing is routed and that ATAK reconnects in a loop). Accept: both say what works, what #12 still adds, and how names, same names and failed chat behave; `task ateam:doctor` green.
- [ ] 2.6 `task verify` green on a clean tree; `ateam mutate` results recorded on the pull request.

## 3. Close

- [ ] 3.1 After the approving review record, archive this change in a document-only commit with its specs synced, and hand off `holding`.
