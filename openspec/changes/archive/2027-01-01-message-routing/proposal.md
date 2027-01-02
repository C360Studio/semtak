# Proposal: message-routing
Approved-by:
Judged-by: codex (gpt-6.3-astra, medium) sha256:360f5ec0fd3a

## Track

`design`: it adds the first `message-routing` Requirements. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **A device can be written to once it has sent its own position (D1).** The server takes the name and device id from the first message that carries a name and a network address, as TAK Server does, and forgets them when the device disconnects. If the user changes their name without reconnecting, the server follows the change; TAK Server does not. A device that sends no network address sees everything but cannot be written to by name. bbops is one: it only shares vehicle positions and has no chat, so it loses nothing.
- **If two devices use the same name, a message to that name reaches both (D2).** TAK Server gives it only to the one that came last, and the other never learns of it. The server does not check that a name belongs to the certificate, so anyone you admitted can take a teammate's name and receive copies of messages sent to it. With TAK Server's rule they would receive them instead of the teammate.
- **A message addressed to someone is never shown to everyone instead (D3).** If nobody it names is connected, it is dropped. The same goes for an address this server does not support, such as a mission or an access group: TAK Server would send a message limited to a group to that group's members, and we have no groups, so nobody gets it. An empty address list means everyone.
- **An undelivered chat message comes back to its sender, marked as failed (D4).** That happens only if it reached nobody. TAK Server also returns undelivered "delivered" and "read" receipts; we drop those, because phones send receipts by themselves and an answer to each could start a loop. Other undelivered messages, such as a marker sent to one person, are dropped without notice, as on TAK Server. Nobody has confirmed what ATAK shows for a failed message; the real-client test (#13) will.
- **Pings are answered, and messages meant only for a server go no further (D5).** ATAK then stays connected. The list is the recorded one, and anything not on it is passed on, including the message that deletes an item from other people's maps, as on TAK Server.
- **The address list is removed from every message before it is passed on, and the rest of the message's detail section is kept as it came (D6).** There is one narrow exception: if taking the list out would push the text on either side together into a character sequence (`]]>`) that receivers cannot read, one space is left in its place. Without that, a hostile message could make bbops disconnect. A recipient can still see who else was in a group chat, because the chat itself says so. TAK Server also stamps each message with its own mark, to recognise its own messages coming back from another server. We do not, as SemTak does not connect to other servers.

## Why

#11: clients connect but cannot see each other, and ATAK reconnects in a loop because nothing answers its pings. Replay and disconnect notices (#12) build on this.

## What Changes

1. `internal/takstream`: a router, called when a client joins, sends an event and leaves. It replaces the function that discards every event.
2. `internal/cot`: removing the address list from an event.
3. `README.md` and the status line in `AGENTS.md`: what works now.

No setting, dependency or port is added. Nothing goes through NATS or the graph.

## Scope & Non-Goals

- **Non-goals:** the latest-position replay and disconnect notices (#12), access groups, missions, storing messages for people who are offline, the protobuf stream, tying names to certificates.
- A device that has lost its connection without the server noticing still counts as reached, so its sender gets no failure notice. That can last as long as the idle limit, five minutes by default.

## Definition of Done

- The issue's six points hold, shown by tests over real TLS connections and by a comparison with a reference model over generated histories, under the race detector.
- `task verify` is green, mutation results are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
