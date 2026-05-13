# 6DAiNAS-OS Safe Rebrand Architecture Guide
## Released and Developed by 6DAiNAS

---

# தமிழ் விளக்கம் (Tamil Guide)

# 6DAiNAS-OS Rebranding — Safe Production Strategy

## முக்கிய நோக்கம்

CasaOS-ஐ முழுவதும் fork செய்து, public branding மட்டும் "6DAiNAS-OS" ஆக மாற்ற வேண்டும்.

ஆனால்:

- Internal Go module paths
- Core filesystem paths
- Upstream compatibility

இவைகளை உடைக்காமல் maintain செய்ய வேண்டும்.

இந்த approach தான் long-term production stability மற்றும் monthly upstream update compatibility-க்கு safest method.

---

# Final Branding

## Product Name

```text
6DAiNAS-OS
```

## Branding Line

```text
Released and Developed by 6DAiNAS
```

---

# IMPORTANT ARCHITECTURE DECISION

## DO NOT CHANGE

இந்த internal values-ஐ change செய்யக்கூடாது:

```go
module github.com/IceWhaleTech/CasaOS
```

```text
/etc/casaos
/var/lib/casaos
/usr/share/casaos
```

இதனால்:

✅ Upstream sync easy
✅ Monthly updates merge easy
✅ No 500+ import conflicts
✅ No dependency hell
✅ Faster maintenance
✅ Stable production builds

---

# WHAT SHOULD BE REBRANDED

## Public Branding Only

Rename these:

| Component | New Name |
|---|---|
| Product Name | 6DAiNAS-OS |
| UI Branding | 6DAiNAS |
| Logo | 6DAiNAS Logo |
| Binary Names | 6dainas |
| Service Names | 6dainas-* |
| Release Files | 6dainas packages |
| Installer | 6dainas installer |
| Uninstaller | 6dainas-uninstall |
| Website | 6dainas domain |
| CLI Output | 6DAiNAS branding |

---

# SAFE REBRANDING STRUCTURE

```text
6DAiNAS-OS
    ↓
Branding Layer
    ↓
CasaOS Core Compatibility
    ↓
Upstream Sync Support
```

---

# STEP-BY-STEP IMPLEMENTATION GUIDE

# PHASE 1 — Create Fork Structure

## Step 1 — Create New GitHub Repositories

Create these repositories:

```text
6DAiNAS-OS
6DAiNAS-OS-UI
6DAiNAS-OS-Gateway
6DAiNAS-OS-MessageBus
6DAiNAS-OS-UserService
6DAiNAS-OS-AppManagement
```

---

## Step 2 — Clone Original Repositories

```bash
git clone https://github.com/IceWhaleTech/CasaOS.git
git clone https://github.com/IceWhaleTech/CasaOS-UI.git
git clone https://github.com/IceWhaleTech/CasaOS-Gateway.git
git clone https://github.com/IceWhaleTech/CasaOS-MessageBus.git
git clone https://github.com/IceWhaleTech/CasaOS-UserService.git
git clone https://github.com/IceWhaleTech/CasaOS-AppManagement.git
```

---

## Step 3 — Change Git Remote

Example:

```bash
cd CasaOS

git remote remove origin

git remote add origin https://github.com/6dainas/6DAiNAS-OS.git
```

Push:

```bash
git push -u origin main
```

Repeat for all repositories.

---

# PHASE 2 — KEEP GO MODULE PATHS

## VERY IMPORTANT

DO NOT CHANGE:

```go
module github.com/IceWhaleTech/CasaOS
```

DO NOT REPLACE:

```go
import "github.com/IceWhaleTech/CasaOS/..."
```

Reason:

If changed:

❌ 500+ imports break
❌ Upstream merge conflicts
❌ Go dependency resolution issues
❌ Monthly maintenance nightmare

---

# PHASE 3 — Rebrand UI

## Files to Modify

Inside:

```text
CasaOS-UI/src
```

Search:

```text
CasaOS
casaos
Casa
```

Replace with:

```text
6DAiNAS-OS
6DAiNAS
6dainas
```

---

## Replace Logos

Replace:

```text
logo.svg
casa-dark.svg
casa-white.svg
```

with:

```text
6dainas-logo.svg
```

---

## Build UI

```bash
pnpm install
pnpm build
```

---

# PHASE 4 — Rename Binary Outputs

## Rename Binaries

Change build output names:

| Old | New |
|---|---|
| casaos | 6dainas |
| casaos-gateway | 6dainas-gateway |
| casaos-message-bus | 6dainas-message-bus |
| casaos-user-service | 6dainas-user-service |
| casaos-app-management | 6dainas-app-management |

---

## Example

Find:

```bash
go build -o casaos
```

Replace:

```bash
go build -o 6dainas
```

---

# PHASE 5 — Rename Systemd Services

## Rename Service Files

| Old | New |
|---|---|
| casaos.service | 6dainas.service |
| casaos-gateway.service | 6dainas-gateway.service |
| casaos-user-service.service | 6dainas-user-service.service |

---

## Update ExecStart

Example:

```ini
ExecStart=/usr/bin/6dainas-gateway
```

---

## Reload Systemd

```bash
sudo systemctl daemon-reload
```

---

# PHASE 6 — KEEP INTERNAL FILESYSTEM PATHS

## DO NOT CHANGE

Keep:

```text
/etc/casaos
/var/lib/casaos
/usr/share/casaos
```

Reason:

These paths contain:

- SQLite databases
- App data
- UI files
- User configurations
- Docker metadata

Changing these paths can:

❌ Break apps
❌ Cause data loss
❌ Break updates
❌ Break AppStore compatibility

---

# PHASE 7 — Branding Changes in Installer

## Replace Installer Text

Search:

```text
CasaOS
```

