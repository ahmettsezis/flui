# Installation

flui runs as one service, `flui-server`, on TCP **8443** (HTTPS). Nothing is installed on Fluentd hosts.
There are no prebuilt packages yet; choose Docker or build from source.

| | Minimum |
|---|---|
| Host | Linux amd64/arm64, 1 vCPU, 256 MB RAM for ~50 Fluentd nodes, ~1 GB disk per 50 nodes per year |
| Fluentd | v1.14+ (`fluent-package` 5, `td-agent` 4) |

## Before you start: `public_url`

Set `public_url` to the address **Fluentd hosts** use to reach flui. It is written into the Fluentd snippet
and added to the self-signed certificate. Without a port it means 443.

| Setup | `public_url` |
|---|---|
| Direct access | `https://flui.example.com:8443` |
| Behind a load balancer on 443 | `https://flui.example.com` ([see below](#behind-a-load-balancer)) |

Set it before adding nodes. Snippets created earlier keep the old address; create a new token on the node page.

## Option 1: Docker Compose

Needs Docker with the Compose plugin. Go and Node.js run inside the build image.

1. In `deploy/compose/docker-compose.yml`, uncomment `environment` and set `FLUI_SERVER_PUBLIC_URL`.
2. Build and start:

   ```sh
   docker compose -f deploy/compose/docker-compose.yml up -d --build
   sleep 5; curl -k https://127.0.0.1:8443/readyz       # {"status":"ok"}
   ```

Data is stored in the Docker volume `flui-data`. Commands in this guide for Docker:

| Task | Command |
|---|---|
| Initial password | `docker run --rm -v flui-data:/data alpine cat /data/initial-admin-password` |
| CA for Fluentd | `docker run --rm -v flui-data:/data alpine cat /data/tls/ca.pem` |
| Other commands | `docker compose -f deploy/compose/docker-compose.yml exec flui flui-server <command>` |

## Option 2: systemd (Ubuntu / Debian)

### 1. Build tools

Distribution packages are often too old (Ubuntu 22.04 ships Go 1.18 and Node.js 12).

```sh
sudo apt install -y git make curl ca-certificates

# Go 1.27.4 – compare the SHA-256 with https://go.dev/dl/ (use arm64 instead of amd64 on ARM)
curl -fLO https://go.dev/dl/go1.27.4.linux-amd64.tar.gz
sha256sum go1.27.4.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.4.linux-amd64.tar.gz
echo 'export PATH=/usr/local/go/bin:$PATH' | sudo tee /etc/profile.d/go.sh
export PATH=/usr/local/go/bin:$PATH

# Node.js 22
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
sudo apt install -y nodejs

go version && node -v        # go1.27.4, v22.x
```

Behind a proxy, export `https_proxy` first; the build downloads npm and Go modules.

### 2. Build and install

```sh
git clone https://github.com/ahmettsezis/flui.git && cd flui
make build                   # → bin/flui-server

sudo install -m 0755 bin/flui-server /usr/bin/flui-server
sudo useradd --system --home /var/lib/flui --shell /usr/sbin/nologin flui
sudo install -d -o flui -g flui -m 0700 /var/lib/flui
sudo install -D -m 0644 deploy/flui.yaml /etc/flui/flui.yaml
sudo install -m 0644 deploy/systemd/flui-server.service /etc/systemd/system/
```

The build prints two accessibility warnings for `NodeList.svelte`; they do not affect the result.

### 3. Configure and start

Set `public_url` in `/etc/flui/flui.yaml` (see [above](#before-you-start-public_url)), then:

```sh
sudo systemctl daemon-reload && sudo systemctl enable --now flui-server
sleep 5; curl -k https://127.0.0.1:8443/readyz       # {"status":"ok"}
journalctl -u flui-server -n 20 --no-pager           # on errors
```

The first start takes a few seconds (it creates the CA and certificate); until then `curl` reports
*connection refused*.

| Task | Command |
|---|---|
| Initial password | `sudo cat /var/lib/flui/initial-admin-password` |
| CA for Fluentd | `sudo cat /var/lib/flui/tls/ca.pem` |
| Other commands | `sudo -u flui flui-server <command>` |

## First login

1. Open `public_url` (or `https://<host>:8443`). The self-signed certificate triggers a browser warning once;
   compare it with `flui-server tls fingerprint`.
2. Sign in as `admin` with the initial password and set a new one. The password file is then deleted.
3. **Back up the master key** (`<data_dir>/master.key`) separately from the database. Without it the
   internal CA key cannot be decrypted.
4. Connect Fluentd: [Connecting Fluentd](setup.md).

## Behind a load balancer

Example: F5, nginx or HAProxy on `https://flui.example.com` (443) forwarding to flui on 8443.

| Load balancer setting | Value |
|---|---|
| Backend | `https://<flui-ip>:8443`. flui only speaks HTTPS, so re-encrypt (F5: server SSL profile). |
| `Host` header | Pass unchanged. flui compares it with `Origin`; a rewritten host makes sign-in fail with 403. |
| `X-Forwarded-For` | Insert it. |
| Health check | HTTPS `GET /readyz`, expect `ok`. |

flui configuration:

```yaml
server:
  public_url: "https://flui.example.com"
  trusted_proxies: ["10.0.0.5/32"]   # load balancer (SNAT) addresses
```

Without `trusted_proxies`, every user appears with the load balancer's address, so the sign-in limit
(10 attempts per minute per IP) applies to all users together. Allow 8443 on the flui host only from
the load balancer. On Fluentd hosts, use the CA that issued the **load balancer's** certificate (see [setup](setup.md#3-ca-certificate)).

## Upgrade

Keep the data directory or volume; migrations run automatically on start.

```sh
git pull
# Docker
docker compose -f deploy/compose/docker-compose.yml up -d --build
# systemd
make build && sudo install -m 0755 bin/flui-server /usr/bin/flui-server && sudo systemctl restart flui-server
```

Before upgrading, stop flui and back up `<data_dir>` (`flui.db*`, `master.key`, `tls/`). Never delete
`flui.db`: it holds users, nodes, audit records, metrics and logs.
