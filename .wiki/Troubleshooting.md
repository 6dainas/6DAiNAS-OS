# Troubleshooting

---

## Quick Diagnostic

Run this first before investigating specific issues:

```bash
# 1. Service status
systemctl status 6dainas-* --no-pager | grep -E "●|Active:|Error"

# 2. Runtime observability
curl -s http://localhost:8080/v1/system/runtime-observability | python3 -m json.tool

# 3. Deep health
curl -sv http://localhost:8080/v1/system/deep-health 2>&1 | tail -20

# 4. Last 50 lines from each service
for svc in gateway main message-bus user-service app-management local-storage job-engine; do
  echo "=== 6dainas-${svc} ==="; journalctl -u "6dainas-${svc}" -n 20 --no-pager
done
```

---

## Common Issues

### 1. UI shows blank white page after install

**Cause:** CSP blocking eval() because `NODE_ENV` wasn't set to `production` in the build.

**Check:** Open browser DevTools → Console. Look for CSP violations.

**Fix:** This is resolved in v1.1.5+. Ensure you're running the latest release.

```bash
curl http://localhost/v1/sys/version/current
```

---

### 2. Login redirects back to login page (401 loop)

**Cause:** Cookie auth not wired. Service reads from Authorization header only.

**Check:**
```bash
# After login, check if cookie is set
curl -c /tmp/cookies.txt -X POST http://localhost/v1/users/login \
  -d '{"username":"admin","password":"pass"}' \
  -H "Content-Type: application/json"
cat /tmp/cookies.txt
```

**Fix:** Resolved in Sprint.15 (v1.1.6). Upgrade if on older version.

---

### 3. Storage widget shows "0 Bytes" permanently

**Cause:** Socket event name mismatch (`casaos:system:utilization` vs `6dainas:system:utilization`) or `sys_disk` not broadcast from periodical.go.

**Check:**
```bash
# Verify periodical.go is broadcasting disk data
curl -s http://localhost:8080/v1/sys/utilization | python3 -m json.tool | grep -E "sys_disk|_ts"
```

**Fix:** Resolved in Sprint.19 (v1.1.10). Upgrade.

---

### 4. WebSocket connects but no events received

**Cause A:** Gzip middleware applied to WebSocket path.
**Cause B:** Subscriber never added to message-bus.

**Diagnose:**
```bash
# Check active subscribers
curl -s http://localhost:8080/v1/system/runtime/live | python3 -m json.tool

# Test WebSocket directly (requires websocat)
websocat ws://localhost:8082/v1/message-bus/subscribe?source=sys.health
```

**Fix:** Gzip skipper resolved in Sprint.10. Ensure your subscription URL is correct.

---

### 5. SQLITE_CANTOPEN / database errors on startup

**Cause:** Service running as wrong user, `/run/6dainas` not writable.

**Check:**
```bash
ls -la /run/6dainas /var/lib/6dainas /var/lib/6dainas/db
systemctl show 6dainas-main | grep User
```

**Fix:**
```bash
sudo mkdir -p /run/6dainas /var/lib/6dainas/db
sudo chown -R 6dainas:6dainas /run/6dainas /var/lib/6dainas
sudo systemctl restart 6dainas-main 6dainas-message-bus
```

Root cause was Sprint.5.1 (missing `ReadWritePaths=/run/6dainas` in systemd units — resolved in v1.0.10-Dev).

---

### 6. App management returns 404 on container list

**Cause:** Container list route was commented out.

**Check:**
```bash
curl -s http://localhost:8083/v1/container \
  -H "Authorization: Bearer <token>"
```

**Fix:** Resolved in Sprint.20 (v1.1.11). Upgrade.

---

### 7. Docker health check failing

**Cause:** Docker health probe was checking TCP localhost instead of unix socket.

**Check:**
```bash
curl --unix-socket /var/run/docker.sock http://localhost/_ping
```

**Fix:** Resolved in Sprint.22. Ensure `6dainas` user is in the `docker` group:
```bash
sudo usermod -aG docker 6dainas
sudo systemctl restart 6dainas-app-management
```

---

### 8. Services fail to start after upgrade

**Check:**
```bash
# Check for file permission issues
sudo systemctl status 6dainas-gateway -l --no-pager

# Verify binary exists and is executable
ls -la /usr/bin/6dainas-*

# Try running manually to see errors
sudo -u 6dainas /usr/bin/6dainas-main --config /etc/6dainas/main.toml
```

**OTA Rollback:**
```bash
# If the OTA health gate caught a failure, rollback happened automatically.
# To verify current symlink:
ls -la /opt/6dainas-current 2>/dev/null

# Manual rollback if needed:
sudo ln -sfn "$(readlink /opt/6dainas-prev)" /opt/6dainas-current
sudo systemctl daemon-reload && sudo systemctl restart 6dainas-*
```

---

### 9. Rclone mount not working / high restart count

**Check:**
```bash
curl -s http://localhost:8080/v1/system/runtime/live | python3 -m json.tool | grep rclone
journalctl -u 6dainas-rclone -n 30 --no-pager
```

The Rclone self-healing circuit breaker uses a **3-strike exponential backoff**:
- After 1 failure: 5s wait
- After 3 failures: 5-minute backoff (StateUnhealthy)

**Check rclone config:**
```bash
sudo -u 6dainas rclone listremotes
sudo -u 6dainas rclone rc --rc-addr=127.0.0.1:5572 core/stats
```

---

### 10. AI Telemetry reporting false anomalies

The EMA needs **at least 5 samples** before z-score detection activates. During the first ~2.5 minutes after startup, the engine skips anomaly detection.

If anomalies are being reported incorrectly:

```bash
# Check anomaly counts in observability
curl -s http://localhost:8080/v1/system/runtime-observability | \
  python3 -m json.tool | grep -A3 '"anomalies"'
```

The 3σ threshold means < 0.3% false positive rate for normally distributed metrics. If your system has highly variable latency by nature, the threshold can be adjusted in `common/utils/telemetry/ai_runtime.go` (`zScoreThreshold`).

---

## Log Locations

| Service | Log command |
|---------|-------------|
| All services | `journalctl -u 6dainas-* -f` |
| Gateway only | `journalctl -u 6dainas-gateway -f` |
| Message bus | `journalctl -u 6dainas-message-bus -f` |
| OTA progress | `cat /var/run/6dainas-update.json` |
| SQLite events | `sqlite3 /var/lib/6dainas/db/event-engine-v3.db "SELECT * FROM events ORDER BY id DESC LIMIT 10"` |
| Dead letter | `sqlite3 /var/lib/6dainas/db/event-engine-v3.db "SELECT * FROM dead_letter ORDER BY created_at DESC"` |

---

## Getting Help

- **GitHub Issues:** https://github.com/iampmpksamy/6dainas-os/issues
- **WhatsApp Support:** Join the 6DAiNAS Support channel
- **WhatsApp Dev Community:** For development and integration questions
