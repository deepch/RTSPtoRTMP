# RTSPtoRTMP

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

Requires Go 1.26 or newer.

```bash
git clone https://github.com/deepch/RTSPtoRTMP
cd RTSPtoRTMP
# put the camera URL and your stream URL + key into config.json
go run .
```

Open <http://127.0.0.1:8083> to see how the pushes are going. The web
UI is embedded into the binary:

```bash
CGO_ENABLED=0 go build -o rtsptortmp .
./rtsptortmp -config /etc/rtsptortmp.json
```

Docker:

```bash
docker build -t rtsptortmp .
docker run -d --restart unless-stopped -p 8083:8083 \
  -v $PWD/config.json:/app/config.json rtsptortmp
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
      "url": "rtsp://user:password@192.168.1.10:554/Streaming/Channels/101",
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
go test -race ./...
```

The push tests publish to `ffmpeg -listen 1` acting as an RTMP server and
check what it received with `ffprobe` (skipped when ffmpeg is not
installed).

## License

MIT. Author: [deepch](https://github.com/deepch).
