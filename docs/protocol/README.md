# TAK protocol facts for Milestone 1

What an implementer needs to know about the wire, recorded by a research-room session under [PROVENANCE.md](../../PROVENANCE.md) § 2. An implementation session works from these files and does not open the sources behind them.

| File | Covers |
| --- | --- |
| [cot-events.md](cot-events.md) | The event, `point`, the `detail` children, and the event types a server treats specially |
| [stream.md](stream.md) | XML framing, protocol negotiation, ping and reconnect timing |
| [routing.md](routing.md) | Broadcast, directed delivery, the callsign table, undeliverable chat, connect and disconnect |
| [tls-and-pkcs12.md](tls-and-pkcs12.md) | TLS versions, ciphers, keys, what the client verifies, and PKCS#12 files |
| [data-packages.md](data-packages.md) | Onboarding package layouts and preference keys for ATAK, iTAK and WinTAK |

## How to read a fact

Each fact ends with a tag such as `[P: A]`: how it was learned, then the source.

| Tag | Meaning |
| --- | --- |
| **P** | Primary: read in the source that defines the behaviour. ATAK for what ATAK does, TAK Server for what TAK Server does |
| **S** | Secondary: another server, a guide or a client library says so |
| **I** | Inferred: follows from other facts here, but not seen stated or observed |
| **M** | Measured: we ran a standard tool (OpenSSL 3.6.3, xmllint) on throwaway input on 2027-01-01 |

No fact here was observed on a real TAK client. Issue #13 does that, and a real client wins over this text.

"Must" describes what the peer requires. What SemTak chooses to do is decided in each issue, not here; a line starting **For SemTak** points out a consequence and is not a decision.

## Sources

All were read on 2027-01-01.

| Key | Source | Revision | Licence |
| --- | --- | --- | --- |
| A | `TAK-Product-Center/atak-civ`, ATAK 5.5.1, with its protocol description | `9f6893dd657feacc35ec5de03dad721c2e44170e` | GPL-3.0, fact-only |
| T | `TAK-Product-Center/Server`, the official TAK Server | `5187abd46d827d37cfc5708805eced197a837e49` | GPL-3.0, fact-only |
| O | `brian7704/OpenTAKServer` | `af44272573b6865a30a7958f480fbd21863c4797` | GPL-3.0-or-later, fact-only |
| G | `kdudkov/goatak` | `7d6aabaa9378a8486b25e67077856d16c5a50615` | AGPL-3.0, fact-only |
| F | `FreeTAKTeam/FreeTakServer` | `6d7db12c807dc9b00119b42718a6607555989b96` | EPL-2.0, fact-only |
| B | `boxbotix/bbops`, its TAK client | `06dbc6c39a6f370afef8b1abb7400547fc50d0b8` | MIT, permitted |
| Y | `snstac/pytak`, its onboarding package builder | `8152b9b3b5d6476ce30596f7809e73fb322d573c` | Apache-2.0 |
| W1 | [mytecknet.com, creating data packages](https://mytecknet.com/creating-tak-data-packages-for-enrollment/) | web page | published guide |
| W2 | [aerial-defence.com, iTAK setup guide](https://www.aerial-defence.com/itak-setup-guide/) | web page | published guide |
| W3 | [Cloud-RF/tak-server](https://github.com/Cloud-RF/tak-server), its package script | default branch | wrapper around T, licence not checked |
| W4 | [FreeTAKServer UI documentation](https://docs.google.com/document/d/19DsPALjutQOFjaeSHp9OnL8cyrrpQZesbPS-LKoDsgo) | web page | published guide |

The source of iTAK and WinTAK is not public, so every statement about them is secondary or inferred.

## Not confirmed

Check these on real clients (#13) before relying on them.

1. **iTAK stream behaviour**: ping interval, reconnect timing, TLS versions, ciphers and server-name checks. Nothing primary found.
2. **WinTAK stream behaviour**: same. The ATAK networking library also has Windows build files `[P: A]`, so WinTAK may share ATAK's timings and TLS behaviour `[I]`; whether a shipped WinTAK uses this revision is unknown.
3. **iTAK package layout**: five secondary sources agree on a flat zip, but not on the preference key form or on whether a manifest is needed. See [data-packages.md](data-packages.md).
4. **WinTAK package layout**: the package-inside-a-package layout comes from two servers' generators only.
5. **How any client shows a failed chat** (`b-t-f-s`). ATAK 5.5.1 has no status for it.
6. **EC keys and certificates** on any client. Every source uses RSA.
7. **PKCS#12 with AES-256 and SHA-256** on any client. ATAK's authors avoid it for compatibility.
8. **ATAK's exact cipher list**. The library source is not in the clone we read; the list given is from a later OpenSSL.
9. **ATAK versions other than 5.5.1.** Older releases were built on OpenSSL 1.1.1 `[P: A]`.
10. **The largest event iTAK and WinTAK accept.** ATAK's limit is known.
