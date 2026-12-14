# Security

To report a vulnerability, see [SECURITY.md](../SECURITY.md).

## Defaults

| Area | Behaviour |
|---|---|
| Transport | HTTPS only, TLS 1.2+ with ECDHE + AEAD ciphers, HSTS |
| Passwords | Argon2id, minimum length 12 |
| Brute force | 10 sign-in attempts per minute per IP; account locked for 15 min after 5 failures |
| Sessions | Random 256-bit IDs stored hashed; cookies `HttpOnly; Secure; SameSite=Strict`; idle and absolute timeout |
| CSRF | Token and same-origin check on every state-changing request |
| Browser | Strict Content-Security-Policy, `frame-ancestors 'none'`, `nosniff`, no referrer |
| Log ingest | Per-node 256-bit token stored hashed; size and rate limited |
| Audit | Sign-ins, password changes, node changes and token renewals with user, IP and time; kept 1 year |
| Runtime | Non-root; distroless read-only container or hardened systemd unit |

## Roles

flui creates one user, `admin`, with a random password in `<data_dir>/initial-admin-password` that must be
changed at the first sign-in. If it is lost, run `flui-server user reset-password admin` on the server.
The UI cannot create more users yet; the API enforces these roles:

| Role | Can |
|---|---|
| `viewer` | View dashboards, metrics and Fluentd logs |
| `operator`, `admin` | Also add, edit, delete and test nodes and create log tokens |

## Trust boundaries

1. **Browser → flui:** HTTPS with a session.
2. **flui → `monitor_agent`:** plain HTTP without authentication, a Fluentd limitation. Allow TCP 24220 only
   from flui and keep `include_config false`; otherwise the endpoint exposes the Fluentd config with its credentials.
3. **Fluentd → flui (logs):** HTTPS with a per-node token. A token can only add log lines to its own node.
   flui shows it once and stores only its SHA-256 hash; **New token** revokes the old one. Keep certificate
   verification on. Log lines may contain hostnames or record excerpts and are visible to every user.

## Secrets

| Item | Location | Notes |
|---|---|---|
| Master key | `<data_dir>/master.key` (`0600`) | Encrypts the internal CA key. Back it up separately from the database. |
| Internal CA | `<data_dir>/tls/` | Signs the self-signed server certificate |
| Initial admin password | `<data_dir>/initial-admin-password` (`0600`) | Deleted after the first password change |
| Log tokens | Fluentd config; hash in the database | Protect the Fluentd config; renew a leaked token |

flui never logs passwords, tokens, session IDs or keys.

## Hardening checklist

- [ ] Keep flui on an internal network. Behind a load balancer, set `trusted_proxies` and allow 8443 only from it.
- [ ] Use your own or the load balancer's certificate, or give users the fingerprint from `flui-server tls fingerprint`.
- [ ] Allow `monitor_agent` (TCP 24220) only from flui; keep `include_config false`.
- [ ] Change the initial admin password right away.
- [ ] Back up the database and the master key, stored separately.

## Supply chain

`make lint` runs `govulncheck`, `golangci-lint` (with `gosec`) and the docs lint. Dependencies are pinned to
exact versions and base images by digest. There are no signed releases yet; build from source.
