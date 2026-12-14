# Connecting Fluentd

Each Fluentd node needs one config block and, for the log console, flui's CA file. Nothing is installed.

## 1. Add the node in flui

Select **+ Add node**, enter a name and the `monitor_agent` URL, for example `http://10.0.0.21:24220`.
**Test connection** checks reachability. After saving, flui shows the snippet for this node.

The snippet contains a log token that is shown **only once**. Lost it, or set `public_url` later? Select
**New token** in the node's **Fluentd log** card; the old token stops working.

## 2. Add the snippet to the Fluentd config

Config file: `/etc/fluent/fluentd.conf` (fluent-package) or `/etc/td-agent/td-agent.conf` (td-agent).
Use the generated snippet; it looks like this:

```
<source>
  @type monitor_agent
  bind 10.0.0.21
  port 24220
  include_config false
</source>

<label @FLUENT_LOG>
  <filter fluent.**>
    @type grep
    <exclude>
      key message
      pattern /^\[flui_logs\]/
    </exclude>
  </filter>
  <filter fluent.**>
    @type record_transformer
    <record>
      level ${tag_parts[1]}
      time ${time}
    </record>
  </filter>
  <match fluent.{warn,error,fatal}>
    @type http
    @id flui_logs
    endpoint https://flui.example.com/api/v1/ingest/logs
    headers {"Authorization":"Bearer flui_log_..."}
    json_array true
    retryable_response_codes [429, 503]
    tls_ca_cert_path /etc/fluent/flui-ca.pem
    <format>
      @type json
    </format>
    <buffer>
      flush_interval 5s
      chunk_limit_size 512k
      total_limit_size 16m
      overflow_action drop_oldest_chunk
      retry_max_interval 60s
    </buffer>
  </match>
  <match fluent.**>
    @type null
    @id flui_logs_discard
  </match>
</label>
```

- **`monitor_agent`** serves metrics. `bind` is the host's private IP, never `0.0.0.0` on a public
  interface. Keep `include_config false`: otherwise the endpoint exposes your config, including credentials.
- **`@FLUENT_LOG`** forwards Fluentd's own warn, error and fatal lines (not your application records). Omit
  it if you only want metrics. If the config already has a `<label @FLUENT_LOG>`, merge the blocks into it.
- Give every output in your config a unique `@id` (e.g. `@id out_access`). Otherwise Fluentd reports
  generated names like `object:698` that change on restart.

## 3. CA certificate

The log output verifies flui's certificate with `tls_ca_cert_path`. Save the matching CA on the Fluentd host
as `/etc/fluent/flui-ca.pem` (readable by the Fluentd user):

| flui certificate | CA file |
|---|---|
| Self-signed (default) | `<data_dir>/tls/ca.pem` from the flui server |
| Load balancer or own certificate | The CA chain that issued it (e.g. your corporate root CA) |

Do not set `tls_verify_mode none`: the certificate check protects the token.

## 4. Reload and verify

```sh
sudo fluentd --dry-run -c /etc/fluent/fluentd.conf     # td-agent: sudo td-agent --dry-run -c <file>
sudo systemctl reload fluentd                          # td-agent: sudo systemctl reload td-agent
```

The node turns **Up** within about 10 s. Log lines appear within about 5 s after Fluentd logs them; an empty
console just means no warnings. To check log forwarding from the Fluentd host:

```sh
curl --cacert /etc/fluent/flui-ca.pem https://flui.example.com/readyz          # {"status":"ok"}
grep flui_logs /var/log/fluent/fluentd.log                                      # forwarder errors, if any
```

`401` in that log means a wrong or replaced token; an SSL error means a wrong CA file or `public_url` host.

The forwarder's own errors are logged only locally, never sent to flui, so a failing flui cannot loop.

## Network

| From | To | Port | Purpose |
|---|---|---|---|
| flui server | Fluentd host | TCP 24220 | Metrics. No auth, no TLS: allow only the flui server. |
| Fluentd host | flui (or load balancer) | TCP 8443 (or 443) | Log lines (optional) |

```sh
sudo ufw allow from <flui-ip> to any port 24220 proto tcp
# firewalld
sudo firewall-cmd --permanent --add-rich-rule='rule family=ipv4 source address=<flui-ip>/32 port port=24220 protocol=tcp accept'
sudo firewall-cmd --reload
```

## Reading the dashboards

**Main dashboard.** The sidebar lists every node with its state: **Up** (reachable), **Down** (not
reachable) or **Stale** (no data for `collector.stale_after`). **Index throughput** sums records/s per output
`@id` across all up nodes, highest first. A rate needs two collections; **Nodes** shows how many nodes have
a rate out of how many report the ID. flui cannot see index names, so the `@id` names the route. The
`flui_logs*` outputs are left out.

**Node page.**

- Charts sum all outputs; *free buffer* is the lowest percentage of any output, not disk space.
- The plugin table shows each output's latest values. The retry counter is cumulative, so a high value alone
  is not a current failure. Select a plugin to open its charts.
- The **Fluentd log** console shows the newest lines at the bottom. Filter by level or text; messages start
  with the plugin `@id`, e.g. `[out_es] failed to flush the buffer`.
- Missing values are shown as `–` and never counted as zero. **Up** means `monitor_agent` answers, not that
  every output delivers.

Collected per output: `buffer_queue_length`, `buffer_stage_length`, `buffer_total_queued_size`,
`buffer_available_buffer_space_ratios`, `retry_count`, `emit_records`, `write_count`. Host CPU, memory and
disk are not collected.
