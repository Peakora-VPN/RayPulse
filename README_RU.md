# RayPulse

[![CI](https://github.com/Peakora-VPN/RayPulse/actions/workflows/ci.yml/badge.svg)](https://github.com/Peakora-VPN/RayPulse/actions/workflows/ci.yml)
[![GitHub Release](https://img.shields.io/github/v/release/Peakora-VPN/RayPulse)](https://github.com/Peakora-VPN/RayPulse/releases)
[English](README.md)

RayPulse — форк [Xray Checker](https://github.com/kutovoys/xray-checker). Он проверяет доступность прокси через встроенный Xray-core и отдаёт результаты в Prometheus, веб-панель и REST API.

## Возможности

- VLESS, VMess, Trojan, Shadowsocks, Hysteria 2, SOCKS, HTTP и WireGuard.
- Плановые проверки и обновление подписок по URL. Также поддерживаются Xray JSON, отдельные ссылки, локальные файлы и каталоги.
- Метрики Prometheus, Pushgateway, статусные эндпоинты для мониторинга и Basic Auth.
- Публичная страница статуса, настройка веб-интерфейса и автоматическая загрузка GeoIP и GeoSite.

## Быстрый запуск в Docker

Задайте `SUBSCRIPTION_URL` в локальном файле `.env`. Соберите образ и запустите RayPulse.

```bash
docker build -t raypulse:local .
docker run -d --name raypulse --env-file .env -p 127.0.0.1:2112:2112 \
  -v raypulse-geo:/app/geo raypulse:local
```

Панель доступна на `http://localhost:2112/`, метрики на `/metrics`, проверка доступности на `/health`. После публикации образа замените `raypulse:local` на `<dockerhub-namespace>/raypulse:<release-tag>`.

Чтобы повторять неудачные проверки, добавьте эти настройки в `.env` перед созданием контейнера.

```dotenv
PROXY_CHECK_RETRIES=2
PROXY_CHECK_RETRY_INTERVAL=2s
```

У каждого узла будет до трёх попыток за проверку с паузой в две секунды перед повтором. После первого успеха проверка завершается. По умолчанию повторы отключены (`0`), а задержка равна `2s`. Чтобы повторять сразу, укажите `0s`. Панель, поле `attempts` в API прокси и метрика Prometheus `xray_proxy_check_attempts` показывают число попыток в последней завершённой проверке, включая первую попытку.

Для замера задержки через Xray укажите `PROXY_CHECK_METHOD=proxy` для GET или `proxy-head` для HEAD. В `PROXY_PING_URL` задайте HTTP(S)-адрес, отвечающий кодом 2xx, например `https://cp.cloudflare.com/generate_204`.

| `PROXY_PING_MODE` | Что измеряется |
| --- | --- |
| `default` | Время до первого байта единственного запроса на новом соединении. |
| `double` | Время до первого байта второго запроса на новом соединении. |
| `keepalive` | Время до первого байта второго запроса на том же соединении. Сервер должен поддерживать его повторное использование. |

`PROXY_TIMEOUT` задаёт таймаут всей попытки в секундах. При повторе заново выполняется выбранный режим. Прогревочный запрос входит в ту же попытку.

`PROXY_CHECK_METHOD=tcp` измеряет время подключения к TCP-порту узла, а `PROXY_CHECK_METHOD=icmp` — время ответа на ICMP Echo. Оба замера идут напрямую от RayPulse. Для проверки трафика через туннель выбирайте пинг через прокси, особенно для UDP-транспортов вроде Hysteria 2 и WireGuard. Если Docker на Linux запрещает открыть ICMP-сокет, при создании контейнера разрешите его для группы приложения через `--sysctl "net.ipv4.ping_group_range=1000 1000"`.

## Переход с Xray Checker

- Замените имя бинарника или образа на `raypulse`. Существующие переменные окружения, пути API и запросы Prometheus к `xray_proxy_*` подходят для RayPulse.
- Если панель подписок выдаёт данные только старому клиенту, задайте `SUBSCRIPTION_USER_AGENT=Xray-Checker`.
- Xray-core 26.11.9 отклоняет публичные VLESS-узлы без TLS, REALITY или шифрования VLESS. Для TLS требуется корректная проверка сертификата.
- Контейнер работает от UID `1000`. Для кеша GeoIP и GeoSite подключите именованный том к `/app/geo`. При использовании каталога хоста дайте UID `1000` право записи в него. Локальные подписки можно подключить отдельным томом в режиме `:ro`. Для первой загрузки геофайлов контейнеру нужен доступ к GitHub.

## Публикация из форка

1. Во вкладке **Actions** репозитория включите workflows. Проверьте, что политика организации разрешает действия из `.github/workflows/`.
2. Создайте репозиторий `raypulse` в Docker Hub. В **Settings → Secrets and variables → Actions** задайте переменную `DOCKERHUB_NAMESPACE` с именем аккаунта или организации, а также секреты `DOCKERHUB_USERNAME` и `DOCKERHUB_TOKEN` с правом записи образа. Для синхронизации описания нужен отдельный `DOCKERHUB_DESCRIPTION_TOKEN` с правами read/write/delete и пользователь с ролью Admin в Docker Hub-репозитории.
3. Поставьте тег вроде `v0.1.0` на проверенный коммит и отправьте его в `origin`. GoReleaser публикует архивы в [GitHub Releases](https://github.com/Peakora-VPN/RayPulse/releases) через встроенный `GITHUB_TOKEN`. При заданном `DOCKERHUB_NAMESPACE` workflow собирает Linux-образы amd64 и arm64. Стабильный тег обновляет `:latest`, prerelease получает отдельный тег. Для развёртывания используйте конкретный тег.

## Участие в проекте

Перед открытием PR запустите `go test ./...`. См. [руководство](CONTRIBUTING.md) и [лицензию](LICENSE).
