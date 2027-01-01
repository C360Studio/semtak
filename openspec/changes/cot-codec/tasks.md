# Tasks: cot-codec

No task changes a gate file: none exists on `main` at `e2a9c1b`, and no path below is on the list PR #15 proposes.

## 1. Approval


## 2. Implementation

- [x] 2.1 `internal/cot` event, `Parse` and `Marshal` (premise: `docs/protocol/cot-events.md` "The `event` element", "The `point` element"; the repository has no CoT code). Accept: each refusal in D4 has a named case whose error names the part, including a `contact` inside `detail` with two `callsign` attributes and an attribute repeated through two prefixes of one namespace; unknown `detail` children come back byte for byte; a declaration-free event whose output is exactly 65,536 bytes is written, the same event one byte longer is parsed but refused on writing, and an event under the limit as received is refused when escaping pushes its output over. Fixture sizes are literals, not computed by the encoder.
- [x] 2.2 `Contact`, `Group`, `Takv` and `Dests` (premise: `docs/protocol/cot-events.md` "The `detail` element"; `docs/protocol/routing.md` "Directed delivery"). Accept: only direct children of `detail` are read; an absent element is told apart from an empty one where the protocol does.
- [x] 2.3 `Reader` (premise: `docs/protocol/stream.md` "XML framing"). Accept: events split at every byte; no declaration; whitespace; an `auth` document first; an oversized event followed by a good one; the connection closing in mid-event.
- [x] 2.4 Fuzz targets for the laws in `design.md` § Risks, each run for at least 60 s with the result on the pull request.
- [x] 2.5 `AGENTS.md` status line (premise: it says no protocol code exists). Accept: `task ateam:doctor` green.
- [x] 2.6 `task verify` green on a clean tree; `ateam mutate` results recorded on the pull request.

### Review round 1 ([record](https://github.com/C360Studio/semtak/pull/18#issuecomment-8290642467))

- [x] 2.7 The four accessors, and `Parse` for `event`, `point` and `detail`, match names in the event's own namespace and attributes without a prefix. Accept: an extension's element or attribute of the same local name neither replaces nor adds a value, in either order.
- [x] 2.8 `Parse` refuses anything but literal XML whitespace after the event. Accept: a comment, processing instruction, CDATA section or character reference there is refused.
- [x] 2.9 Unknown `point` attributes are kept. Accept: they are in the written document, prefixes and namespace declarations included, and the fuzz law compares them with the input.

### Review round 2 ([record](https://github.com/C360Studio/semtak/pull/18#issuecomment-8290835587))

- [x] 2.10 The accessors read `detail` under the event's own namespace declarations. Accept: for all four, through `Parse`, an inherited alias, a local override and a default reset each select only the values in the event's namespace, and the fuzz law compares them with a reading of the whole document.
- [x] 2.11 `point` is written with the prefix it came with. Accept: a prefixed point that declares its own default namespace is written and parses to an equal event, and is a fuzz seed.

## 3. Close

- [ ] 3.1 After the approving review record, archive this change in a document-only commit with its spec synced, and hand off `holding`.
