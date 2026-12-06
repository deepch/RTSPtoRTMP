# User guide

Everything needed to run RTSPtoRTMP: install, point it at a streaming
service, read the status page and fix common problems. How it works
inside is in [architecture.md](architecture.md), the status API in
[api.md](api.md).

- [Install](#install)
- [First run without a camera](#first-run-without-a-camera)
- [Camera URLs](#camera-urls)
- [Streaming services](#streaming-services)
- [Configuration recipes](#configuration-recipes)
- [The status page](#the-status-page)
- [Running in production](#running-in-production)
- [Troubleshooting](#troubleshooting)

## Install

### Download

Archives for every release are on the
[Releases](https://github.com/deepch/RTSPtoRTMP/releases/latest) page:

| Archive | For |
|---|---|
| `linux_amd64` | Linux on x86-64 PCs and servers |
| `linux_386` | Linux on 32-bit x86 |
| `linux_arm64` | Raspberry Pi 3/4/5 with a 64-bit OS, ARM servers, most ARM NAS and TV boxes |
| `linux_armv7` | Raspberry Pi 2/3/4 with a 32-bit OS, older ARM boards |
| `linux_armv6` | Raspberry Pi Zero and 1 |
| `linux_mips`, `linux_mipsle` | MIPS routers (OpenWrt); soft float, so no FPU is needed |
| `linux_mips64`, `linux_mips64le`, `linux_riscv64`, `linux_loong64`, `linux_ppc64le`, `linux_s390x` | other Linux CPUs |
| `windows_amd64`, `windows_386`, `windows_arm64` | Windows (`.zip`) |
| `darwin_arm64`, `darwin_amd64` | macOS on Apple silicon, on Intel |
| `freebsd_*`, `openbsd_*`, `netbsd_*` | the BSDs; `freebsd_amd64` also for pfSense and OPNsense |

Each archive holds the binary, a sample `config.json`, the README and the
license. Check a download against `SHA256SUMS`:

```bash
sha256sum -c SHA256SUMS --ignore-missing
```

macOS refuses to start an unsigned program downloaded from the internet;
clear the quarantine flag once:

```bash
xattr -d com.apple.quarantine ./rtsptortmp
```

### From source

```bash
git clone https://github.com/deepch/RTSPtoRTMP
cd RTSPtoRTMP
make build
./rtsptortmp -config config.json
```

The binary has the status page inside and no dependencies; copy it
anywhere. `make dist` builds the release archives for every platform into `dist/`.

### Docker

```bash
docker run -d --name rtmp --restart unless-stopped -p 8083:8083 \
  -v $PWD/config.json:/app/config.json ghcr.io/deepch/rtsptortmp:1
```

Images: `linux/amd64`, `linux/arm64` and `linux/arm/v7`. Tags `latest`, `1`, `1.0`, `1.0.0` follow the
releases; pin a full version for reproducible deployments. To build the
image yourself: `make docker`.

Only outgoing connections are needed for the streams (RTSP to the
cameras, port 1935 or 443 to the services); port 8083 is the status
page.

## First run without a camera

[mediamtx](https://github.com/bluenviron/mediamtx) can be both the camera
and the RTMP server. Start it, publish a test picture with sound as the
"camera":

```bash
./mediamtx &
ffmpeg -re -f lavfi -i testsrc2=size=1280x720:rate=25 -f lavfi -i sine=f=440 \
  -c:v libx264 -profile:v baseline -bf 0 -g 50 -pix_fmt yuv420p \
  -c:a aac -f rtsp rtsp://127.0.0.1:8554/camera
```

push it back to mediamtx over RTMP:

```json
{
  "server": { "http_port": "127.0.0.1:8083" },
  "streams": {
    "test": {
      "url": "rtsp://127.0.0.1:8554/camera",
      "push": ["rtmp://127.0.0.1:1935/pushed"]
    }
  }
}
```

and watch the result: `ffplay rtmp://127.0.0.1:1935/pushed`. The status
page at <http://127.0.0.1:8083> shows the target as **Live**.

Without mediamtx, ffmpeg alone can receive one publish and save it:

```bash
ffmpeg -listen 1 -f flv -i rtmp://127.0.0.1:1935/live/test -c copy out.flv
```

## Camera URLs

Credentials go into the URL. Percent-encode special characters in the
password: `@` → `%40`, `:` → `%3A`, `#` → `%23`, `/` → `%2F`.

| Vendor | Main stream | Sub stream |
|---|---|---|
| Hikvision, HiLook | `rtsp://user:pass@ip:554/Streaming/Channels/101` | `.../Channels/102` |
| Dahua, Amcrest, Lorex | `rtsp://user:pass@ip:554/cam/realmonitor?channel=1&subtype=0` | `subtype=1` |
| Reolink | `rtsp://user:pass@ip:554/h264Preview_01_main` | `h264Preview_01_sub` |
| Axis | `rtsp://user:pass@ip/axis-media/media.amp` | `?resolution=640x360` |
| TP-Link Tapo | `rtsp://user:pass@ip:554/stream1` | `stream2` |
| Uniview | `rtsp://user:pass@ip:554/media/video1` | `media/video2` |
| ONVIF cameras | ask the camera: ONVIF Device Manager shows the stream URI | |

`rtsps://` works too. The certificate is verified; for a camera with a
self-signed certificate set `"insecure_tls": true` on that stream.

A webcam or a screen is not an RTSP camera. Publish it to mediamtx with
ffmpeg first (as in [First run](#first-run-without-a-camera)) and use the
mediamtx RTSP URL here.

## Streaming services

A service gives you a **server URL** and a **stream key**. A push URL is
both joined with `/`: the key is always the last path element.

| Service | Push URL | Notes |
|---|---|---|
| YouTube Live | `rtmp://a.rtmp.youtube.com/live2/KEY` or `rtmps://a.rtmps.youtube.com:443/live2/KEY` | H.264 and H.265 |
| Twitch | `rtmp://live.twitch.tv/app/KEY` | H.264; a [closer ingest server](https://help.twitch.tv/s/twitch-ingest-recommendation) lowers the delay |
| Facebook Live | `rtmps://live-api-s.facebook.com:443/rtmp/KEY` | RTMPS only, H.264 only |
| Kick, VK Video, Restream, others | the "Stream URL" from the dashboard, then `/KEY` | `rtmps://` URLs work as given |
| nginx-rtmp, SRS, mediamtx, Wowza | `rtmp://host[:1935]/app/name` | H.265 on servers with Enhanced RTMP |

The service needs a stream that is set up to go live: on YouTube, open
YouTube Studio → *Go live* → *Stream* (or create a scheduled stream and
use its key) and turn on *Auto-start* if the push should go live without
a click.

## Configuration recipes

The full key reference is in the [README](../README.md#configuration).

### One camera to several services

One RTSP session feeds every target; each target reconnects on its own:

```json
"stream": {
  "url": "rtsp://admin:pass@192.168.1.10/Streaming/Channels/101",
  "push": [
    "rtmp://a.rtmp.youtube.com/live2/KEY-1",
    "rtmp://live.twitch.tv/app/KEY-2",
    "rtmp://backup.example.com/live/cam1"
  ]
}
```

The upload is the camera bitrate times the number of targets; the status
page shows the total.

### Several cameras

Each camera is one entry in `streams`; mind the commas between entries:

```json
"streams": {
  "front-door": { "url": "rtsp://...", "push": ["rtmp://a.rtmp.youtube.com/live2/KEY-A"] },
  "garden":     { "url": "rtsp://...", "push": ["rtmp://a.rtmp.youtube.com/live2/KEY-B"] }
}
```

On YouTube each camera needs its own stream key.

### Sound

| `audio` | Camera with AAC | Camera with G.711, Opus or no sound |
|---|---|---|
| `auto` (default) | camera sound | silent AAC |
| `camera` | camera sound | no audio track |
| `silent` | silent AAC | silent AAC |
| `none` | no audio track | no audio track |

YouTube and Twitch show warnings, or refuse to go live, without an audio
track, so `auto` adds a silent one when it has to. Use `silent` to mute a
camera's microphone, and `none` for servers that only record video.

To pass the real sound of a G.711 camera, switch the camera's audio codec
to AAC (most Hikvision, Dahua and Reolink models offer it).

### H.265 cameras

H.265 is sent as Enhanced RTMP, which YouTube accepts. For Facebook, older
nginx-rtmp and other H.264-only servers, use the camera's H.264 stream:
most cameras let you choose the codec per stream, so the sub stream can
be H.264 while the main one stays H.265.

### Key frames

The services cut and play the stream at key frames and complain when
they are far apart (YouTube: "use a keyframe frequency of 4 seconds or
less"). Set the camera's I-frame interval (GOP) to twice the frame rate,
for example 50 at 25 fps. RTSPtoRTMP does not change the video, so this
is a camera setting.

### Status page only on this machine

```json
"server": { "http_port": "127.0.0.1:8083" }
```

The pushes do not depend on the page; any address works.

## The status page

<p align="center">
  <img src="img/desktop-status.jpg" alt="Status page" width="80%">
</p>

The four tiles at the top count cameras online, targets live, targets
retrying and the total upload. Below, one card per camera:

- **Header:** the camera URL (password replaced by `xxxxx`), the tracks
  the camera sends, the `audio` mode when it is not `auto`, and whether
  the camera is online.
- **One row per target**, named after the service (YouTube, Twitch,
  Facebook, …) or the host:

| State | Meaning |
|---|---|
| 🟢 **Live · for 5m** | publishing; the chips show what is sent (e.g. `H.264 1920×1080`, `silent AAC`) |
| 🟡 **Connecting** | waiting for the camera or for the RTMP server to accept the publish |
| 🔴 **Retrying** | the last attempt failed; the red box shows why. Retries come after 2, 4, 8 … 30 s |

**Bitrate** is measured over the last seconds, **Sent** counts this
connection, **Connects** counts connections since start: a number that
keeps growing means the stream keeps breaking. The stream key shows only
its last 4 characters.

The page refreshes every 2 s. "Server unreachable" in the corner means
the page lost contact with RTSPtoRTMP itself.

<p align="center">
  <img src="img/mobile-status.jpg" alt="Status page on a phone" width="32%">
</p>

## Running in production

### systemd

```ini
# /etc/systemd/system/rtsptortmp.service
[Unit]
Description=RTSPtoRTMP
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/rtsptortmp -config /etc/rtsptortmp.json
Restart=always
DynamicUser=yes

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable --now rtsptortmp
journalctl -u rtsptortmp -f
```

### Logs

```
push "garage": publishing H.264 1920×1080 + silent AAC
push "garage": dial tcp 142.250.0.1:1935: i/o timeout
stream "garage": rtsp rtsp://admin:xxxxx@192.168.1.10/...: connection refused
```

`push` lines are about the RTMP side, `stream` lines about the camera.
`"debug": true` on a stream adds the RTSP dialogue.

### Monitoring

`GET /api/streams` returns the same data as the page; see
[api.md](api.md#monitoring) for a health check that fails when a target
is not live.

### Bandwidth

Upload ≈ camera bitrate × targets. A 1080p camera at 4 Mbit/s pushed to
two services needs 8 Mbit/s of stable upload; use the camera's sub stream
or lower its bitrate if the line cannot carry it. A line that is too slow
shows as a target that keeps reconnecting with write timeouts.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| Camera stays **connecting** | wrong URL, password or port; the log line `stream "…"` has the error. Try the URL in VLC or `ffprobe` from the same machine |
| **Retrying**: `connection refused` / `i/o timeout` | wrong server or port, or a firewall blocking 1935 outgoing; try `rtmps://…:443` |
| **Retrying**: `EOF` or `connection reset` right after connecting | the server rejected the publish: wrong or expired stream key, or the stream on the service is not set up to go live |
| **Retrying**: `the camera sends no H.264 or H.265 video` | the camera sends MJPEG; switch it to H.264 |
| **Retrying**: `no packets from the camera` | the camera stopped sending for 20 s; the push restarts when it is back |
| Connects jumps on every camera reboot | expected: when the camera's resolution or codec changes, the push restarts with the new parameters |
| YouTube: "not receiving enough video" | camera bitrate below what YouTube expects for the resolution, or upload too slow (see Bandwidth) |
| YouTube: "keyframe frequency" warning | set the camera's GOP, see [Key frames](#key-frames) |
| H.265 target live here but nothing on the service | the server does not support Enhanced RTMP; use an H.264 stream |
| No sound on the service | the camera sends G.711 or Opus (replaced by silence in `auto`); switch the camera to AAC |
| Delay of 10–30 s on the service | normal for YouTube/Twitch players; choose *low latency* in the stream settings on the service |
