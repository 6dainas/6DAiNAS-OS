# 6DAiNAS-OS Observability Stack

Prometheus + Grafana + Alertmanager + node-exporter + cAdvisor, bundled as a
single docker-compose. Optional promtail for Loki log shipping (`logs`
profile).

## Architecture (one paragraph)

The stack runs alongside the 6DAiNAS-OS Go microservices on the same host.
Every service exposes `/metrics` in Prometheus text format from a built-in
`common/utils/metrics` registry. Because the services bind to ephemeral
loopback ports (`127.0.0.1:0` chosen at startup, address written to
`/var/run/6dainas/<svc>.url`), Prometheus uses **file-based service
discovery**: `scripts/observability-up.sh` scans those URL files and
materialises `deploy/observability/prometheus/targets/6dainas-services.json`,
which Prometheus reloads every 30 seconds. node-exporter and cAdvisor run
with `network_mode: host` so they see real host metrics. Grafana is
provisioned with the Prometheus datasource and four dashboards on first
start. Alertmanager is wired with a routing tree but no destinations —
operators must add a receiver before alerts surface anywhere.

## Quick start

```bash
cd deploy/observability
cp .env.example .env
# IMPORTANT: edit .env and change GF_SECURITY_ADMIN_PASSWORD before first start
../../scripts/observability-up.sh
```

Then open:

- Prometheus: http://localhost:9090
- Grafana:    http://localhost:3001  (login `admin` / your `.env` password)
- Alertmanager: http://localhost:9093
- cAdvisor:   http://localhost:8081
- node-exporter raw metrics: http://localhost:9100/metrics

## Default ports

| Service       | Port | Override env var       |
|---------------|------|------------------------|
| prometheus    | 9090 | `PROMETHEUS_PORT`      |
| grafana       | 3001 | `GRAFANA_PORT`         |
| alertmanager  | 9093 | `ALERTMANAGER_PORT`    |
| node-exporter | 9100 | `NODE_EXPORTER_PORT`   |
| cadvisor      | 8081 | `CADVISOR_PORT`        |

Grafana defaults to **3001** rather than 3000 because nothing in 6DAiNAS-OS
currently uses 3000, but several apps in the appstore (Grafana, Homebridge)
might. Adjust to suit.

## Bringing the stack down

```bash
./scripts/observability-down.sh           # preserves data volumes
./scripts/observability-down.sh --purge   # DELETES all metrics history
```

## Adding a scrape target

Two paths:

**Static target** — a host you know about up-front. Edit
`deploy/observability/prometheus/prometheus.yml` and add to the appropriate
`scrape_configs[].static_configs.targets` list, then reload:

```bash
curl -X POST http://localhost:9090/-/reload
```

**Dynamic 6DAiNAS service** — write your service URL to
`/var/run/6dainas/<svc>.url` (most services already do this), then refresh
file_sd:

```bash
./scripts/observability-up.sh --refresh-targets
```

Add this to a systemd timer or cron for continuous discovery:

```cron
* * * * * /opt/6dainas/scripts/observability-up.sh --refresh-targets >/dev/null 2>&1
```

## Adding a Grafana dashboard

Drop a JSON file under `deploy/observability/grafana/dashboards/` with a
unique `uid`. Grafana picks it up within 30 seconds (poll interval set in
`provisioning/dashboards/dashboards.yml`).

Validate JSON before committing:

```bash
jq empty deploy/observability/grafana/dashboards/your-dashboard.json
```

## Adding/extending alert rules

Edit `deploy/observability/prometheus/alert-rules.yml`. Each alert MUST set:

- `severity` label: `critical` | `warning` | `info`
- `subsystem` label: e.g. `runtime`, `storage`, `app-management`, `security`
- `summary` and `description` annotations
- `runbook` annotation pointing back to a section of this doc

Reload Prometheus:

```bash
curl -X POST http://localhost:9090/-/reload
```

Verify the rule loaded:

```bash
curl -s http://localhost:9090/api/v1/rules | jq '.data.groups[].rules[] | .name'
```

## Metric naming conventions

- `dainas_*` — domain-specific metrics emitted by 6DAiNAS-OS Go services
- `<service>_http_*` — auto-instrumented HTTP metrics from `metrics.Default.InstrumentHandler(<service>)`
- `node_*` — host metrics from node-exporter
- `container_*` — container metrics from cAdvisor

## Multi-node migration path

Single-node is the default. Once your fleet grows beyond one NAS:

1. Move Prometheus to a dedicated node (or use Prometheus Agent mode + a
   remote-write target like Mimir / Cortex / VictoriaMetrics).
2. Keep `node-exporter` and `cAdvisor` on **every** NAS node — they only
   know about local resources.
3. Replace `file_sd_configs` with one of:
   - `consul_sd_configs` (recommended if you already run Consul)
   - `dns_sd_configs` with `_prometheus._tcp.<svc>.<domain>` SRV records
   - Static `kubernetes_sd_configs` if migrating to k8s
