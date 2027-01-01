# Tasks: cot-codec

No task changes a gate file: none exists on `main` at `e2a9c1b`, and no path below is on the list PR #15 proposes.

## 1. Approval

- [ ] 1.1 Hold: OPEN-Q proposal awaits owner approval

## 2. Implementation

- [ ] 2.1 `internal/cot` event, `Parse` and `Marshal` (premise: `docs/protocol/cot-events.md` "The `event` element", "The `point` element"; the repository has no CoT code). Accept: each refusal in D4 has a named case whose error names the part; unknown `detail` children come back byte for byte; output over 65,536 bytes is refused and exactly 65,536 is not.
- [ ] 2.2 `Contact`, `Group`, `Takv` and `Dests` (premise: `docs/protocol/cot-events.md` "The `detail` element"; `docs/protocol/routing.md` "Directed delivery"). Accept: only direct children of `detail` are read; an absent element is told apart from an empty one where the protocol does.
- [ ] 2.3 `Reader` (premise: `docs/protocol/stream.md` "XML framing"). Accept: events split at every byte; no declaration; whitespace; an `auth` document first; an oversized event followed by a good one; the connection closing in mid-event.
- [ ] 2.4 Fuzz targets for the laws in `design.md` § Risks, each run for at least 60 s with the result on the pull request.
- [ ] 2.5 `AGENTS.md` status line (premise: it says no protocol code exists). Accept: `task ateam:doctor` green.
- [ ] 2.6 `task verify` green on a clean tree; `ateam mutate` results recorded on the pull request.

## 3. Close

- [ ] 3.1 After the approving review record, archive this change in a document-only commit with its spec synced, and hand off `holding`.
