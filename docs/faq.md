# FAQ

## Installation

**`make: npm: No such file or directory`:** Node.js is missing. Install Node.js 22
([installation](installation.md#1-build-tools)).

**`invalid go version '1.26.0'` or `unknown directive: toolchain`:** Go is older than 1.21 (Ubuntu 22.04 ships
1.18). Install Go 1.27.4 from go.dev and make sure `go version` shows it (`which -a go`).

**`curl: Connection refused` right after starting:** the first start creates the CA and certificate and takes
a few seconds. Retry; if it persists, check `journalctl -u flui-server -n 30`.

**`invalid configuration`:** flui rejects unknown or invalid keys and prints which one. Compare with
[configuration](configuration.md).

## Nodes

**A node is Down:** flui cannot reach `monitor_agent`. Test from the flui server:

```sh
curl -s http://<fluentd-host>:24220/api/plugins.json | head
```

*Connection refused* → check `bind`/`port` and that Fluentd was reloaded. *Timeout* → a firewall blocks 24220.

**A node is Stale:** it answered before but no data arrived for `collector.stale_after`. Fluentd is usually
overloaded or restarting.

**Plugins are named `object:<number>`:** add a unique `@id` to every output and reload Fluentd.

## Log console

**Empty console:** normal while Fluentd logs no warnings. Otherwise check on the Fluentd host:

```sh
grep flui_logs /var/log/fluent/fluentd.log
```

| Message | Fix |
|---|---|
| `401` | Wrong or replaced token: select **New token** and update the snippet |
| SSL / certificate error | Wrong `/etc/fluent/flui-ca.pem`, or the `public_url` host is not in the certificate |
| Connection refused / timeout | `public_url` is not reachable from the Fluentd host (DNS, port, firewall) |

**The snippet has the wrong address:** set `server.public_url`, restart flui and create a **New token**.

## Other

**Certificate warning in the browser:** expected with the self-signed certificate. Use your own certificate
or a load balancer ([TLS](configuration.md#tls)).

**Lost admin password:** `sudo -u flui flui-server user reset-password admin` (Docker:
`docker compose -f deploy/compose/docker-compose.yml exec flui flui-server user reset-password admin`).

**Sign-in fails with 403 behind a load balancer:** it rewrites the `Host` header. Pass it unchanged.

**Database grows too fast:** lower `retention`.

**Prometheus, alerts, SSO?** Not supported. flui does not need Prometheus.
