[English](README.md) · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · **Deutsch** · [Français](README.fr.md)

# RTSPtoRTMP

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Anleitung](doc/guide.md) · [API](doc/api.md) · [Konfiguration](config.json) · [Compose](doc/compose.yaml) · [Downloads v1.0.0](https://github.com/deepch/RTSPtoRTMP/releases/tag/v1.0.0) (`./rtsptortmp -version`)

**Medienfluss** · RTSP → RTMP · H.264 / H.265 · AAC

Senden Sie eine Kamera an mehrere RTMP-Ziele mit unabhängiger Wiederverbindung.

<p align="center">
  <img src="doc/img/desktop-status.jpg" alt="Status page in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-status.jpg" alt="Status page on a phone" width="22%">
</p>

## Lokaler Start · Go 1.26.0+

Verwenden Sie eine eigene Testquelle. Speichern Sie Zugangsdaten außerhalb des Repositorys. Starten Sie jeweils nur einen Server. Ersetzen Sie die Beispieladresse vor der Freigabe durch Ihre eigene Quelle.

```sh
git clone https://github.com/deepch/RTSPtoRTMP.git
cd RTSPtoRTMP
go run . -config config.json
```

### Konfiguration · [config.json](config.json)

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

[MediaMTX](https://github.com/bluenviron/mediamtx) + FFmpeg · localhost

```sh
ffmpeg -re -f lavfi -i testsrc2=size=640x360:rate=25 -c:v libx264 -bf 0 -g 25 -f rtsp -rtsp_transport tcp rtsp://127.0.0.1:8554/demo
```

Prüfen Sie Ziel und Bitrate auf der Statusseite.

<http://127.0.0.1:8083/> · [API](doc/api.md) `GET /api/streams`

### Docker Compose · Linux

Bauen Sie das Image lokal. Das Compose-Beispiel nutzt unter Linux das Hostnetzwerk. Verwenden Sie ein privates Netz.

```sh
docker compose -f doc/compose.yaml up --build
```

```sh
docker pull ghcr.io/deepch/rtsptortmp:1.0.0
docker image inspect --format '{{index .RepoDigests 0}}' ghcr.io/deepch/rtsptortmp:1.0.0
curl -fsS http://127.0.0.1:8083/api/streams
```

Im Container verweist die Loopback-Adresse auf den Container selbst. Für eine Quelle auf dem Host tragen Sie eine erreichbare Adresse in eine private Konfigurationskopie ein.

### Entwicklung

```sh
go test -short ./...
python3 .github/check_docs.py
```

Verwandte Projekte · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
