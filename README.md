# SemTak

An MIT-licensed, TAK-compatible server in Go, built on [SemEngine](https://github.com/C360Studio/semengine).

SemTak is a small field server: one binary on one box, for tens of ATAK, iTAK and WinTAK clients. It is meant to sit next to [bbops](https://github.com/boxbotix/bbops), whose TAK client connects to it like any other client. It is not a replacement for the full TAK Server.

## Status

Nothing is implemented yet. The repository holds the agent harness, the build and CI gates, and a `semtak version` command. No TAK client can connect to it.

## Why another TAK server

The TAK servers we found in Go are under copyleft licences, and so are the protocol's reference implementations. The maintained community servers are Python and need a database, a message broker and a web server beside them. SemTak aims at the gap: permissive licence, one static binary, no external services.

## Planned scope

| Tier | What a client can do | Ports |
| --- | --- | --- |
| 1 | Connect over mutual TLS, see other clients, chat | 8089 |
| 2 | Enrol for a certificate, send and fetch data packages, use the protobuf stream | 8443, 8446 |
| Deferred | Data Sync missions, channels, video, federation | |

Certificates come from a small built-in certificate authority. Clients are brought on with a data package that carries the trust store and a client certificate, because QR enrolment needs a publicly trusted certificate that an offline field box does not have.

## Build and check

Needs Go (the toolchain in `go.mod` is fetched automatically), [Task](https://taskfile.dev), `jq` and npm.

```bash
task tools:install   # once: revive, ateam and openspec at their pins
task build           # bin/semtak
task verify          # lint, harness doctor, OpenSpec, tests and test-to-spec citations
```

## Contributing

Read [PROVENANCE.md](PROVENANCE.md) before opening any TAK-related source outside this repository. It says which sources may be read and which may not, so that SemTak stays MIT.

Work is done through the [ateam](https://github.com/C360Studio/ateam) harness; [AGENTS.md](AGENTS.md) is the entry point for coding agents and holds the rules and what enforces them.

## Licence

[MIT](LICENSE).
