#!/usr/bin/env bash
# Scenario 05 — Upgrade v0.5.x → v0.6.0 validation.
#
# Pre-seeds a legacy v0.5.x install layout (etc/casaos with user-edited
# live configs, var/lib/casaos with DBs + 5 apps, /DATA/AppData with
# user data), then runs install.sh -p /build.
#
# Verifies:
#   - migration hook FIRES (legacy /etc/casaos detected)
#   - migration script runs successfully → moves all 5 path roots
#   - compat symlinks created (/etc/casaos → /etc/6dainas-os, etc.)
#   - user-edited live configs preserved with content intact (NOT overwritten
#     by sysroot copy — only .sample gets refreshed)
#   - SQLite DBs intact at new path
#   - installed apps' compose files moved + sed-rewritten to new paths
#   - /DATA/AppData/ untouched (it's a separate path root, not in migration map)
#   - all binaries deployed
#   - all systemd units active (mocked)
#   - banner shows

set -uo pipefail

# shellcheck source=../../migration/lib/assert.sh
. /test/lib/assert.sh
# shellcheck source=../lib/security-release-assertions.sh
. /test/lib/security-release-assertions.sh
# shellcheck source=../lib/ai-release-assertions.sh
. /test/lib/ai-release-assertions.sh

printf "\n\033[1m═══ Scenario 05 — upgrade v0.5.x → v0.6.0 ═══\033[0m\n"

if [[ ! -d /build ]]; then
    printf "\033[0;31mFAIL: /build not mounted\033[0m\n" >&2
    exit 1
fi

# ── Pre-seed a realistic v0.5.x install ──────────────────────────────────
printf "\n  seeding v0.5.x install layout...\n"
mkdir -p /etc/casaos/start.d \
         /var/run/casaos \
         /var/log/casaos \
         /var/lib/casaos/db \
         /var/lib/casaos/apps \
         /var/lib/casaos/appstore \
         /var/lib/casaos/www \
         /usr/share/casaos/shell \
         /DATA/AppData/testapp-1/data \
         /DATA/AppData/testapp-2/data

# User-edited live configs (must survive migration)
cat > /etc/casaos/casaos.conf <<'EOF'
# User-modified config — must NOT be lost in upgrade
[app]
DBPath = /var/lib/casaos
LogPath = /var/log/casaos
EOF
echo "user-edited-marker-CASAOS-CONF" >> /etc/casaos/casaos.conf
cat > /etc/casaos/gateway.ini <<'EOF'
[gateway]
port=80
user-port-customization=true
EOF

# Fake SQLite DBs with recognizable content
echo "FAKE_USER_DB_SQLITE_HEADER_xxxx" > /var/lib/casaos/db/user.db
echo "FAKE_CASAOS_DB_xxxx"             > /var/lib/casaos/db/casaOS.db
echo "FAKE_MESSAGE_BUS_DB_xxxx"        > /var/lib/casaos/db/message-bus.db

# 5 fake installed apps with compose files referencing /DATA/AppData/$AppID
for i in 1 2 3 4 5; do
    mkdir -p /var/lib/casaos/apps/testapp-${i}
    cat > /var/lib/casaos/apps/testapp-${i}/docker-compose.yml <<EOF
name: testapp-${i}
services:
  app:
    image: nginx:alpine
    volumes:
      - /DATA/AppData/testapp-${i}/data:/data
EOF
done

# Fake user data in /DATA/AppData (separate path; must NOT be touched)
echo "user-app-data-DO-NOT-LOSE-1" > /DATA/AppData/testapp-1/data/important.txt
echo "user-app-data-DO-NOT-LOSE-2" > /DATA/AppData/testapp-2/data/important.txt

# Capture sha256 of pre-existing app data for post-check
PRE_DATA_HASH=$(sha256sum /DATA/AppData/testapp-1/data/important.txt /DATA/AppData/testapp-2/data/important.txt | awk '{print $1}' | sha256sum | awk '{print $1}')

printf "  seeded: %s legacy files, /DATA/AppData with 2 user files\n" "$(find /etc/casaos /var/run/casaos /var/log/casaos /var/lib/casaos /usr/share/casaos -type f | wc -l)"

# ── Run install.sh -p /build ──────────────────────────────────────────────
printf "\n  running install.sh -p /build (upgrade path)...\n"
INSTALL_BUILD=/tmp/security-upgrade-build
prepare_mocked_security_install_build /build "${INSTALL_BUILD}" \
    /test/lib/mock-security-provisioner.sh
replace_ai_implementation_in_build "${INSTALL_BUILD}" \
    /test/lib/mock-ai-provisioner.sh
rm -f /tmp/security-provisioner-invocations.log /tmp/mock-ai-provisioner.log \
    /tmp/mock-ai-provisioner-fail /tmp/mock-systemctl-log
SIXDAINAS_INSTALL_VALIDATION=1 \
SIXDAINAS_REAL_SECURITY_PROVISIONER=/build/sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh \
    bash /test/installer/install.sh -p "${INSTALL_BUILD}" > /tmp/install.log 2>&1
INSTALL_EC=$?
assert_exit_code "${INSTALL_EC}" 0 "install.sh exit 0"
assert_security_provisioner_invoked_once /tmp/security-provisioner-invocations.log
assert_ai_provisioner_invoked_once install
assert_file_contains /var/lib/6dainas-os/ai/status.json \
    '"state":"ready"' "upgrade install records local AI ready"

# ── Migration hook DID trigger ───────────────────────────────────────────
if grep -q "Detected v0.5.x install" /tmp/install.log; then
    _pass "migration hook correctly fired (legacy /etc/casaos was present)"
