# RayPulse

[![CI](https://github.com/Peakora-VPN/RayPulse/actions/workflows/ci.yml/badge.svg)](https://github.com/Peakora-VPN/RayPulse/actions/workflows/ci.yml)
[![GitHub Release](https://img.shields.io/github/v/release/Peakora-VPN/RayPulse)](https://github.com/Peakora-VPN/RayPulse/releases)
[Русский](README_RU.md) · [Documentation](docs/README.md)

RayPulse is a fork of [Xray Checker](https://github.com/kutovoys/xray-checker). It checks proxy reachability with embedded Xray-core and reports results through Prometheus, a web dashboard, and a REST API.

## Features

- VLESS, VMess, Trojan, Shadowsocks, Hysteria 2, SOCKS, HTTP, and WireGuard support.
- Periodic checks and refreshes from URL subscriptions, Xray JSON, individual share links, or local files and directories.
- Prometheus metrics, Pushgateway, status endpoints for uptime monitors, and optional Basic Auth.
- A public status page, customizable web assets, and automatic GeoIP and GeoSite downloads.

## Docker quick start

Set `SUBSCRIPTION_URL` in a local `.env` file. Build the image and start RayPulse.

```bash
docker build -t raypulse:local .
docker run -d --name raypulse --env-file .env -p 127.0.0.1:2112:2112 \
  -v raypulse-geo:/app/geo raypulse:local
```

Open `http://localhost:2112/` for the dashboard. Prometheus scrapes `/metrics` and availability monitors can use `/health`. For a published image, replace `raypulse:local` with `<dockerhub-namespace>/raypulse:<release-tag>`.

## Upgrading from Xray Checker

Update the image reference or executable to `raypulse`. Keep your existing environment variables, API paths, and Prometheus queries using `xray_proxy_*`. If your subscription provider expects the original client identifier, set `SUBSCRIPTION_USER_AGENT=Xray-Checker`. Xray-core 26.11.9 rejects public VLESS endpoints without TLS, REALITY, or VLESS encryption. TLS endpoints require valid certificate verification.

See the [Docker guide](docs/src/content/docs/usage/docker.md), [workflow setup](docs/src/content/docs/usage/github-actions.md), and [release downloads](https://github.com/Peakora-VPN/RayPulse/releases).

## Contributing

Run `go test ./...` before opening a PR. See the [contribution guide](CONTRIBUTING.md) and [license](LICENSE).
