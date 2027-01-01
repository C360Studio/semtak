# Proposal: tak-stream-listener
Approved-by:
Judged-by: codex (gpt-6.3-astra, medium) sha256:eabc652865c9

## Track

`design`: it adds the first `tak-stream` Requirements and changes what a default start does. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **The server will not start until you have created the authority (D1).** Listening for TAK clients becomes part of the built-in settings, and of any settings file that does not mention it. Without an authority the server stops with an error naming the command that creates one, instead of running with nothing for clients to connect to. You can turn listening off in the file. The offline check cannot tell you the authority is missing, because it reads only the settings.
- **The server looks for the authority where the setup command puts it by default (D2).** If you put it elsewhere, you name that folder in the settings file. Moving the data folder does not move it.
- **A certificate gets in if your authority issued it, still has its record and has not cancelled it; its name is the user's identity (D3).** One user can be connected from several devices at once. If the record cannot be read, a new connection is refused, so an authority moved to another box must bring its user records along. A wrong clock on the box can make good certificates look ended; the log gives the reason for each refusal.
- **A cancelled phone is cut off within about ten seconds, without a restart (D7).** This carries out your choice on #8: "certificates must be cancellable in M1". The server looks at every open connection's record every ten seconds, and refuses a cancelled certificate each time it tries to connect. Until it is cut off, the phone still sends and receives. If a record cannot be read, for instance on a failing disk, devices already connected stay connected and the log says so; a phone cancelled at that moment stays until the record can be read again.
- **A device that stops reading stays connected and loses its oldest waiting messages, chat included (D4).** Up to 1000 messages wait for each device; the log says how many were lost. The other devices are not slowed.
- **Limits you can change in the file (D5).** At most 500 connections; the next one is turned away. A message may be at most 65,536 bytes, which cannot be raised, because the apps would lose a longer one; a longer one is dropped and the device stays connected. A device that completes no message for five minutes is disconnected. Setting that below about three minutes would disconnect ATAK devices that are standing still.
- **Stopping the server cuts every connection at once (D6).** Messages still waiting to go out are lost. ATAK reconnects by itself after about 15 seconds.

## Why

#10: nothing listens for TAK clients. Routing (#11) and replay (#12) need connections to work on.

## Depends on

PR #20 (#8), which merges first: it adds the cancel command, the record and the check this change calls. No code is written here before that.

## What Changes

1. `internal/takstream`: the `tak-stream` SemEngine component, which asks #8's check at every connection and every ten seconds after. Standard library, SemEngine and our codec only; no new dependency.
2. `internal/ca`: one new file that loads the server certificate and the authority certificates for the listener.
3. `internal/host`: register the component, and add it to the built-in settings and to files that leave it out.
4. `README.md` and the status line in `AGENTS.md`: the listener, its settings, and what does not work yet. Kept small because #20 is in flight.

## Scope & Non-Goals

- **Received messages are checked and then discarded.** Forwarding, answering pings and dropping control messages are #11; replay and disconnect notices are #12. Until #11, ATAK connects, gets no answer to its pings, drops after about 25 seconds and tries again. The README will say so.
- **Non-goals:** the protobuf stream, the cancel command and its record (#8), disconnecting a device whose certificate reaches its end date while it is connected, picking up a replaced server certificate without a restart, metrics, a separate limit for strangers who connect and prove nothing.

## Definition of Done

- The issue's six points hold, and a cancelled certificate is refused and cut off while the server runs, shown by tests over real TLS connections under the race detector.
- `task verify` is green, mutation results and an OpenSSL client run against the built binary are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
