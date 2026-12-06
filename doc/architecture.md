# Architecture

How RTSPtoRTMP moves a camera's packets to RTMP servers. For running it
see the [guide](guide.md); for the status JSON see [api.md](api.md).

## Components

```mermaid
flowchart LR
    subgraph rtsptortmp
        cfg["internal/config<br/>config.json"]
        hub["vdk av/relay Hub"]
        subgraph pushers["internal/push"]
            pa["Pusher<br/>camera A → YouTube"]
            pb["Pusher<br/>camera A → backup"]
            pc["Pusher<br/>camera B → Twitch"]
        end
        srv["internal/server<br/>status page, /api/streams"]
    end
    camA["camera A"] -- "RTSP" --> hub
    camB["camera B"] -- "RTSP" --> hub
    cfg --> hub & pushers
    hub -- "Viewer" --> pa & pb & pc
    pa -- "RTMP" --> yt["YouTube"]
    pb -- "RTMP" --> bk["own server"]
    pc -- "RTMP" --> tw["Twitch"]
    pa & pb & pc -. "Status()" .-> srv
    srv -- "HTTP" --> br["browser"]
```

- **`relay.Hub`** (vdk) owns one RTSP session per camera. Cameras are
  always on: the session is opened at start and reopened after errors.
  It caches the codec parameters and fans packets out to subscribers.
- **`push.Pusher`** is one camera → one URL. Pushers are independent: a
  wrong key on one target does not disturb the others or the camera.
- **`server`** reads `Status()` from every pusher on each request. It
  holds no state of its own.

## One push session

```mermaid
sequenceDiagram
    participant P as Pusher
    participant R as relay.Stream
    participant S as RTMP server
    P->>R: Codecs (wait up to 15 s)
    R-->>P: H.264 + AAC
    P->>P: plan: tracks to send, silent AAC?
    P->>R: Subscribe (from a key frame)
    P->>S: TCP or TLS connect, handshake
    P->>S: connect (app, fourCcList), createStream, publish (key)
    P->>S: onMetaData, sequence headers (AVC/HEVC config, AAC config)
    loop every packet
        R-->>P: packet
        P->>S: video / audio tag, time - first key frame time
    end
    Note over P,S: error, stall or codec change: close and retry
```

1. **Codecs.** The pusher waits for the camera's codec parameters. A
   camera that is down shows as *Connecting* with the camera's error.
2. **Plan.** `makePlan` picks the first H.264/H.265 track and decides the
   audio from the `audio` mode (below). A camera without video fails with
   `ErrNoVideo`.
3. **Connect.** `DialRTMP` opens `rtmp://` (TCP, port 1935) or
   `rtmps://` (TLS, port 443), runs the handshake and publishes the last
   path element as the stream name. Enhanced RTMP codecs are announced in
   `connect`, and H.265 is sent with the `hvc1` FourCC.
4. **Packets.** The first packet sent is a video key frame; its time
   becomes zero, so the server sees a stream starting at 0 no matter how
   long the camera has been connected. Audio before it is dropped.
5. **Stop.** The connection is closed gracefully (write side first, then
   whatever the server sent is drained) so the server keeps the end of
   the stream.

## States and retries

```mermaid
stateDiagram-v2
    [*] --> connecting
    connecting --> live: publish accepted, header sent
    connecting --> error: no camera, dial or publish failed
    live --> error: write failed, no packets 20 s
    live --> connecting: codec change (immediately)
    error --> connecting: after 2, 4, 8 … 30 s
```

| Event | Detection | Reaction |
|---|---|---|
| RTMP server down, wrong key | dial or publish error, or EOF | retry with back-off, 2 s doubling to 30 s |
| network dead while live | every write has a 15 s deadline | error, retry |
| camera stops sending | no packet for 20 s (`ErrNoPackets`) | error, retry; the relay reconnects the camera meanwhile |
| camera changes resolution or codec | the viewer's codec generation changes and the parameters differ | republish at once with new headers (`ErrCodecsChanged`) |
| a session ran longer than 30 s, then failed | | the back-off starts again at 2 s |

## Audio

```mermaid
flowchart TD
    m{"audio mode"} -- "none" --> v["video only"]
    m -- "silent" --> s["silent AAC"]
    m -- "auto / camera" --> a{"camera has AAC?"}
    a -- "yes" --> c["camera AAC, passed through"]
    a -- "no, auto" --> s
    a -- "no, camera" --> v
```

The silent track is a pre-encoded AAC-LC frame (mono, 44.1 kHz, 1024
samples) repeated so that its timestamps follow the video: before each
video packet the pusher sends every silent frame due up to that time.
Services see continuous audio even though nothing is encoded. With
`silent` and `none` the relay does not set up the camera's audio track at
all.

## What the status page reads

`Status()` is a copy taken under the pusher's lock:

- `state`, `since`, `error`: changed by the run loop.
- `bytes`: bytes written on this connection (`rtmp.Conn.TxBytes`).
- `bitrate`: from samples of `bytes` taken every second, over the last
  few seconds.
- `sessions`: connections made, including failed publishes.

The camera's tracks come from `relay.Stream.Codecs` called with an
already-cancelled context, which returns the cached codecs or nothing,
so the page never waits for a camera.

## Secrets

Stream keys and camera passwords live in `config.json` only. Everything
that leaves the process goes through masking:

- `config.Redact` for URLs on the page, in the API and in log lines:
  `rtsp://admin:xxxxx@…`, `rtmp://…/live2/••••mnop`.
- `push.scrub` for error texts, in case a library or a server echoes the
  URL back.
- vdk `av/relay` masks the camera password in its own errors.

## Dependencies

| Module | Used for |
|---|---|
| `github.com/deepch/vdk` `av/relay` | RTSP client sessions, reconnects, fan-out |
| `github.com/deepch/vdk` `format/rtmp`, `format/flv` | RTMP/RTMPS client, FLV tags, Enhanced RTMP |
| Go standard library | HTTP server, templates, JSON |

The page is plain HTML with a little JavaScript and Tailwind CSS built
into `web/static/css/app.css`; it loads nothing from the internet.
