# Configuration

flui works without configuration; in production set at least `server.public_url`.

- **File:** `/etc/flui/flui.yaml` (other path: `flui-server --config <path>`). Unknown keys are rejected.
- **Environment:** `FLUI_` + key in upper case, dots as `_`, e.g. `server.public_url` → `FLUI_SERVER_PUBLIC_URL`.
  Lists are comma-separated. Environment overrides the file.
- **Durations:** `s`, `m`, `h`, `d`, e.g. `30s`, `12h`, `30d`.
- Restart flui after changes.

```yaml
server:
  listen: ":8443"
  public_url: "https://flui.example.com"
  trusted_proxies: ["10.0.0.5/32"]
retention: 30d
```

## Server

| Key | Default | Description |
|---|---|---|
| `server.listen` | `:8443` | Listen address |
| `server.public_url` | `https://<hostname>:<port>` | `https://` URL Fluentd hosts and users use. Goes into the Fluentd snippet and the self-signed certificate. No port = 443. |
| `server.tls.cert_file`, `server.tls.key_file` | – | Own PEM certificate (chain) and key, reloaded on change. Empty = self-signed. |
| `server.trusted_proxies` | `[]` | CIDRs of load balancers whose `X-Forwarded-For` is trusted |
| `data_dir` | `/var/lib/flui` (`/data` in Docker) | Database, TLS files, master key |
| `master_key_file` | `<data_dir>/master.key` | Encrypts the internal CA key; created if missing. Back it up. |
| `log.level` | `info` | `debug`, `info`, `warn`, `error` |
| `log.format` | `json` | `json` or `text` |

## Authentication

| Key | Default | Description |
|---|---|---|
| `auth.session_idle_timeout` | `30m` | Sign out after inactivity |
| `auth.session_max_lifetime` | `12h` | Sign out after this time |
| `auth.password_min_length` | `12` | Minimum password length (at least 8) |
| `auth.lockout_threshold` | `5` | Failed sign-ins before the account is locked |
| `auth.lockout_duration` | `15m` | Lock duration |

## Collection and retention

| Key | Default | Description |
|---|---|---|
| `collector.interval` | `10s` | Poll interval |
| `collector.timeout` | `5s` | Timeout per poll; shorter than the interval |
| `collector.stale_after` | `30s` | Mark a node **Stale** after this long without data |
| `retention` | `2d` | Age limit for metrics and log lines, `1h` to `365d` |

Log lines are additionally capped at the newest 5000 per node. Each log request may carry up to 1 MiB and
2000 lines, at most 120 requests per minute per node; messages over 4 KiB are shortened.

## TLS

flui always serves HTTPS (TLS 1.2+).

- **Self-signed (default):** flui creates an internal CA and a server certificate in `<data_dir>/tls/` for
  `localhost`, the hostname, the host's IPs and the `public_url` host. Show fingerprints with
  `flui-server tls fingerprint`.
- **Own certificate:** set `server.tls.cert_file` and `server.tls.key_file`; renewals need no restart.
- **Load balancer:** terminate TLS there and re-encrypt to flui ([installation](installation.md#behind-a-load-balancer)).
