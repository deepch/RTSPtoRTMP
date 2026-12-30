[English](README.md) · **Русский** · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md)

# RTSPtoRTMP

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Руководство](doc/guide.md) · [API](doc/api.md) · [Конфигурация](config.json) · [Compose](doc/compose.yaml) · [Загрузки v1.0.0](https://github.com/deepch/RTSPtoRTMP/releases/tag/v1.0.0) (`./rtsptortmp -version`)

**Путь медиаданных** · RTSP → RTMP · H.264 / H.265 · AAC

Передавайте одну камеру нескольким получателям RTMP с независимым переподключением.

<p align="center">
  <img src="doc/img/desktop-status.jpg" alt="Status page in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-status.jpg" alt="Status page on a phone" width="22%">
</p>

## Локальный запуск · Go 1.26.0+

Используйте свой тестовый источник. Храните пароли вне рабочей копии. Запускайте по одному серверу. Перед совместным использованием замените пример адресом своего источника.

```sh
git clone https://github.com/deepch/RTSPtoRTMP.git
cd RTSPtoRTMP
go run . -config config.json
```

### Конфигурация · [config.json](config.json)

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

Проверьте адрес назначения и битрейт на странице состояния.

<http://127.0.0.1:8083/> · [API](doc/api.md) `GET /api/streams`

### Docker Compose · Linux

Соберите образ локально. Пример Compose использует сеть хоста в Linux. Работайте в частной сети.

```sh
docker compose -f doc/compose.yaml up --build
```

```sh
docker pull ghcr.io/deepch/rtsptortmp:1.0.0
docker image inspect --format '{{index .RepoDigests 0}}' ghcr.io/deepch/rtsptortmp:1.0.0
curl -fsS http://127.0.0.1:8083/api/streams
```

В контейнере локальный адрес ведёт в сам контейнер. Для источника на хосте укажите доступный адрес в отдельной копии конфигурации.

### Разработка

```sh
go test -short ./...
python3 .github/check_docs.py
```

Связанные проекты · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
