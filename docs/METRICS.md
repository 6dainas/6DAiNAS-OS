# Metrics for Prometheus

The NAS can report its state to a [Prometheus](https://prometheus.io) server at `/metrics`, on the same address as the web UI. This is off by default.

## Turn it on

On the NAS:

```sh
sudo 6dainas-cli metrics on
```

The first time, this prints a token. It is shown only once, so save it on the Prometheus server, in a file only Prometheus can read. The token can read the metrics and nothing else.

Then add the NAS to `prometheus.yml`:

```yaml
scrape_configs:
  - job_name: 6dainas
    scrape_interval: 1m
    authorization:
      credentials_file: /etc/prometheus/6dainas-token
    static_configs:
      - targets: ["nas.local:80"]
```

Use the address and port of the web UI. Over plain HTTP, others on the network can read the token. With [HTTPS](HTTPS.md) on, use port 443 and add `scheme: https`. For a self-signed certificate, also copy it to the Prometheus server and add `tls_config: { ca_file: /etc/prometheus/nas.crt }`.

## Other commands

| Command | What it does |
| --- | --- |
| `sudo 6dainas-cli metrics status` | Shows whether metrics are on |
| `sudo 6dainas-cli metrics new-token` | Replaces the token. The old one stops working at once |
| `sudo 6dainas-cli metrics off` | Turns metrics off. The token is kept for the next time |

Signed-in admins can do the same through the API: `GET` and `PUT /v1/sys/metrics` (`{"enabled": true}`), and `POST /v1/sys/metrics/token`.

Without the token, `/metrics` answers `401`. While metrics are off, it answers `404`.

## What is reported

Values the hardware doesn't give are left out.

| Metric | Labels | Meaning |
| --- | --- | --- |
| `sixdainas_info` | `version` | Always 1 |
| `sixdainas_service_up` | `service` | 1 if the 6DAiNAS service runs, else 0 |
| `sixdainas_cpu_seconds_total` | `mode` | CPU time of all cores |
| `sixdainas_cpu_temperature_celsius` | | CPU temperature |
| `sixdainas_memory_total_bytes`, `sixdainas_memory_available_bytes` | | Memory |
| `sixdainas_filesystem_size_bytes`, `sixdainas_filesystem_available_bytes` | `device`, `role` | Disk space. The role is `system`, `boot` or `storage` |
| `sixdainas_disk_size_bytes` | `device`, `model` | Each physical disk |
| `sixdainas_disk_healthy` | `device` | SMART verdict: 1 passed, 0 failing |
| `sixdainas_disk_temperature_celsius` | `device` | Disk temperature |
| `sixdainas_network_receive_bytes_total`, `sixdainas_network_transmit_bytes_total` | `interface` | Traffic of each network card |

Disk health and temperature are read at most every 5 minutes, and every 30 minutes for hard disks so that they can sleep. A sleeping disk is not woken: its last verdict stays and its temperature is missing.

The output holds no user names, file names, folder names or app settings. Disks and file systems appear under their device name, such as `sda1`, not under the name you gave them. File systems without a device of their own, such as extra ZFS datasets and network drives, are left out.

## Example queries

```promql
# CPU use in percent
100 * (1 - sum by (instance) (rate(sixdainas_cpu_seconds_total{mode="idle"}[5m])) / sum by (instance) (rate(sixdainas_cpu_seconds_total[5m])))

# Less than 10% free
sixdainas_filesystem_available_bytes / sixdainas_filesystem_size_bytes < 0.1

# A failing disk, or a stopped service
sixdainas_disk_healthy == 0
sixdainas_service_up == 0
```
