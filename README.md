# flui

A minimal, secure web UI for monitoring [Fluentd](https://www.fluentd.org/) instances.

- **Buffers and throughput** per output plugin: queue, buffered bytes, free buffer, retries, records/s.
- **Fluentd log console:** Fluentd's own warn, error and fatal lines on each node page (optional).
- **Nothing to install on Fluentd hosts:** only built-in Fluentd plugins are used.
- **One binary** with embedded UI and SQLite. HTTPS, Argon2id passwords, roles and audit log by default.

> **Status:** early development. Interfaces may change before `v1.0`.

## How it works

```
 Browser ──HTTPS──▶ flui-server ──HTTP :24220──▶ Fluentd monitor_agent    (metrics, every 10 s)
                        ▲
                        └──────HTTPS + token──── Fluentd @FLUENT_LOG       (log lines, optional)
```

## Quick start

```sh
git clone https://github.com/ahmettsezis/flui.git && cd flui
docker compose -f deploy/compose/docker-compose.yml up -d --build
docker run --rm -v flui-data:/data alpine cat /data/initial-admin-password
```

Open `https://<host>:8443`, sign in as `admin`, set a new password and select **+ Add node**.
For production, follow [Installation](docs/installation.md).

## Documentation

| | |
|---|---|
| [Installation](docs/installation.md) | Docker or systemd, first login, load balancer, upgrade |
| [Connecting Fluentd](docs/setup.md) | Fluentd snippet, firewall, reading the dashboards |
| [Configuration](docs/configuration.md) | All settings |
| [Security](docs/security.md) | Security model and hardening checklist |
| [Architecture](docs/architecture.md) | Components, storage, code layout |
| [FAQ](docs/faq.md) | Troubleshooting |

Report vulnerabilities as described in [SECURITY.md](SECURITY.md). License: [Apache 2.0](LICENSE).
