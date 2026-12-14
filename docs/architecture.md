# Architecture

You do not need this page to run flui.

## Components

flui is a single Go binary without CGO or runtime dependencies.

| Component | Role |
|---|---|
| web UI | Svelte, embedded in the binary |
| `api` | REST API, sessions, roles, log ingest |
| `collector` | Polls `/api/plugins.json` of every node each `collector.interval` and stores samples |
| `nodelogs` | Stores the warn/error/fatal lines Fluentd pushes to `POST /api/v1/ingest/logs` |
| `pki` | Internal CA and self-signed certificate renewal |
| `store` | SQLite (WAL) |
| `jobs` | Hourly retention, session and audit cleanup |

## Storage

| Table | Content |
|---|---|
| `nodes` | Fluentd nodes and the hash of their log token |
| `plugin_samples` | Metric samples per node, plugin and time |
| `node_logs` | Forwarded Fluentd log lines, capped per node |
| `users`, `sessions` | Authentication |
| `audit_log` | Security events |
| `settings` | Runtime settings |

Migrations in `internal/store/migrations/` run on start. SQLite has one writer; writes are batched and a
single server handles a few hundred nodes. High availability is out of scope.

## Code layout

```
cmd/flui-server/   entry point
internal/          api, auth, collector, config, nodelogs, nodes, pki, secret, server, store, webui
web/               UI source, built into internal/webui
deploy/            systemd, Docker, Compose, Fluentd snippet
docs/              documentation
```

## Principles

- **Small:** a feature must be useful to most Fluentd users.
- **Secure by default:** no option silently makes flui insecure.
- **No runtime dependencies:** one binary, one data directory.
