# Proposal: cot-codec
Approved-by:
Judged-by: codex (gpt-6.3-astra, medium) sha256:67858f506ac5

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Messages are re-written, not passed through byte for byte (D1).** SemTak reads each message into its known parts and writes a fresh one when it forwards it. Everything inside the message's detail section, including parts SemTak does not know, is carried exactly as it arrived. Positions and times keep their value to the millisecond but may be spelled differently. Anything a client puts beside the position and detail sections is dropped; the recorded protocol names nothing there.
- **Messages are cut where ATAK and TAK Server cut them (D2).** SemTak looks for the same end marker they do. A client that writes the end marker in an unusual but legal way loses that message and the next one, as it would on TAK Server. After bad data, reading recovers at the next message instead of dropping the connection.
- **A message that is too large is dropped and the sender stays connected (D3).** The receiving limit is a setting, added with the listener (#10). SemTak also never sends a message over 64 KiB: ATAK loses such a message, and bbops closes its connection when it gets one.
- **Messages ATAK would throw away are refused on arrival (D4).** That means a missing name, type, time or position, an impossible position, or broken XML, including an element that gives the same attribute twice: such a message has no single meaning, so two receivers could read two different callsigns from it. Three rare kinds of broken XML still get through, listed in the design; a stricter receiver may drop that one message. SemTak also refuses two harmless-looking kinds of content that would make bbops disconnect: embedded document declarations and very deep nesting. One client could otherwise keep knocking bbops off the server. The risk: nobody has yet watched iTAK or WinTAK on the wire, and if one of them leaves out a part ATAK requires, its messages are refused until we loosen the rule. The error names the missing part, so the real-client test (#13) will show it.

## Track

`design`: it adds the first `cot-codec` Requirements. Options and evidence: `design.md`.

## Why

#6: nothing in the repository reads or writes a Cursor on Target event, and the listener (#10), routing (#11) and replay (#12) all need it.

## What Changes

1. `internal/cot`: the event type, `Parse` and `Marshal`, read access to `contact`, `__group`, `takv` and the `marti` addressees, and a stream reader that yields one event at a time.
2. Tests: named cases, round-trip, and fuzz targets for the parser and the reader.
3. `AGENTS.md` status line: the codec exists, and nothing calls it yet.

## Scope & Non-Goals

- **Non-goals:** removing `marti` and the control types (#11), the listener and its configured limit (#10), protobuf framing (Tier 2), chat fields, the `auth` document's contents (it is skipped and never returned).
- No new dependency: the Go standard library only. Written from `docs/protocol/`; nothing is adapted from bbops.

## Definition of Done

- The issue's five points hold, shown by tests.
- `task verify` is green, mutation results are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
