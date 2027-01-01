# Code provenance and clean-room policy

SemTak is MIT licensed. The TAK servers written in Go that we found, and the reference implementations of the protocol, are under copyleft licences. This file says what a contributor, human or agent, may read and copy so that SemTak stays MIT. It is a working rule, not legal advice.

## 1. Sources

### Permitted: read, and adapt with attribution

| Source | Licence | Use |
| --- | --- | --- |
| `C360Studio/semengine`, `C360Studio/semvocab` | MIT | The framework SemTak is built on |
| `C360Studio/semsource` | MIT | Harness layout, Taskfile and CI patterns |
| `C360Studio/ateam` | MIT | The agent harness |
| `boxbotix/bbops` | MIT | Single-binary host pattern; its clean-room TAK client (`internal/tak`) |
| The Go standard library and any dependency in `go.mod` | BSD-3-Clause and others | Ordinary use |

A dependency is added only if it is MIT, BSD, Apache-2.0 or ISC licensed. A weak-copyleft or copyleft dependency (MPL, EPL, LGPL, GPL, AGPL) needs the owner's written decision first.

### Fact-only: the research room may read, the implementation room may not

| Source | Licence |
| --- | --- |
| `TAK-Product-Center/Server` (official TAK Server), including its OpenAPI file and `fig.proto` | GPL-3.0 |
| `deptofdefense/AndroidTacticalAssaultKit-CIV` and `TAK-Product-Center/atak-civ`, including `takproto/*.proto`, `takcot/` XSDs and `protocol.txt` | GPL-3.0 |
| `brian7704/OpenTAKServer` | GPL-3.0-or-later |
| `kdudkov/goatak` | AGPL-3.0 |
| `FreeTAKTeam/FreeTakServer` | EPL-2.0 |
| Any other TAK server, client or library under a copyleft licence, and any copy of the files above vendored into a permissively licensed project | as upstream |

The MITRE base CoT schemas are "Approved for Public Release; Distribution Unlimited" but carry no open-source licence. Treat them as fact-only too.

## 2. The two rooms

1. **Research room.** A session that writes no Go in this repository may read a fact-only source to learn how the protocol behaves. It records **facts** in its own words, each with the source it came from: ports, URL paths, HTTP methods and headers, XML element and attribute names, protobuf message and field names with their numbers and types, byte framing, message sequences, timeouts, and observed client behaviour. It writes them under `openspec/` or `docs/`. It never records source code, comments, internal identifiers, or the structure of a source file.
2. **Implementation room.** A session that writes Go in this repository never opens, fetches, searches or pastes a fact-only source, and never asks another session to quote one. It works from the recorded facts, from published documentation, and from what real clients do on the wire.
3. **One session is one room.** A session that has read fact-only source does not go on to write implementation code. It hands off, and a fresh session implements. A subagent is its own session: the facts it reports back are recorded facts, and it reports no quoted source.
4. **Black-box interop is always allowed.** Any TAK server or client may be run as a separate process and driven over the network in tests, whatever its licence. Do not commit its binaries or source.

## 3. Wire definitions

- The TAK protobuf definitions are written here, from recorded field names, numbers and types. No upstream `.proto` file is committed.
- Cursor on Target XML is modelled as our own Go structs. No upstream XSD file is committed or fetched by a test; validation against an upstream schema, if wanted, is a black-box check run outside `task verify`.
- Wire names that a peer must see byte for byte (element names, attribute names, message and field names, URL paths) are facts and are used as they are.

## 4. Attribution

A non-trivial file adapted from a permitted source outside C360Studio (today, `boxbotix/bbops`) carries an SPDX header naming the upstream repository, file path, 40-character commit SHA and original copyright line. Files written from scratch, files `ateam init` generates, and files adapted from another C360Studio repository need no header beyond the repository `LICENSE`: they share its owner and licence.

## 5. When in doubt

Stop and ask the owner before reading. A source that has been read cannot be unread, and the cost of one wrong read is the licence of the whole repository.