Replace:

```text
6DAiNAS-OS
```

---

## Example Output

```text
Installing 6DAiNAS-OS...
Released and Developed by 6DAiNAS
```

---

# PHASE 8 — Rename Release Artifacts

## Example

Old:

```text
linux-all-casaos-v0.5.0.tar.gz
```

New:

```text
linux-all-6dainas-v0.5.0.tar.gz
```

---

# PHASE 9 — Monthly Upstream Sync

## Add Upstream Remote

```bash
git remote add upstream https://github.com/IceWhaleTech/CasaOS.git
```

---

## Fetch Updates

```bash
git fetch upstream
```

---

## Merge Updates

```bash
git merge upstream/main
```

---

# PHASE 10 — Build Testing

## Test All Services

```bash
systemctl status 6dainas
systemctl status 6dainas-gateway
systemctl status 6dainas-user-service
```

---

## Verify UI

Open:

```text
http://SERVER-IP
```

---

## Verify Docker Apps

```bash
docker ps
```

---

# PRODUCTION SAFETY RULES

## NEVER CHANGE

❌ Go module paths
❌ Internal CasaOS directories
❌ Upstream dependency names
❌ OAuth URLs
❌ Core Docker image namespaces

---

# FINAL RECOMMENDED ARCHITECTURE

```text
Public Branding:
    6DAiNAS-OS

Internal Compatibility:
    CasaOS Core
```

---

# BENEFITS OF THIS METHOD

| Benefit | Result |
|---|---|
| Easy Upstream Sync | Monthly updates easy |
| Stable Production | Less breakage |
| No Import Rewrite | Faster development |
| No Massive Merge Conflicts | Easier maintenance |
| Better Compatibility | Existing apps work |

---

# FINAL BRANDING TEXT

```text
6DAiNAS-OS
Released and Developed by 6DAiNAS
```

---

---

# ENGLISH GUIDE

# 6DAiNAS-OS Safe Rebrand Production Guide

## Main Objective

Fork CasaOS and fully rebrand the public-facing product as:

```text
6DAiNAS-OS
```

while keeping:

- internal Go module compatibility
- upstream sync compatibility
- filesystem stability
- production safety

This is the safest and most maintainable long-term architecture.

---

# Final Branding

## Product Name

```text
6DAiNAS-OS
```

## Branding Line

```text
Released and Developed by 6DAiNAS
```

---

# CRITICAL DECISION

## DO NOT CHANGE

Keep these untouched:

```go
module github.com/IceWhaleTech/CasaOS
```

and:

```text
/etc/casaos
/var/lib/casaos
/usr/share/casaos
```

Reason:

- avoids breaking 500+ imports
- keeps upstream sync easy
- prevents dependency issues
- reduces maintenance complexity

---

# WHAT TO REBRAND

## Public Branding Layer

Rename:

- UI branding
- logos
- binaries
- service names
- installer text
- release packages
- CLI output
- website branding

---

# Recommended Architecture

```text
6DAiNAS-OS
    ↓
Branding Layer
    ↓
CasaOS Core Compatibility
    ↓
Upstream Sync Support
```

---

# STEP-BY-STEP GUIDE

# PHASE 1 — Fork Repositories

Create:

```text
6DAiNAS-OS
6DAiNAS-OS-UI
6DAiNAS-OS-Gateway
6DAiNAS-OS-MessageBus
6DAiNAS-OS-UserService
6DAiNAS-OS-AppManagement
```

---

# PHASE 2 — Clone Original Sources

```bash
git clone https://github.com/IceWhaleTech/CasaOS.git
```

Repeat for all repositories.

---

# PHASE 3 — Change Git Remote

```bash
git remote remove origin

git remote add origin https://github.com/6dainas/6DAiNAS-OS.git
```

---

# PHASE 4 — KEEP GO MODULES UNCHANGED

Do NOT modify:

```go
module github.com/IceWhaleTech/CasaOS
```

Do NOT rewrite imports.

This avoids:

- import failures
- merge conflicts
- dependency resolution issues

---

# PHASE 5 — UI Rebranding

Replace:

```text
CasaOS
```

with:

```text
6DAiNAS-OS
```

inside UI files.

---

# PHASE 6 — Binary Rename

Rename binaries:

```text
casaos → 6dainas
```

Example:

```bash
go build -o 6dainas
```

---

# PHASE 7 — Systemd Service Rename

Rename:

```text
casaos.service
```

into:

```text
6dainas.service
```

Update:

```ini
ExecStart=/usr/bin/6dainas
```

---

# PHASE 8 — KEEP INTERNAL PATHS

Do NOT rename:

```text
/etc/casaos
/var/lib/casaos
```

These paths contain:

- databases
- app data
- docker metadata
- configurations

Changing them increases risk massively.

---

# PHASE 9 — Rename Release Packages

Example:

```text
linux-all-6dainas-v0.5.0.tar.gz
```

---

# PHASE 10 — Monthly Upstream Sync

```bash
git remote add upstream https://github.com/IceWhaleTech/CasaOS.git
```

Fetch:

```bash
git fetch upstream
```

Merge:

```bash
git merge upstream/main
```

---

# PHASE 11 — Testing

Check services:

```bash
systemctl status 6dainas
```

Check Docker:

```bash
docker ps
```

Check UI:

```text
http://SERVER-IP
```

---

# FINAL RECOMMENDATION

## Best Production Strategy

```text
Public Branding = 6DAiNAS-OS
Internal Compatibility = CasaOS Core
```

This provides:

✅ stable builds
✅ easier maintenance
✅ upstream compatibility
✅ fewer merge conflicts
✅ safer updates

---

# FINAL BRANDING

```text
6DAiNAS-OS
Released and Developed by 6DAiNAS
```

