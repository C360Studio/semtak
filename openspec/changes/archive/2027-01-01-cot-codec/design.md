# Design: cot-codec

Drafted by claude (opus, medium) in the developer run, under the design skill. The owner rules; every decision is open with a recommendation.

## Context

Read this session at `e2a9c1b`; bbops (permitted, MIT) at `06dbc6c39a6f370afef8b1abb7400547fc50d0b8`. No fact-only source was opened.

- `cmd/semtak/main.go` is the only Go file. `go.mod` has no dependency. `openspec/specs/` is empty.
- `docs/protocol/cot-events.md`, "The `event` element" and "The `point` element": the attributes ATAK requires, and that it drops an event without them and keeps the connection. "The `detail` element": unknown children must be carried unchanged.
- `docs/protocol/stream.md`, "XML framing": receivers cut after each literal `</event>`; TAK Server starts at `<event` and discards what precedes it; an `auth` document holding a password may come first; whitespace before a declaration is invalid; ATAK's whole receive buffer is 65,536 bytes.
- bbops `internal/tak/service.go:525-553` closes its connection on any reader error. Its reader refuses a directive anywhere in an event (`cot.go:277`), nesting over 32 levels (`cot.go:30,281`), and more than 64 KiB including the declaration (`config.go:35`, `cot.go:175`).

Measured with a throwaway program outside the repository, Go 1.27.5 `encoding/xml`:

- `Decoder.InputOffset` around an element returns its exact source bytes, `\r\n`, quoting and character references included.
- `Decoder.Skip` passes over a `<!DOCTYPE …>` inside an element without an error, so a decoder that skips unknown children would forward one.
- An undeclared entity, invalid UTF-8, a NUL and a raw `<` in an attribute are errors.
- Compared with `xmllint` on 25 inputs, plus two with a repeated attribute, the decoder accepts these malformed ones: a repeated attribute (the last wins; also one name under two prefixes of one namespace), content after the root element, an XML declaration inside the event, a directive inside the event, a processing instruction named `XML`, no space between attributes, a character reference to a surrogate, and undeclared or malformed namespace prefixes.
- `</event>` inside CDATA or a processing instruction is legal to the decoder, and would be cut by every receiver.
- `Decoder.Token` replaces a name's prefix with its namespace; `RawToken` keeps the prefix, which a rewritten start tag needs.

## Goals / Non-Goals

**Goals:** one event type for received events and our own; what we send never costs a receiver its connection; memory bounded by the limit.
**Non-Goals:** as in `proposal.md`. Removing `marti` is #11's; `InputOffset` gives the cut points over the kept bytes, so D1 does not block it.

## Decisions

### D1. How an event is held

- **A (recommended): typed header and point, raw `detail`.** `Event` has `UID`, `Type`, `How`, `Version`, `Time`, `Start`, `Stale`, the other attributes in order with their prefixes, `Point` as five floats, and `Detail`, the whole `<detail>` element as received. `Marshal` writes a declaration, a newline and the event. Cost: about 120 lines; numbers and times are respelled (times in UTC milliseconds, the form ATAK and TAK Server send); children of `event` other than `point` and `detail` are dropped. A missing `detail` stays missing.
- **B: keep the received bytes and splice edits in.** Nothing is respelled. Our own events (pong, disconnect notice) need a second writer, changing a type (`b-t-f-s`) needs an offset per attribute, and the fields can disagree with the bytes.
- **C: structs for everything.** Loses unknown children. Rejected by the issue.
- **Adopter seam:** set fields and call `Marshal`. `Detail` is written as it stands, so code that builds one must escape its own text. `Contact`, `Group`, `Takv` and `Dests` read from `Detail` on each call; changing what they return changes nothing.

### D2. Where the stream is cut

- **A (recommended): from `<event` through the first literal `</event>`.** What precedes `<event` is discarded as it is read, so the password in `auth` is never returned. Resynchronises after malformed data. Cost: `</event >` or `<event …/>` merges with the next event and both are refused.
- **B: by XML element, as bbops does.** Reads both spellings. One malformed byte ends the connection, and it accepts a CDATA `</event>` that no other receiver can read back.
- **Adopter seam:** `Next` returns bytes that may still fail `Parse`. Log that and carry on; the connection is good.

### D3. Size

- **A (recommended): `NewReader` takes the limit. An event over it is discarded through its end, then `Next` returns `ErrTooLarge` and can be called again.** Memory stays within the limit plus one 4 KiB read, before slice growth. `Marshal` returns `ErrTooLarge` over 65,536 bytes, declaration included, because rewriting can make an event longer than it arrived.
- **B: close the connection.** Shorter by a few lines, but ATAK reconnects after 15 s and can send the same drawing again.
- **C: no limit on writing.** One large drawing disconnects bbops each time it is sent.
- **Adopter seam:** an event that never ends keeps `Next` reading. The listener's idle limit (#10) must count complete events, not bytes.

### D4. What `Parse` refuses

- **A (recommended): what ATAK drops, plus what disconnects bbops.** Blank `uid`, `type` or `how`; a time that is not RFC 3339 with a zone; not exactly one `point` with five finite numbers in range; more than one `detail`; a directive; nesting over 32; `</event>` inside `detail`. Each error names the part.
- **Also in A, in the same token walk:** reject duplicate attribute names on any element, before extracting fields or retaining `detail`, naming the attribute in the error. Names are compared as the decoder expands them, so two prefixes of one namespace count as one name. Content after `event`, and a processing instruction named `xml` in any case inside it, are refused too. Every other accepted byte of `detail` is kept as it came.
- **B: only `uid` and `type`.** Kinder to an unrecorded client, but a missing point or time then needs a "was absent" state in every consumer, and ATAK drops the event anyway.
- **Adopter seam:** a ping that lacks a required part cannot be answered, and ATAK-like clients drop a silent server after 25 s. #13 checks iTAK and WinTAK.

## Risks / Trade-offs

- Three malformed forms still pass, because the decoder does not report them: no space between attributes, a character reference to a surrogate, and a bad namespace prefix. Inside `detail` they are forwarded as they came. A stricter receiver may drop that one event; bbops reads with the same decoder and accepts them. Catching them needs a second XML parser.
- `Detail` is parsed again on each access. At tens of clients that is cheap; the routing issue can read once and keep the result.
- Generated tests: used. Parser law: for accepted input, if the encoded document including its declaration exceeds 65,536 bytes, require `ErrTooLarge`. Otherwise require successful writing, equality on reparse at millisecond precision, and exactly one frame with a sufficient reader limit. Fixtures sized by hand, not by calling the encoder, sit on both sides of that boundary, and one crosses it only because rewriting makes it longer. Reader law: for any input, any split into reads and any limit, the results equal a reference model that searches the whole input at once. Named cases show that each fuzz seed set reaches accepted, refused and oversized events.
- Not measured: real clients, and throughput.

## Migration Plan

None; nothing calls the package yet. Undo is a revert.

## Open Questions

None beyond D1 to D4, each with its recommended option above.
