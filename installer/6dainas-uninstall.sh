#!/usr/bin/env bash
# 6DAiNAS-OS uninstaller. It intentionally preserves user data and Docker by
# default; potentially destructive cleanup requires an explicit flag.
set -euo pipefail

readonly SERVICE_UNITS=(
  6dainas-backup.timer
  6dainas-backup.service
  6dainas-gateway.service
  6dainas-message-bus.service
  6dainas-user-service.service
  6dainas.service
  6dainas-local-storage.service
  6dainas-local-storage-first.service
  6dainas-app-management.service
  6dainas-ollama.service
)
readonly BINARIES=(
  6dainas
  6dainas-gateway
  6dainas-message-bus
  6dainas-user-service
  6dainas-local-storage
  6dainas-app-management
  6dainas-ai-retry
  casaos
  casaos-gateway
  casaos-message-bus
  casaos-user-service
  casaos-local-storage
  casaos-app-management
)

purge_data=false
purge_app_data=false
assume_yes=false

usage() {
  cat <<'EOF'
Usage: 6dainas-uninstall [--purge-data] [--purge-app-data] [--yes]

Removes 6DAiNAS-OS programs and service units while preserving configuration,
databases, logs, apps, and Docker by default.

  --purge-data      Also remove 6DAiNAS-OS configuration, state, runtime, and logs.
  --purge-app-data  Also remove /DATA/AppData (requires --purge-data).
  --yes             Do not ask for the final confirmation.
EOF
}

die() {
  printf 'ERROR: %s\n' "$*" >&2
  exit 1
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --purge-data) purge_data=true ;;
    --purge-app-data) purge_app_data=true ;;
    --yes) assume_yes=true ;;
    --help|-h) usage; exit 0 ;;
    *) die "unknown option: $1" ;;
  esac
  shift
done

[[ ${EUID} -eq 0 ]] || die 'run this command as root (for example: sudo 6dainas-uninstall)'
if ${purge_app_data} && ! ${purge_data}; then
  die '--purge-app-data requires --purge-data'
fi

if ! ${assume_yes}; then
  printf 'This will remove 6DAiNAS-OS programs and services'
  ${purge_data} && printf ', plus its configuration and state'
  ${purge_app_data} && printf ', plus /DATA/AppData'
  printf '. Continue? [y/N] '
  read -r confirmation
  [[ ${confirmation} =~ ^[Yy]$ ]] || { printf 'Cancelled.\n'; exit 0; }
fi

for unit in "${SERVICE_UNITS[@]}"; do
  systemctl disable --now "${unit}" 2>/dev/null || true
  rm -f "/etc/systemd/system/${unit}" \
        "/usr/lib/systemd/system/${unit}" \
        "/lib/systemd/system/${unit}"
done
systemctl daemon-reload

# Remove only the OS-owned local AI container. A user-installed Ollama image,
# container, or a conflicting administrator container is never stopped or
# deleted by the 6DAiNAS uninstaller.
if command -v docker >/dev/null 2>&1 \
   && docker container inspect 6dainas-ollama-cpu >/dev/null 2>&1; then
  ai_owner=$(docker container inspect --format \
    '{{ index .Config.Labels "io.6dainas.component" }}' \
    6dainas-ollama-cpu 2>/dev/null || true)
  if [[ ${ai_owner} == ollama-cpu ]]; then
    docker container rm --force 6dainas-ollama-cpu >/dev/null 2>&1 || true
  else
    printf 'Preserving administrator container named 6dainas-ollama-cpu.\n'
  fi
fi

# Remove only the isolated bridge created and labeled by this OS. A network
# with the reserved name but no ownership label belongs to the administrator.
if command -v docker >/dev/null 2>&1 \
   && docker network inspect 6dainas-ai-net >/dev/null 2>&1; then
  ai_network_owner=$(docker network inspect --format \
    '{{ index .Labels "io.6dainas.component" }}' \
    6dainas-ai-net 2>/dev/null || true)
  if [[ ${ai_network_owner} == ollama-cpu-network ]]; then
    docker network rm 6dainas-ai-net >/dev/null 2>&1 || \
      printf 'Managed AI network is still in use and was preserved.\n'
  else
    printf 'Preserving administrator network named 6dainas-ai-net.\n'
  fi
fi

for binary in "${BINARIES[@]}"; do
  rm -f "/usr/bin/${binary}" "/usr/local/bin/${binary}"
done
rm -f /usr/bin/6dainas-uninstall /usr/local/bin/6dainas-uninstall
rm -f /usr/lib/tmpfiles.d/6dainas-os.conf /etc/tmpfiles.d/6dainas-os.conf
rm -f /usr/lib/sysusers.d/6dainas-os.conf

# Before the pool below is unmounted, so that it covers every disk in it.
if ${purge_app_data}; then
  rm -rf /DATA/AppData
fi
if ${purge_data}; then
  # With a storage pool (#201), the files of /DATA on the system disk are in
  # /var/lib/6dainas-os/files. They are user data: put them back in /DATA.
  # Files on the pool's other disks stay on those disks.
  readonly pool_files=/var/lib/6dainas-os/files
  rmdir "${pool_files}" 2>/dev/null || true # empty: nothing to keep
  if [[ -d ${pool_files} ]]; then
    if [[ $(findmnt -n -o FSTYPE /DATA 2>/dev/null || true) == fuse.mergerfs ]]; then
      umount /DATA 2>/dev/null || true
    fi
    rmdir /DATA 2>/dev/null || true
    if [[ ! -e /DATA ]] && mv -T "${pool_files}" /DATA; then
      printf 'The storage pool was taken apart. Files on its other disks are still on those disks.\n'
    else
      printf 'Your files from /DATA were kept in %s.\n' "${pool_files}"
    fi
  fi
  rm -rf /etc/6dainas-os /var/log/6dainas-os \
         /var/run/6dainas-os /run/6dainas-os /usr/share/6dainas-os \
         /etc/casaos /var/lib/casaos /var/log/casaos /var/run/casaos \
         /usr/share/casaos
  if [[ -d ${pool_files} ]]; then
    find /var/lib/6dainas-os -mindepth 1 -maxdepth 1 ! -name files -exec rm -rf {} +
  else
    rm -rf /var/lib/6dainas-os
  fi
  # The service accounts own files only in the trees removed above (#24).
  for account in 6dainas-gateway 6dainas-message-bus 6dainas-user-service; do
    if id -u "${account}" >/dev/null 2>&1; then
      userdel "${account}" >/dev/null 2>&1 || printf 'Could not remove the user %s.\n' "${account}"
    fi
  done
  if getent group 6dainas >/dev/null 2>&1; then
    groupdel 6dainas >/dev/null 2>&1 || printf 'Could not remove the group 6dainas.\n'
  fi
fi

printf '6DAiNAS-OS has been removed. Docker and user data were %s.\n' \
  "$(${purge_data} && printf 'removed only when explicitly requested' || printf 'preserved')"
