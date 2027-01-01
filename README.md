# SemTak

An MIT-licensed, TAK-compatible server in Go, built on [SemEngine](https://github.com/C360Studio/semengine).

SemTak is a small field server: one binary on one box, for tens of ATAK, iTAK and WinTAK clients. It is meant to sit next to [bbops](https://github.com/boxbotix/bbops), whose TAK client connects to it like any other client. It is not a replacement for the full TAK Server.

## Status

`semtak run` starts SemEngine and its message store in one process, `semtak ca` creates a certificate authority, and `semtak user` issues client certificates from it. The server listens for TAK clients on port 8089 and admits those with a certificate from that authority. It passes positions, markers and chat between them and answers their pings. It does not yet show a client that connects what was sent before, or tell the others when one leaves (#12). No real TAK client has been tried.

## Run it

Linux and macOS only for now.

Create the [authority](#certificates) first: without one, `run` stops with an error.

```bash
semtak validate -config semtak.json   # check a configuration; starts nothing
semtak run -config semtak.json        # serve until SIGINT or SIGTERM
```

| Flag | Meaning |
| --- | --- |
| `-config` | A SemEngine configuration file. Without it, built-in settings apply ([`internal/host/default.json`](internal/host/default.json)). The file's settings apply at every start; there is no need to raise its `version`. What it leaves out of the `service-manager` and `metrics` services keeps the built-in value, and the TAK listener is on unless the file turns it off. `SEMENGINE_PLATFORM_*` and `SEMENGINE_NATS_URLS` variables are refused, because they would override the file. |
| `-data-dir` | Where the built-in NATS server keeps its store (default `.semtak`). One `semtak` at a time can use it. |
| `-nats-url` | Use your own NATS server, with JetStream, instead of the built-in one. |

`http://127.0.0.1:8070/readyz` answers 200 once everything has started. Set `http_host` and `http_port` in the file to move it.

**TAK listener.** To change a setting, name the listener in the file; what you leave out keeps its default. `"enabled": false` turns it off. `validate` does not check that the authority exists.

```json
"components": {"tak-stream": {"type": "gateway", "name": "tak-stream", "enabled": true, "config": {"port": 8089}}}
```

| Setting | Default | Meaning |
| --- | --- | --- |
| `host`, `port` | `0.0.0.0`, `8089` | The address to listen on. `0.0.0.0` is every IPv4 address; `::` adds IPv6. |
| `ca_dir` | `.semtak/ca` | The authority's directory. `-data-dir` does not move it. |
| `max_connections` | `500` | The next one is turned away. |
| `max_event_bytes` | `65536` | A longer event is dropped and the client stays connected. It cannot be raised: ATAK would lose such an event. |
| `idle_timeout` | `5m` | A client that completes no event for this long is disconnected. Below `3m`, that hits ATAK devices standing still. |
| `queue_events` | `1000` | Events waiting for one client. A client that reads too slowly loses its oldest. |

**Who gets a message.** A message goes to every other connected client, or only to those it is addressed to, by callsign or device id.

- A client can be addressed once it has sent its own position with a network address. bbops sends none, so it sees everything but cannot be addressed.
- If two clients use one callsign, both get what is sent to it. The server does not tie callsigns to certificates: anyone you admit can use a teammate's.
- Chat that reaches nobody comes back to its sender marked as failed. What ATAK then shows is not confirmed. Anything else that reaches nobody is dropped without notice, and so is a message addressed only to a group or a mission, which SemTak does not support. A device that lost its connection unnoticed counts as reached for up to `idle_timeout`.

**Power loss.** The built-in server forces every write to disk before it confirms it (`sync_interval: always` in NATS terms). A field box loses power without warning, and with the NATS default a power cut can lose confirmed writes and leave the graph wrong with no sign. The price is slower writes, most of all on SD cards. On your own server, set this and `max_pending: 536870912` yourself; SemEngine's [power-loss page](https://github.com/C360Studio/semengine/blob/v0.1.0-beta.3/docs/power-loss.md) explains both.

## Certificates

TAK clients and the server prove themselves with certificates from a private authority. Create it once:

```bash
semtak ca init -host 10.1.2.3                       # every address or name bbops connects to
semtak ca export-root -out /media/usb/semtak-root.pem   # move the root key off the box
semtak ca server -host 10.1.2.4                     # later: new address, or before two years are up
```

`init` writes to `.semtak/ca` (change it with `-dir`) and refuses a directory that exists. **Keep the exported `semtak-root.pem` offline and locked away: it is not encrypted.** Deleting `root.pem` does not wipe a flash card; to keep the root key off the box entirely, run `init` on another computer and copy everything except `root.pem`.

| Ends | When | What to do |
| --- | --- | --- |
| Server certificate | At most two years after it is issued | `semtak ca server` with every address again, then restart the server. Clients need nothing new. Nothing reminds you; the command prints the date. |
| A client certificate | At most two years after it is issued | `semtak user renew`, then put the new files on the device. Nothing reminds you; `semtak user list` shows the dates. |
| The whole authority | Ten years after `init` | Run `init` in a new directory and bring every client on again. |

If `issuing.pem` is stolen, start again with a new authority: whoever holds it can issue certificates in its name.

### Client certificates

```bash
semtak user add alice            # files for ATAK, iTAK or WinTAK
semtak user add bbops -pem       # PEM files, for bbops
semtak user renew alice          # another certificate: before two years are up, or for another device
semtak user cancel alice         # a lost device: cancels all of alice's certificates
semtak user list                 # who has what, until when, and what is cancelled
```

Each command prints where it put the files: a folder per certificate under `.semtak/ca/users`. Copy them to the client yourself.

| Made with | Files |
| --- | --- |
| no flag | `client-<name>.p12` (certificate and private key) and `truststore.p12` (the authority). The password of both is `atakatak`. Everyone knows it, so **treat `client-<name>.p12` as you would an unlocked key.** |
| `-pem` | `cert.pem`, `key.pem` (the private key, not encrypted) and `ca.pem` (the authority) |

No real TAK client has been tried with these files yet.

A user name is 1 to 64 letters, digits, dots, hyphens and underscores, starting with a letter or digit. It is the identity the server sees, not the callsign on the map. `Alice` and `alice` cannot both exist; to renew or cancel, type the name as it was added.

**Lost device.** `cancel` cannot be undone, but the user stays: `renew` gives them a new certificate. To keep a user's other devices working, cancel one certificate with `-serial`, as `list` prints it. The list does not know which device holds which certificate. If `cancel` reports a failure, run it again. A running server refuses the certificate from then on and cuts off a device that is connected within about ten seconds. If it cannot read a record, it refuses new connections with that certificate, keeps those already open, and logs it.

**Backups and moves.** The folder `users` is the record of who may connect: the server refuses a certificate that is not in it. Take it along when you move the authority or issue on another computer. Restoring an old backup brings back what was cancelled since, so cancel again after a restore.

Setup uses the box's clock. Check the dates it prints.

### Files for ATAK, iTAK and WinTAK

```bash
semtak package alice -client atak -host 10.1.2.3   # writes alice-atak.zip here; or itak, wintak
```

One zip gives the app the authority to trust, the user's certificate and the connection settings. Copy it to the device and import it there as a data package. `-host` takes one name or IPv4 address; the apps' settings cannot hold an IPv6 address. `-port` is 8089 unless you change it.

**The file holds the user's private key, and its password does not protect it.** Delete your copies once the device is connected. If one is lost, cancel the certificate with the command that `semtak package` printed.

**No layout has been tried on a real device yet.** ATAK's follows what its own import code is recorded as accepting. iTAK's and WinTAK's are put together from other servers and guides that partly disagree.

It uses the user's newest certificate that is not cancelled, is in date and was not made with `-pem`. If that one's files are missing or damaged, nothing is written and the message says what to do.

**A second device** needs its own certificate, or you cannot cancel one without the other. Run `semtak user renew alice`, then `semtak package`, and compare the two serial numbers printed. If they differ, do not hand the file over: it holds another device's certificate.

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
