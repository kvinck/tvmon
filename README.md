# tvmon

A web dashboard that monitors and analyzes the ATSC 1.0 and ATSC 3.0
broadcasts received by an HDHomeRun tuner (built against an HDHomeRun FLEX 4K).

It talks to the tuner directly over the HDHomeRun control protocol (TCP 65001)
and its HTTP API, so the host needs no libhdhomerun or other runtime
dependencies. History is kept in a local SQLite file. The result is a single
static binary with the web UI embedded.

## Requirements

- An HDHomeRun tuner on the same LAN. ATSC 3.0 features need a model with
  ATSC 3.0 tuners, such as the FLEX 4K. Packet capture and broadcast signaling
  need the device's DEV (beta) firmware channel.
- To build: Go 1.27+ and Node.js with npm.
- Optional: `ffmpeg` on the tvmon host for watching channels in the browser.

## Quick start

```sh
make build
./tvmon -device <hdhomerun-ip>
```

Open `http://localhost:8080`. The first start runs a band scan to find every
transmitter you receive, then surveys them every 15 minutes.

The dashboard has these tabs:

- **Stations**: every transmitter, with its health, signal history and
  per-station analysis.
- **Band scan**: signal power and SNR across every RF channel. You can also
  start a new scan here.
- **Aim antenna**: once-a-second readings from one transmitter for antenna
  alignment.
- **Map**: transmitter sites on a street map and on a bearing and distance plot.
- **Lineup**: the device's channel lineup mapped to RF channels.
- **Watch**: a browser preview of any scanned channel.

## What it does

- **Band scan**: probes every US broadcast RF channel (2–36) for an ATSC 1.0
  (8VSB) lock, then an ATSC 3.0 lock, recording signal power and SNR per
  channel. Locked channels become monitored transmitters along with their
  TSID/BSID and their service table (virtual channel, name, DRM flag). A scan
  runs automatically on first start and on demand.
- **Survey**: every interval (default 15 minutes), each known transmitter is
  tuned for a few seconds and its signal power, SNR, symbol error quality,
  demodulated payload rate and, for ATSC 3.0, each PLP's decode status are
  stored.
- **Health**: a sample is _good_ when everything decodes cleanly, _degraded_
  with symbol errors or when only some ATSC 3.0 PLPs decode, and _failed_ with
  no lock or no decodable PLP. ATSC 3.0 can report physical-layer lock while no
  PLP decodes, so PLP status decides 3.0 health.
- **Analysis per transmitter**: SNR and signal history with decode health,
  24-hour clean-decode rate, PLP modulation and coding with the SNR range in
  which each PLP has been observed to fail and to decode, and the decoded
  ATSC 3.0 L1-Basic signaling (FFT size, guard interval, pilot pattern,
  subframes).
- **Packet capture** (DEV firmware): downloads an ALP or IPv4 packet capture
  of an ATSC 3.0 PLP selection for Wireshark.
- **Transport stream** (ATSC 1.0): captures the full RF multiplex for eight
  seconds during each successful survey visit or on demand from the station
  page. The latest capture shows program and stream PIDs, MPEG-2 video and AC-3
  audio format details, caption signaling, measured bandwidth by program and
  PID (including null packets), and continuity, transport, and table CRC
  errors observed in the capture.
- **Broadcast signaling** (DEV firmware): each survey captures a few seconds
  of every decodable ATSC 3.0 PLP selection and decodes its low level
  signaling: the service list with delivery protocol and DRM, hidden and
  broadband-only flags, system time, signing certificates and their expiry,
  and datacasts, along with the bitrate each service and datacast uses.
- **Signal map**: a diagram of how each ATSC 3.0 RF channel carries its PLP
  selections and how each selection carries services and datacasts.
- **Aim**: dedicates one tuner to a transmitter and reads it every second for
  antenna alignment.
- **Transmitter map**: places each transmitter at its licensed site from the
  FCC's public LMS database, on an OpenStreetMap street map and on a bearing
  and distance plot around your antenna, with each station's health, signal,
  power and antenna height. The tvmon host downloads the FCC data (about
  66 MB) from fcc.gov when asked on the Map tab, and the browser loads map
  tiles from openstreetmap.org. Set your antenna's location by clicking the
  map. Matching uses the RF channel and the ATSC 1.0 TSID; when those leave
  several candidates the nearest wins, preferring ATSC 3.0 licensees for 3.0
  transmitters since BSIDs are not registered with the FCC.
- **Tuners and lineup**: live state of every tuner, including which client is
  using it, and the device lineup cross-referenced to RF channels.
