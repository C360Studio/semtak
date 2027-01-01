# Proposal: tak-stream-listener
Approved-by:

## Track

`design`: it adds the first `tak-stream` Requirements and changes what a default start does. Detail and options: `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **The server will not start until you have created the authority (D1).** Listening for TAK clients becomes part of the built-in settings, and of any settings file that does not mention it. Without an authority the server stops with an error naming the command that creates one, instead of running with nothing for clients to connect to. You can turn listening off in the file. The offline check cannot tell you the authority is missing, because it reads only the settings.
- **The server looks for the authority where the setup command puts it by default (D2).** If you put it elsewhere, you name that folder in the settings file. Moving the data folder does not move it.
- **Any certificate your authority issued gets in, and its name is the user's identity (D3).** One user can be connected from several devices at once. A certificate without a name is refused. As settled in #7, nothing can cancel a certificate, so one on a lost phone works until it ends. A wrong clock on the box can make good certificates look ended; the log says so for each refusal.
- **A device that stops reading stays connected and loses its oldest waiting messages, chat included (D4).** Up to 1000 messages wait for each device; the log says how many were lost. The other devices are not slowed.
- **Limits you can change in the file (D5).** At most 500 connections; the next one is turned away. A message may be at most 65,536 bytes, which cannot be raised, because the apps would lose a longer one; a longer one is dropped and the device stays connected. A device that completes no message for five minutes is disconnected. Setting that below about three minutes would disconnect ATAK devices that are standing still.
- **Stopping the server cuts every connection at once (D6).** Messages still waiting to go out are lost. ATAK reconnects by itself after about 15 seconds.

## Why

#10: nothing listens for TAK clients. Routing (#11) and replay (#12) need connections to work on.

## What Changes

1. `internal/takstream`: the `tak-stream` SemEngine component. Standard library, SemEngine and our codec only; no new dependency.
2. `internal/ca`: one new file that loads the server certificate and the authority certificates for the listener.
3. `internal/host`: register the component, and add it to the built-in settings and to files that leave it out.
4. `README.md` and the status line in `AGENTS.md`: the listener, its settings, and what does not work yet. Kept small because #20 is in flight.

## Scope & Non-Goals

- **Received messages are checked and then discarded.** Forwarding, answering pings and dropping control messages are #11; replay and disconnect notices are #12. Until #11, ATAK connects, gets no answer to its pings, drops after about 25 seconds and tries again. The README will say so.
- **Non-goals:** the protobuf stream, cancelling certificates, picking up a replaced server certificate without a restart, metrics, a separate limit for strangers who connect and prove nothing.

## Definition of Done

- The issue's six points hold, shown by tests over real TLS connections under the race detector.
- `task verify` is green, mutation results and an OpenSSL client run against the built binary are recorded on the pull request, and a not-weaker Codex or Gemini review approves.