else
    _fail "migration hook DID NOT fire — upgrade detection broken"
fi
if grep -qE "═══ STAGE [0-9] —" /tmp/install.log; then
    _pass "migration script ran through its stages"
else
    _fail "migration script did not run its stages"
fi

# ── Post-migration: new paths exist as real dirs ──────────────────────────
assert_dir_exists "/etc/6dainas-os"                  "/etc/6dainas-os present"
assert_dir_exists "/var/run/6dainas-os"              "/var/run/6dainas-os present"
assert_dir_exists "/var/log/6dainas-os"              "/var/log/6dainas-os present"
assert_dir_exists "/var/lib/6dainas-os"              "/var/lib/6dainas-os present"
assert_dir_exists "/usr/share/6dainas-os"            "/usr/share/6dainas-os present"

# ── Legacy paths are now compat symlinks ──────────────────────────────────
assert_symlink_to "/etc/casaos"        "/etc/6dainas-os"        "/etc/casaos → /etc/6dainas-os symlink"
assert_symlink_to "/var/run/casaos"    "/var/run/6dainas-os"    "/var/run/casaos symlink"
assert_symlink_to "/var/log/casaos"    "/var/log/6dainas-os"    "/var/log/casaos symlink"
assert_symlink_to "/var/lib/casaos"    "/var/lib/6dainas-os"    "/var/lib/casaos symlink"
assert_symlink_to "/usr/share/casaos"  "/usr/share/6dainas-os"  "/usr/share/casaos symlink"

# ── User-edited live config preserved ─────────────────────────────────────
assert_file_exists "/etc/6dainas-os/casaos.conf"   "casaos.conf moved to new path"
assert_file_contains "/etc/6dainas-os/casaos.conf" "user-edited-marker-CASAOS-CONF" \
    "user marker still in casaos.conf (NOT overwritten by sysroot copy)"
assert_file_contains "/etc/6dainas-os/gateway.ini" "user-port-customization=true" \
    "user customization in gateway.ini preserved"

# ── Sample configs deployed alongside (refreshed by sysroot copy) ─────────
assert_file_exists "/etc/6dainas-os/casaos.conf.sample" "casaos.conf.sample deployed"
assert_file_exists "/etc/6dainas-os/gateway.ini.sample" "gateway.ini.sample deployed"

# Provisioning merges only its bounded security settings while retaining the
# administrator's existing live configuration.
assert_file_contains "/etc/6dainas-os/casaos.conf" "^\\[security\\]$" \
    "security provisioner merged the security section into legacy live config"
assert_file_contains "/etc/6dainas-os/casaos.conf" \
    "GeoIPMMDBPath = /var/lib/6dainas-os/security/DBIP-City-Lite.mmdb" \
    "security provisioner selected the packaged GeoIP runtime path"

# ── SQLite DBs preserved ──────────────────────────────────────────────────
assert_file_exists "/var/lib/6dainas-os/db/user.db"        "user.db moved"
assert_file_contains "/var/lib/6dainas-os/db/user.db" "FAKE_USER_DB_SQLITE_HEADER" \
    "user.db content intact (not zero'd)"
assert_file_exists "/var/lib/6dainas-os/db/casaOS.db"      "casaOS.db moved"
assert_file_exists "/var/lib/6dainas-os/db/message-bus.db" "message-bus.db moved"

# ── App compose files migrated + path-rewritten ───────────────────────────
for i in 1 5; do
    assert_file_exists "/var/lib/6dainas-os/apps/testapp-${i}/docker-compose.yml" \
        "testapp-${i} compose at new path"
    # /DATA/AppData refs UNCHANGED (separate from /var/lib/casaos rename)
    assert_file_contains "/var/lib/6dainas-os/apps/testapp-${i}/docker-compose.yml" \
        "/DATA/AppData/testapp-${i}/data" "testapp-${i} /DATA/AppData ref preserved"
done

# ── /DATA/AppData untouched (NOT in migration path map) ───────────────────
assert_file_exists "/DATA/AppData/testapp-1/data/important.txt" "user data file preserved"
assert_file_contains "/DATA/AppData/testapp-1/data/important.txt" "user-app-data-DO-NOT-LOSE-1" \
    "user data content intact"
POST_DATA_HASH=$(sha256sum /DATA/AppData/testapp-1/data/important.txt /DATA/AppData/testapp-2/data/important.txt | awk '{print $1}' | sha256sum | awk '{print $1}')
assert_eq "${POST_DATA_HASH}" "${PRE_DATA_HASH}" "all /DATA/AppData files byte-identical pre/post"

# ── New binaries deployed ─────────────────────────────────────────────────
for bin in 6dainas-gateway 6dainas-message-bus 6dainas-user-service \
           6dainas 6dainas-local-storage 6dainas-app-management; do
    assert_file_exists "/usr/bin/${bin}" "binary ${bin} installed"
done

# ── UI 2.0 + Cyber Attack Map release payload ──────────────────────────
assert_security_release_payload "/"
assert_ai_release_payload "/" /build/sysroot

# ── Banner shown ──────────────────────────────────────────────────────────
if grep -q "6DAiNAS-OS v.* is running at" /tmp/install.log; then
    _pass "welcome banner shown (install completed)"
else
    _fail "banner missing — install incomplete"
fi

# ── Migration backup tarballs preserved ───────────────────────────────────
BACKUP=$(ls -d /var/lib/6dainas-os.migration-backup-* 2>/dev/null | head -1)
[[ -d "${BACKUP}" ]] && _pass "migration backup preserved at ${BACKUP}" || _fail "no migration backup found"

assert_summary