4. Put Prometheus and Grafana behind a reverse proxy (Caddy/nginx) for TLS.
5. Use the existing 6DAiNAS-OS PKI subsystem for mTLS between exporters and
   Prometheus.

## TLS / reverse-proxy

The compose file already binds Prometheus and Grafana to `network_mode: host`,
so a host-level Caddy or nginx can terminate TLS in front of them without any
docker-port juggling. Example Caddyfile snippet:

```caddy
prom.example.com {
    reverse_proxy 127.0.0.1:9090
    basicauth /* {
        admin <bcrypt-hash>
    }
}
grafana.example.com {
    reverse_proxy 127.0.0.1:3001
}
```

For Prometheus & Alertmanager always require auth in front of TLS — neither
ships with built-in auth. Grafana enforces login by default.

## Validation

`scripts/observability-validator.sh` exercises the live stack:

```bash
./scripts/observability-validator.sh             # human output
./scripts/observability-validator.sh --json      # machine-readable
```

Exit codes: 0=ok, 1=critical, 2=warning.

## Chaos testing

`scripts/chaos/test-prometheus-resilience.sh` runs three scenarios:

- A — kill the Prometheus container; assert restart + TSDB persistence
- B — stop node-exporter; assert `ServiceDown` alert fires within 3 minutes
- C — append a target to `file_sd`; assert hot-discovery within 60 seconds

```bash
./scripts/chaos/test-prometheus-resilience.sh
```

## Runbooks

### runbook: service down
A service has been unreachable for >2 minutes. Check:

```bash
ls -la /var/run/6dainas/*.url            # is the URL file present?
systemctl status 6dainas-<service>       # is the service running?
journalctl -u 6dainas-<service> -n 100   # any panic / port conflict?
./scripts/runtime-validator.sh --json    # full health snapshot
```

If the URL file points to a stale port, the service crashed; restart via
systemd. If the URL file is missing, the service never wrote it — likely a
permission issue on `/var/run/6dainas/`.

### runbook: high error rate
5xx ratio > 5% for 5 minutes:

```bash
journalctl -u 6dainas-<service> --since "10 min ago" | grep -i "error\|panic"
curl http://127.0.0.1:<port>/metrics | grep _http_errors_total
```

Inspect Grafana → 6DAiNAS-OS Runtime Overview → "Request rate by service"
panel for hot routes.

### runbook: daemon disconnect
`message-bus` or `gateway` are control-plane prerequisites. If down:

```bash
./scripts/gateway-validator.sh
./scripts/websocket-validator.sh
systemctl restart 6dainas-message-bus
systemctl restart 6dainas-gateway
```

### runbook: stuck installs
`dainas_app_stuck_installs > 0` for 5 minutes:

```bash
./scripts/stuck-install-cleaner.sh --json
```

The cleaner script will mark stuck installs as failed and emit events. If the
gauge does not return to zero within 30s, app-management is unhealthy.

### runbook: slow pulls
Image pulls p95 > 10 minutes:

```bash
./scripts/storage-validator.sh    # disk pressure check
./scripts/overlay2-validator.sh   # overlay2 health check
docker info | grep -i "cgroup\|driver"
```

### runbook: disk pressure
Overlay2 free < 2 GiB:

```bash
df -hT /var/lib/docker
docker system df -v
docker image prune -a            # CAREFUL: removes all unreferenced images
```

### runbook: inode exhaustion
A filesystem reports < 10% inodes free. Find the offender:

```bash
for d in /var /var/lib/6dainas /var/log /tmp; do
  echo "=== $d ==="; find "$d" -xdev -printf '%h\n' 2>/dev/null | sort | uniq -c | sort -rn | head -20
done
```

### runbook: memory pressure
Host memory > 92% for 5 minutes:

```bash
ps -eo pid,user,rss,cmd --sort=-rss | head -20
journalctl -k | grep -i 'oom\|killed'
docker stats --no-stream
```

### runbook: cert expiry
A monitored TLS cert expires in < 14 days. Re-issue via your CA / Caddy /
Let's Encrypt automation. The metric `dainas_tls_cert_expiry_seconds` is
emitted by a TLS exporter or by the service itself if it serves TLS — wire
one before relying on this alert.

## Files

```
deploy/observability/
├── docker-compose.observability.yml      # full stack
├── .env.example                          # config template
├── prometheus/
│   ├── prometheus.yml
│   ├── recording-rules.yml
│   ├── alert-rules.yml
│   └── targets/6dainas-services.json     # generated by observability-up.sh
├── grafana/
│   ├── provisioning/datasources/datasource.yml
│   ├── provisioning/dashboards/dashboards.yml
│   └── dashboards/
│       ├── 6dainas-runtime-overview.json
│       ├── 6dainas-app-management.json
│       ├── 6dainas-docker-host.json
│       └── 6dainas-gateway.json
├── alertmanager/alertmanager.yml
└── loki/promtail.yml

scripts/
├── observability-up.sh
├── observability-down.sh
├── observability-validator.sh
└── chaos/test-prometheus-resilience.sh
```
