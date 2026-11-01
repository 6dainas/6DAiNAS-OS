#!/usr/bin/env bash
# verify_units.sh <services-dir>
# Copies the 6DAiNAS unit files into a throwaway root with stub binaries and
# runs `systemd-analyze verify` and `systemd-analyze security --offline` on
# them. Touches nothing outside the throwaway root.
set -u
src=$1
root=$(mktemp -d /tmp/claude-0/-home-user-6dainas-os/ee49e82d-2a74-5516-84f6-473234a9d9c4/scratchpad/unitroot-XXXX)
mkdir -p "$root/usr/lib/systemd/system" "$root/usr/bin"
units=$(ls "$src"/*/build/sysroot/usr/lib/systemd/system/*.service)
cp /usr/lib/systemd/system/*.target /usr/lib/systemd/system/*.slice "$root/usr/lib/systemd/system/" 2>/dev/null
for u in $units; do cp "$u" "$root/usr/lib/systemd/system/"; done
for b in 6dainas 6dainas-gateway 6dainas-message-bus 6dainas-user-service 6dainas-local-storage 6dainas-app-management rclone mkdir rm; do
  printf '#!/bin/sh\nexit 0\n' > "$root/usr/bin/$b"; chmod +x "$root/usr/bin/$b"
done
echo "## systemd-analyze verify (stub binaries in a temp root)"
for u in "$root"/usr/lib/systemd/system/*.service; do
  out=$(systemd-analyze verify --root="$root" "$u" 2>&1 | grep -v -E 'docker.service|network.target' )
  echo "$(basename "$u"): ${out:-ok}"
done
echo
echo "## systemd-analyze security --offline=yes (overall exposure; lower is better)"
for u in "$root"/usr/lib/systemd/system/*.service; do
  printf '%-40s %s\n' "$(basename "$u")" "$(systemd-analyze security --offline=yes --root="$root" --no-pager "$u" 2>&1 | grep -o 'exposure level.*' | sed 's/exposure level for [^:]*: //')"
done
rm -rf "$root"