- **Watch**: plays any channel of a scanned transmitter in the browser as a
  480p preview, transcoded with ffmpeg. ATSC 3.0 audio is AC-4, which stock
  ffmpeg cannot decode, so 3.0 channels play without sound unless the
  configured ffmpeg has an AC-4 decoder. DRM-protected channels cannot be
  played.

## Sharing tuners with a DVR

tvmon only uses a tuner that is idle, and it holds the tuner's lockkey while
measuring. Band scans and surveys spread their work across every idle tuner
at once, so while one runs, other clients may find no tuner free; an aim
session uses one more until stopped. If every suitable tuner is busy, the
transmitter is skipped for that survey rather than recorded as a failure.
Watching a channel uses one more tuner until the player is stopped or no
browser has fetched it for 30 seconds. ATSC 3.0 can only be received on tuners
0 and 1 of the FLEX 4K (`-atsc3-tuners`).

To keep tuners free for a DVR, `-reserve-atsc1` and `-reserve-atsc3` set how
many idle tuners able to receive each standard that band scans and surveys
always leave untouched. An idle ATSC 3.0 tuner counts toward both. For example, on a FLEX 4K
`-reserve-atsc1 2 -reserve-atsc3 1` lets a DVR record an ATSC 3.0 channel and
an ATSC 1.0 channel at any moment. Aim, Watch and the on-demand capture and
refresh buttons are your own requests and use any idle tuner. A reserve equal
to the number of ATSC 3.0 tuners stops ATSC 3.0 transmitters from being
surveyed.

Locks are released on a normal stop (SIGINT/SIGTERM). If the process is
killed outright, the device keeps the tuner locked; on the next start tvmon
releases any tuner locked by its own IP address. Because the device records
only the owner's IP, run tvmon on a host (such as a dedicated LXC) where no
other program locks HDHomeRun tuners.

## Network access

tvmon talks to the HDHomeRun on your LAN. It contacts the internet only when
you ask it to download the FCC LMS database from the Map tab. The browser also
loads map tiles from openstreetmap.org when the Map tab is open. Your antenna
location is stored only in the local SQLite database.

## Build

Requires Go 1.27+ and Node.js with npm. The web UI (React, Mantine, TanStack
Query and Table) lives in `web/` and is built into `internal/web/dist/app`,
which the Go binary embeds; every `make` build target rebuilds it first.

```sh
make test          # go vet, go test, ESLint, tsc, Vitest
make build         # ./tvmon for this machine
make linux-amd64   # dist/tvmon-linux-amd64 (static, CGO disabled)
make linux-arm64   # for ARM hosts
```

## Develop

Run the Go server against the device, then the Vite dev server, which hot
reloads the UI and proxies `/api` to port 8080:

```sh
go run ./cmd/tvmon -device 10.0.0.103   # terminal 1
npm run dev                             # terminal 2, open http://localhost:5173
```

A plain `go build` without `npm run build` first produces a binary with no UI.

## Install in a Debian LXC (Proxmox)

The container needs network access to the HDHomeRun (a bridged interface on
the same LAN). Copy the binary and deploy files into the container, then:

```sh
apt install ffmpeg   # optional, for watching channels in the browser
install -m 0755 tvmon-linux-amd64 /usr/local/bin/tvmon
useradd --system --no-create-home --shell /usr/sbin/nologin tvmon
install -m 0644 deploy/tvmon.default /etc/default/tvmon   # edit TVMON_DEVICE
install -m 0644 deploy/tvmon.service /etc/systemd/system/tvmon.service
systemctl daemon-reload
systemctl enable --now tvmon
journalctl -u tvmon -f
```

Then browse to `http://<container-ip>:8080`.

## Flags

| Flag             | Default    | Meaning                                         |
| ---------------- | ---------- | ----------------------------------------------- |
| `-device`        | (required) | HDHomeRun IP address or hostname                |
| `-listen`        | `:8080`    | HTTP listen address                             |
| `-db`            | `tvmon.db` | SQLite database path                            |
| `-interval`      | `15m`      | Pause between surveys of all transmitters       |
| `-dwell`         | `5s`       | Measurement time per transmitter in a survey    |
| `-atsc3-tuners`  | `0,1`      | Tuner indexes that support ATSC 3.0             |
| `-ffmpeg`        | `ffmpeg`   | ffmpeg executable for watching channels         |
| `-reserve-atsc1` | `0`        | Idle tuners background work leaves for ATSC 1.0 |
| `-reserve-atsc3` | `0`        | Idle ATSC 3.0 tuners background work leaves     |

## License

[MIT](LICENSE)
