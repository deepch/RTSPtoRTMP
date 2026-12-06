# API

RTSPtoRTMP has one JSON endpoint, made for the status page and for
monitoring. It is read-only: targets are changed in `config.json`.

## GET /api/streams

Every camera, sorted by name, with its targets in config order.

```bash
curl -s http://127.0.0.1:8083/api/streams
```

```json
[
  {
    "name": "Lobby",
    "source": "rtsp://admin:xxxxx@192.168.1.20/stream1",
    "camera": "connected",
    "tracks": ["H.264 1280×720"],
    "audio": "auto",
    "targets": [
      {
        "url": "rtmp://a.rtmp.youtube.com/live2/••••mnop",
        "state": "live",
        "since": "2026-12-06T17:43:26.999818+03:00",
        "video": "H.264 1280×720",
        "audio": "silent AAC",
        "bytes": 23514040,
        "bitrate": 2601248,
        "sessions": 1,
        "uptime": 75
      },
      {
        "url": "rtmp://backup.example.com:1935/live2/••••0e9d",
        "state": "error",
        "error": "dial tcp 203.0.113.5:1935: connect: connection refused",
        "since": "2026-12-06T17:44:26.12+03:00",
        "bytes": 0,
        "bitrate": 0,
        "sessions": 0,
        "uptime": 0
      }
    ]
  }
]
```

### Stream

| Field | Meaning |
|---|---|
| `name` | the key in `config.json` |
| `source` | camera URL, password replaced by `xxxxx` |
| `camera` | `connected` once the camera's codecs are known, otherwise `connecting` |
| `tracks` | what the camera sends: `H.264 1920×1080`, `H.265 …`, `AAC 48 kHz`, `G.711`, `Opus`; empty while connecting |
| `audio` | the `audio` mode: `auto`, `camera`, `silent` or `none` |
| `targets` | one per `push` URL |

### Target

| Field | Meaning |
|---|---|
| `url` | push URL, stream key reduced to its last 4 characters |
| `state` | `connecting`, `live` or `error` (retrying) |
| `error` | the last error; it stays while the next attempt is connecting and is cleared when live |
| `since` | when `state` last changed (RFC 3339) |
| `video`, `audio` | what is sent on the current connection, e.g. `H.265 1280×720` and `AAC 48 kHz` or `silent AAC`; no `audio` with video only |
| `bytes` | bytes sent on the current connection |
| `bitrate` | bit/s over the last seconds; 0 when not live |
| `sessions` | connections made since start |
| `uptime` | seconds live, 0 when not live |

Responses carry `Cache-Control: no-store`. CORS: with
`cross_origin_domains` empty any origin may read the API, otherwise only
the listed ones.

## GET /

The status page. Its first render embeds the same JSON in
`<script id="initial" type="application/json">`; then it polls
`/api/streams` every 2 s.

## Monitoring

Fail when any target is not live (for cron, a container health check or
Nagios-style checks):

```bash
curl -fsS http://127.0.0.1:8083/api/streams |
  jq -e '[.[].targets[] | select(.state != "live")] | length == 0' >/dev/null
```

List the problems:

```bash
curl -s http://127.0.0.1:8083/api/streams |
  jq -r '.[] | .name as $n | .targets[] | select(.state != "live") | "\($n) \(.url): \(.state) \(.error // "")"'
```

A target that is live but whose `sessions` keeps growing is reconnecting
often; compare `sessions` between two checks.

Total upload in Mbit/s:

```bash
curl -s http://127.0.0.1:8083/api/streams | jq '[.[].targets[].bitrate] | add / 1e6'
```
