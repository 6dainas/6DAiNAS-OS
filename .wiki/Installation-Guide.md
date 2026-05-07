# Installation Guide

---

## One-Line Install (Recommended)

```bash
curl -fsSL https://install.6dainas.cloud | bash
```

This runs the production installer which:
1. Detects your architecture (amd64 / arm64 / armv7)
2. Downloads the latest release tarball with SHA-256 verification
3. Installs all 7 service binaries to `/usr/bin/`
4. Installs the Vue SPA to `/usr/share/6dainas/www/`
5. Creates the `6dainas` system user
6. Installs and enables 7 hardened systemd service units
7. Creates `/DATA/{Documents,Downloads,Media}` with correct permissions
8. Performs a post-install health check

---

## System Requirements

| Component | Minimum | Recommended |
|-----------|---------|-------------|
| CPU | 1 core ARMv7+ / x86-64 | 4+ cores |
| RAM | 512 MB | 2 GB+ |
| OS Storage | 4 GB | 16 GB SSD |
| Data Storage | Any size | 2+ HDDs for mergerfs |
| OS | Ubuntu 22.04 / Debian 12 | Ubuntu 24.04 LTS |
| Kernel | 5.4+ | 6.x |
| Systemd | 245+ | 252+ |
| Docker | 20.10+ (optional) | Latest CE |

**Supported architectures:** `amd64`, `arm64`, `armv7`

**Tested platforms:**
- Ubuntu 22.04 LTS (Jammy) ✅
- Ubuntu 24.04 LTS (Noble) ✅
- Ubuntu 26.04 LTS (Plucky) ✅
- Debian 12 (Bookworm) ✅
- Raspberry Pi OS (64-bit) ✅
- Raspberry Pi OS (32-bit / armv7) ✅

---

## Manual Install

### 1. Download

```bash
# Get latest version tag
VERSION=$(curl -s https://api.github.com/repos/iampmpksamy/6dainas-os/releases/latest \
  | grep '"tag_name"' | cut -d'"' -f4)

# Detect architecture
ARCH=$(uname -m)
case $ARCH in
  x86_64)  ARCH_SUFFIX="amd64" ;;
  aarch64) ARCH_SUFFIX="arm64" ;;
  armv7l)  ARCH_SUFFIX="armv7" ;;
  *) echo "Unsupported: $ARCH"; exit 1 ;;
esac

# Download
curl -fsSL "https://github.com/iampmpksamy/6dainas-os/releases/download/${VERSION}/6dainas-os-${VERSION}-linux-${ARCH_SUFFIX}.tar.gz" \
  -o 6dainas-os.tar.gz

# Verify checksum
curl -fsSL "https://github.com/iampmpksamy/6dainas-os/releases/download/${VERSION}/checksums.sha256" \
  | grep "${ARCH_SUFFIX}" | sha256sum -c -
```

### 2. Install

```bash
sudo tar -xzf 6dainas-os.tar.gz -C /
```

### 3. Create system user

```bash
sudo useradd -r -s /usr/sbin/nologin -d /var/lib/6dainas 6dainas
sudo mkdir -p /var/lib/6dainas /etc/6dainas /var/log/6dainas
sudo chown -R 6dainas:6dainas /var/lib/6dainas /etc/6dainas /var/log/6dainas
```

### 4. Enable services

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now \
  6dainas-gateway \
  6dainas-main \
  6dainas-message-bus \
  6dainas-user-service \
  6dainas-app-management \
  6dainas-local-storage \
  6dainas-job-engine
```

### 5. Verify

```bash
# All 7 services should show "active (running)"
systemctl status 6dainas-* --no-pager | grep -E "●|Active:"

# Check health endpoint
curl -s http://localhost:8080/v1/system/health | python3 -m json.tool
```

---

## First-Time Setup

1. Open your browser to `http://<your-nas-ip>` (port 80)
2. The gateway serves the Vue SPA automatically
3. You'll be redirected to the setup wizard (POST /v1/users/init)
4. Create your admin account (username + password)
5. Complete the onboarding form
6. Access the full dashboard

---

## Post-Install: Optional Components

### Enable HTTPS with Caddy

```bash
sudo bash /usr/share/6dainas/setup-caddy.sh
# Follow the interactive wizard:
# - auto: Let's Encrypt automatic (public domain required)
# - internal: Self-signed mkcert (LAN only)
# - off: HTTP only (default)
```

### Install Docker CE (for app management)

```bash
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker 6dainas
sudo systemctl restart 6dainas-app-management
```

### Install Rclone (for cloud storage)

```bash
curl https://rclone.org/install.sh | sudo bash
sudo systemctl enable --now 6dainas-rclone
```

### Install mergerfs (for storage pooling)

```bash
sudo apt install mergerfs
```

---

## Upgrading

### Automatic OTA (Recommended)

The 7-phase Atomic OTA Engine handles upgrades:

```bash
sudo bash /usr/bin/6dainas-ota-v2.sh \
  "https://github.com/iampmpksamy/6dainas-os/releases/download/v2.1.0/6dainas-os-v2.1.0-linux-amd64.tar.gz" \
  "v2.1.0"
```

### Manual Upgrade

```bash
# Download new version (same as above)
# The OTA script handles the rest, or manually:
sudo systemctl stop 6dainas-*
sudo tar -xzf 6dainas-os-v2.1.0.tar.gz -C /
sudo systemctl start 6dainas-*
```

---

## Uninstalling

```bash
sudo bash /usr/share/6dainas/uninstall.sh
# Options: --purge (remove all data), --keep-data (keep /var/lib/6dainas)
```

---

## Troubleshooting

See the [Troubleshooting](Troubleshooting) wiki page for common issues.

Quick diagnostic:

```bash
# View all service logs (last 100 lines each)
for svc in gateway main message-bus user-service app-management local-storage job-engine; do
  echo "=== 6dainas-${svc} ==="
  journalctl -u "6dainas-${svc}" -n 20 --no-pager
done

# Check runtime observability
curl -s http://localhost:8080/v1/system/runtime-observability | python3 -m json.tool

# Check deep health (any non-200 response indicates issues)
curl -sv http://localhost:8080/v1/system/deep-health
```
