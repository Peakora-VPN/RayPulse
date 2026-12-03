# RayPulse

[![CI](https://github.com/Peakora-VPN/RayPulse/actions/workflows/ci.yml/badge.svg)](https://github.com/Peakora-VPN/RayPulse/actions/workflows/ci.yml)
[![GitHub Release](https://img.shields.io/github/v/release/Peakora-VPN/RayPulse)](https://github.com/Peakora-VPN/RayPulse/releases)
[Русский](README_RU.md)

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

To retry failed proxy checks, add these settings to `.env` before creating the container.

```dotenv
PROXY_CHECK_RETRIES=2
PROXY_CHECK_RETRY_INTERVAL=2s
```

This gives each proxy up to three attempts per check, with a two-second delay after each failed attempt that is retried. Checks stop at the first success. Retries are disabled by default (`0`), and the default delay is `2s`. Set the delay to `0s` to retry immediately. The dashboard, the proxy API field `attempts`, and the Prometheus gauge `xray_proxy_check_attempts` show the number of attempts in the latest completed check, including the first attempt.

To measure latency through Xray, set `PROXY_CHECK_METHOD=proxy` for GET or `proxy-head` for HEAD, and set `PROXY_PING_URL` to an HTTP(S) endpoint that responds with 2xx, such as `https://cp.cloudflare.com/generate_204`.

| `PROXY_PING_MODE` | Latency measured |
| --- | --- |
| `default` | First response byte of a single request on a new connection. |
| `double` | First response byte of the second request, which opens a new connection. |
| `keepalive` | First response byte of the second request on the same connection. The URL must permit connection reuse. |

`PROXY_TIMEOUT` sets the timeout in seconds for the entire attempt. Retries repeat the selected mode. A warm-up request counts as part of the attempt.

Set `PROXY_CHECK_METHOD=tcp` to time the connection to the node's TCP port, or `PROXY_CHECK_METHOD=icmp` to time an ICMP echo to its host. These checks run directly from RayPulse. Use a proxy ping to verify traffic through the tunnel, especially for UDP transports such as Hysteria 2 and WireGuard. ICMP needs permission to open a ping socket. If Docker denies it on Linux, allow the container's group with `--sysctl "net.ipv4.ping_group_range=1000 1000"` when creating the container.

## Upgrading from Xray Checker

Update the image reference or executable to `raypulse`. Keep your existing environment variables, API paths, and Prometheus queries using `xray_proxy_*`. If your subscription provider expects the original client identifier, set `SUBSCRIPTION_USER_AGENT=Xray-Checker`. Xray-core 26.11.9 rejects public VLESS endpoints without TLS, REALITY, or VLESS encryption. TLS endpoints require valid certificate verification.

The container runs as UID `1000`. Use a writable volume at `/app/geo` and grant the UID write access when bind-mounting a host directory. The first start downloads GeoIP and GeoSite from GitHub. Put private subscription URLs in a local `.env` file or in Actions secrets for trusted scheduled checks.

## Publishing from the fork

1. Enable workflows in the fork's **Actions** tab and allow the actions used in `.github/workflows/`.
2. Create a Docker Hub repository called `raypulse`. Set the Actions variable `DOCKERHUB_NAMESPACE` and secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` for image publishing. To sync the Docker Hub description, add `DOCKERHUB_DESCRIPTION_TOKEN` with read/write/delete scope and give the login Admin access to the Docker Hub repository.
3. Push a release tag, such as `v0.1.0`, on a tested commit. GoReleaser publishes [release archives](https://github.com/Peakora-VPN/RayPulse/releases) using the built-in `GITHUB_TOKEN`. The Docker workflow publishes Linux amd64 and arm64 images if `DOCKERHUB_NAMESPACE` is set. Stable tags update `:latest`, while prerelease tags get their own image tag.

## Contributing

Run `go test ./...` before opening a PR. See the [contribution guide](CONTRIBUTING.md) and [license](LICENSE).
