**English** · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md)

# RTSPtoRTMP

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Guide](doc/guide.md) · [API](doc/api.md) · [Configuration](config.json) · [Compose](doc/compose.yaml) · [Downloads v1.0.0](https://github.com/deepch/RTSPtoRTMP/releases/tag/v1.0.0) (`./rtsptortmp -version`)

**Media path** · RTSP → RTMP · H.264 / H.265 · AAC

Send one camera to multiple RTMP destinations. Each reconnects independently.

Push RTSP cameras to YouTube Live, Twitch, Facebook, Kick, nginx-rtmp,
mediamtx or any other RTMP server. The camera's H.264/H.265 and AAC are
repackaged without decoding them, so a stream costs almost no CPU. One
small Go binary, no ffmpeg, with a status page that shows what each push
is doing.

<p align="center">
  <img src="doc/img/desktop-status.jpg" alt="Status page in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-status.jpg" alt="Status page on a phone" width="22%">
</p>

- **Any number of targets per camera.** One RTSP session feeds all of
  them: stream to YouTube and a backup server at once.
- **`rtmp://` and `rtmps://`** (TLS, needed by Facebook and accepted by
  YouTube).
- **H.264 and H.265.** H.265 goes out as
  [Enhanced RTMP](https://github.com/veovera/enhanced-rtmp) (`hvc1`), as
  OBS does.
- **Audio that services accept.** The camera's AAC is passed through; a
  camera without sound, or with G.711 or Opus, gets a silent AAC track,
  because YouTube and Twitch expect one. Per camera: `auto`, `camera`,
  `silent` or `none`.
- **Unattended.** Reconnects to the camera and to the RTMP server with a
  back-off, notices a stalled camera or a dead network, and republishes
  when the camera changes resolution.
- **Status page and JSON API.** Live/retrying per target, bitrate, bytes
  sent, reconnects and the last error. Stream keys and camera passwords
  are masked.

| Guide | Architecture | API |
|---|---|---|
| [install, services, recipes, troubleshooting](doc/guide.md) | [diagrams of the data flow and the push lifecycle](doc/architecture.md) | [the status JSON, monitoring examples](doc/api.md) |

## Quick start

Download the archive for your system from
[Releases](https://github.com/deepch/RTSPtoRTMP/releases/latest), unpack it, put your camera URL into
`config.json` and start it:

```bash
tar -xzf rtsptortmp_v1.0.0_linux_amd64.tar.gz
cd rtsptortmp_v1.0.0_linux_amd64
./rtsptortmp
```

Open <http://127.0.0.1:8083> to see how the pushes are going.

There are builds for Linux (x86, ARM, MIPS, RISC-V and more), Windows, macOS, FreeBSD,
OpenBSD and NetBSD ([which archive](doc/guide.md#download)).
Each binary is self-contained: the web UI is embedded, nothing else is
needed. `./rtsptortmp -version` prints the version.

Docker, for `linux/amd64`, `linux/arm64` and `linux/arm/v7`:

```bash
docker run -d --restart unless-stopped -p 8083:8083 \
  -v $PWD/config.json:/app/config.json ghcr.io/deepch/rtsptortmp:1.0.0
```

From source, with Go 1.26 or newer:

```bash
git clone https://github.com/deepch/RTSPtoRTMP
cd RTSPtoRTMP
make build        # or: go run .
./rtsptortmp -config /etc/rtsptortmp.json
```

## How it works

```mermaid
flowchart LR
    cam["camera"] -- "RTSP" --> hub["relay.Hub<br/>one session per camera"]
    hub --> p1["pusher"] -- "RTMP" --> yt["YouTube"]
    hub --> p2["pusher"] -- "RTMPS" --> fb["Facebook"]
    hub --> p3["pusher"] -- "RTMP" --> own["own server"]
    p1 & p2 & p3 -. "status" .-> ui["status page<br/>/api/streams"]
```

1. Every camera in the config is connected at start and stays connected;
   [vdk `av/relay`](https://github.com/deepch/vdk) reconnects it when it
   drops.
2. Each push target has its own pusher. It waits for the camera, connects
   to the RTMP server, and sends the stream from the next key frame with
   timestamps starting at zero.
3. If the server refuses or the connection breaks, the pusher waits (2 s,
   doubling up to 30 s) and starts again. Other targets are not affected.

| Package | Job |
|---|---|
| `internal/config` | `config.json`: parse, defaults, validation, masking secrets |
| `internal/push` | one RTMP publish: audio plan, silent AAC, retries, status |
| `internal/server` | status page and `GET /api/streams` |
| vdk `av/relay` | RTSP sessions, reconnects, fan-out |
| vdk `format/rtmp` | RTMP/RTMPS client, Enhanced RTMP for H.265 |

## Configuration

```json
{
  "server": {
    "http_port": ":8083",
    "cross_origin_domains": []
  },
  "streams": {
    "garage": {
      "url": "rtsp://127.0.0.1:554/Streaming/Channels/101",
      "push": [
        "rtmp://a.rtmp.youtube.com/live2/xxxx-xxxx-xxxx-xxxx-xxxx",
        "rtmps://live-api-s.facebook.com:443/rtmp/FB-xxxxxxxx"
      ],
      "audio": "auto",
      "udp": false,
      "insecure_tls": false,
      "debug": false
    }
  }
}
```

| Key | Meaning |
|---|---|
| `http_port` | listen address of the status page, `:8083` or `127.0.0.1:8083` |
| `cross_origin_domains` | origins allowed to read `/api/streams` from other sites (CORS). Empty: any origin |
| `url` | `rtsp://` or `rtsps://` camera URL. Percent-encode special characters in the password (`@` → `%40`). Vendor URLs: [guide](doc/guide.md#camera-urls) |
| `push` | RTMP targets: the server URL and the stream key as the last path element. Service URLs: [guide](doc/guide.md#streaming-services) |
| `audio` | `auto` (default): camera AAC, otherwise silence. `camera`: camera AAC, otherwise no audio track. `silent`: always silence. `none`: video only |
| `udp` | ask the camera for RTP over UDP instead of TCP |
| `insecure_tls` | `rtsps://`: accept the camera's self-signed certificate |
| `debug` | log the RTSP dialogue |

Config files of earlier versions still work: `"broadcast": {"enable":
true, "url": "rtmp://..."}` is added to `push`, and `on_demand` is
ignored (a pushed camera is always connected). Unknown keys are reported
at start-up. `-config path` selects the file.

## Endpoints

| Request | Answer |
|---|---|
| `GET /` | the status page |
| `GET /api/streams` | every camera with its tracks and every target's state as JSON |

Details and monitoring examples: [doc/api.md](doc/api.md). The page shows
no secrets, but it does show camera addresses and stream names; bind it
to `127.0.0.1` or put it behind a proxy with authentication on a public
server.

## Limitations

- **Codecs.** Video: H.264, H.265. Audio sent: AAC (camera's or silent).
  G.711 and Opus from the camera are replaced by silence; MJPEG cameras
  are not supported. H.265 needs a server that understands Enhanced RTMP
  (YouTube, ffmpeg 6.1+, mediamtx, SRS 6+); Facebook and older
  nginx-rtmp take H.264 only, so use the camera's H.264 stream for them.
- **No transcoding.** The service gets the camera's resolution, bitrate
  and key frame interval. YouTube warns when key frames are more than 4 s
  apart: set the camera's I-frame interval (GOP) to 2× the frame rate.
- **RTMP out only.** It does not accept RTMP publishes and does not
  serve viewers; for watching in a browser see
  [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) or
  [RTSPtoHLS](https://github.com/deepch/RTSPtoHLS).

## Development

```bash
make check        # gofmt, go vet, tests with the race detector
make dist         # release archives for every platform in dist/
make help         # all targets
```

The push tests publish to `ffmpeg -listen 1` acting as an RTMP server and
check what it received with `ffprobe` (skipped when ffmpeg is not
installed).

Publish a GitHub release for a version tag such as `v1.2.3`. The
Release workflow tests, builds the archives for every platform, attaches
them with `SHA256SUMS` to a GitHub release and pushes the Docker image
to `ghcr.io/deepch/rtsptortmp` (tags `1.2.3`, `1.2`, `1`, `latest`).

## License

MIT. Author: [deepch](https://github.com/deepch).

## Local setup · Go 1.26.0+

Use a test source you control. Keep credentials outside the checkout. Run one server at a time. Replace the example address with your own source before sharing this service.

```sh
git clone https://github.com/deepch/RTSPtoRTMP.git
cd RTSPtoRTMP
go run . -config config.json
```

### Local sample · [config.json](config.json)

```json
{
  "server": {
    "http_port": ":8083"
  },
  "streams": {
    "camera": {
      "url": "rtsp://127.0.0.1:8554/demo",
      "push": [
        "rtmp://127.0.0.1:1935/output"
      ]
    }
  }
}
```

Start [MediaMTX](https://github.com/bluenviron/mediamtx) on the same host, then run this synthetic publisher in a separate terminal. Stop it with Ctrl+C.

```sh
ffmpeg -re -f lavfi -i testsrc2=size=640x360:rate=25 -c:v libx264 -bf 0 -g 25 -f rtsp -rtsp_transport tcp rtsp://127.0.0.1:8554/demo
```

Check the destination and bitrate on the status page.

<http://127.0.0.1:8083/> · [API](doc/api.md) `GET /api/streams`

### Docker Compose · Linux

Build the image locally. The Compose example uses host networking on Linux. Use a private network.

```sh
docker compose -f doc/compose.yaml up --build
```

```sh
docker pull ghcr.io/deepch/rtsptortmp:1.0.0
docker image inspect --format '{{index .RepoDigests 0}}' ghcr.io/deepch/rtsptortmp:1.0.0
curl -fsS http://127.0.0.1:8083/api/streams
```

For a repeatable deployment, use the printed repository digest as the image reference.

In a container, loopback points to the container. For a source on the host, use a reachable address in a private copy of the configuration.

### Verify the checkout

```sh
go test -short ./...
python3 .github/check_docs.py
```

Related projects · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
