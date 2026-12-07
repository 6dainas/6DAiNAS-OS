#!/usr/bin/env bash

set -euo pipefail

release_dir=${1:?Usage: validate-release-artifacts.sh <release-dir> <version>}
version=${2:?Usage: validate-release-artifacts.sh <release-dir> <version>}

[[ ${version} =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z][0-9A-Za-z.-]*)?$ ]] || {
    echo "Invalid release version: ${version}" >&2
    exit 1
}
[[ -d ${release_dir} ]] || { echo "Release directory not found: ${release_dir}" >&2; exit 1; }

release_dir=$(realpath "${release_dir}")
work_dir=$(mktemp -d)
trap 'rm -rf -- "${work_dir}"' EXIT

architectures=(amd64 arm64 arm-7)
services=(gateway message-bus user-service local-storage app-management core-api cli)
expected_names="${work_dir}/expected"
actual_names="${work_dir}/actual"

for arch in "${architectures[@]}"; do
    for service in "${services[@]}"; do
        printf 'linux-%s-6dainas-%s-%s.tar.gz\n' "${arch}" "${service}" "${version}"
    done
done > "${expected_names}"
printf 'linux-all-6dainas-%s.tar.gz\n' "${version}" >> "${expected_names}"
sort -o "${expected_names}" "${expected_names}"

find "${release_dir}" -maxdepth 1 -type f -name '*.tar.gz' -printf '%f\n' | sort > "${actual_names}"
diff -u "${expected_names}" "${actual_names}"

while IFS= read -r archive_name; do
    archive="${release_dir}/${archive_name}"
    listing="${work_dir}/${archive_name}.list"
    tar -tzf "${archive}" > "${listing}"
    [[ -s ${listing} ]] || { echo "Empty archive: ${archive_name}" >&2; exit 1; }
    while IFS= read -r member; do
        member=${member#./}
        [[ ${member} != /* && ! ${member} =~ (^|/)\.\.(/|$) ]] || {
            echo "Unsafe archive member in ${archive_name}: ${member}" >&2
            exit 1
        }
    done < "${listing}"
done < "${expected_names}"

ui_archive="${release_dir}/linux-all-6dainas-${version}.tar.gz"
ui_listing="${work_dir}/linux-all-6dainas-${version}.tar.gz.list"
grep -Fxq './build/sysroot/var/lib/6dainas-os/www/index.html' "${ui_listing}"
grep -Fxq './build/sysroot/var/lib/6dainas-os/www/ui-v2/index.html' "${ui_listing}"
mkdir "${work_dir}/ui"
tar -xzf "${ui_archive}" -C "${work_dir}/ui"
grep -RqsF '/v1/security/attack-map' "${work_dir}/ui/build/sysroot/var/lib/6dainas-os/www/ui-v2/assets"

for arch in "${architectures[@]}"; do
    core_archive="${release_dir}/linux-${arch}-6dainas-core-api-${version}.tar.gz"
    core_listing="${work_dir}/linux-${arch}-6dainas-core-api-${version}.tar.gz.list"
    grep -Fxq './build/sysroot/usr/bin/6dainas' "${core_listing}"
    grep -Fxq './build/sysroot/etc/6dainas-os/casaos.conf.sample' "${core_listing}"
    grep -Fxq './build/sysroot/usr/share/6dainas-os/security/provision-security.sh' "${core_listing}"
    grep -Fxq './build/sysroot/usr/share/6dainas-os/security/provision-security-sensors.sh' "${core_listing}"
    grep -Fxq './build/sysroot/usr/share/6dainas-os/ai/provision-ollama.sh' "${core_listing}"
    grep -Fxq './build/sysroot/usr/share/6dainas-os/ai/provision-ollama-cpu.sh' "${core_listing}"
    grep -Fxq './build/sysroot/usr/share/6dainas-os/ai/run-ollama-cpu.sh' "${core_listing}"
    grep -Fxq './build/sysroot/usr/share/6dainas-os/ai/ollama-pins.env' "${core_listing}"
    grep -Fxq './build/sysroot/usr/bin/6dainas-ai-retry' "${core_listing}"
    grep -Fxq './build/sysroot/usr/bin/6dainas-uninstall' "${core_listing}"
    grep -Fxq './build/sysroot/usr/lib/systemd/system/6dainas-ollama.service' "${core_listing}"
    mkdir "${work_dir}/core-${arch}"
    tar -xzf "${core_archive}" -C "${work_dir}/core-${arch}"
    for provisioner in provision-security.sh provision-security-sensors.sh; do
        provisioner_path="${work_dir}/core-${arch}/build/sysroot/usr/share/6dainas-os/security/${provisioner}"
        [[ -f ${provisioner_path} && ! -L ${provisioner_path} && -x ${provisioner_path} ]] || {
            echo "Core ${arch} security provisioner is missing, linked, or not executable: ${provisioner}" >&2
            exit 1
        }
        bash -n "${provisioner_path}"
    done
    grep -Fq 'provision-security-sensors.sh' \
        "${work_dir}/core-${arch}/build/sysroot/usr/share/6dainas-os/security/provision-security.sh"
    ai_root="${work_dir}/core-${arch}/build/sysroot/usr/share/6dainas-os/ai"
    for ai_executable in provision-ollama.sh provision-ollama-cpu.sh run-ollama-cpu.sh; do
        ai_path="${ai_root}/${ai_executable}"
        [[ -f ${ai_path} && ! -L ${ai_path} && -x ${ai_path} ]] || {
            echo "Core ${arch} AI runtime file is missing, linked, or not executable: ${ai_executable}" >&2
            exit 1
        }
        bash -n "${ai_path}"
    done
    retry_path="${work_dir}/core-${arch}/build/sysroot/usr/bin/6dainas-ai-retry"
    [[ -f ${retry_path} && ! -L ${retry_path} && -x ${retry_path} ]] || {
        echo "Core ${arch} AI retry entrypoint is missing, linked, or not executable." >&2
        exit 1
    }
    bash -n "${retry_path}"
    uninstall_path="${work_dir}/core-${arch}/build/sysroot/usr/bin/6dainas-uninstall"
    [[ -f ${uninstall_path} && ! -L ${uninstall_path} && -x ${uninstall_path} ]] || {
        echo "Core ${arch} packaged uninstaller is missing, linked, or not executable." >&2
        exit 1
    }
    bash -n "${uninstall_path}"
    pins_path="${ai_root}/ollama-pins.env"
    grep -Fxq 'readonly SIXDAINAS_OLLAMA_IMAGE_VERSION="0.32.5"' "${pins_path}"
    grep -Fxq 'readonly SIXDAINAS_OLLAMA_AMD64_DIGEST="sha256:98c19ced6600f2924e80b92d701cd867d8f7ef0c4dde516c619484e31e47f103"' "${pins_path}"
    grep -Fxq 'readonly SIXDAINAS_OLLAMA_ARM64_DIGEST="sha256:669d630dea3baf232ed3f9fbf6780f8d440a780c70c940445a871853591b4a66"' "${pins_path}"
    grep -Fxq 'readonly SIXDAINAS_OLLAMA_MODEL="qwen3:0.6b"' "${pins_path}"
    grep -Fxq 'readonly SIXDAINAS_OLLAMA_MODEL_DIGEST="sha256:7df6b6e09427a769808717c0a93cadc4ae99ed4eb8bf5ca557c90846becea435"' "${pins_path}"
    grep -Fxq 'readonly SIXDAINAS_OLLAMA_NETWORK="6dainas-ai-net"' "${pins_path}"
    grep -Fq -- '--publish "127.0.0.1:${SIXDAINAS_OLLAMA_HOST_PORT}:${SIXDAINAS_OLLAMA_CONTAINER_PORT}/tcp"' \
        "${ai_root}/run-ollama-cpu.sh"
    grep -Fq -- '--cap-drop ALL' "${ai_root}/run-ollama-cpu.sh"
    grep -Fq -- '--read-only' "${ai_root}/run-ollama-cpu.sh"
    grep -Fq -- '--pids-limit 256' "${ai_root}/run-ollama-cpu.sh"
    grep -Fq -- '--log-driver local' "${ai_root}/run-ollama-cpu.sh"
    grep -Fq -- '--network "${SIXDAINAS_OLLAMA_NETWORK}"' "${ai_root}/run-ollama-cpu.sh"
    grep -Fq -- 'com.docker.network.bridge.enable_icc=false' "${ai_root}/provision-ollama-cpu.sh"
    grep -Fq -- "'{{.HostConfig.NetworkMode}}'" "${ai_root}/provision-ollama-cpu.sh"
    grep -Fq -- 'readonly phase_timeout_seconds=900' "${ai_root}/provision-ollama-cpu.sh"
    grep -Fq -- 'timeout --foreground --kill-after=10s' "${ai_root}/provision-ollama-cpu.sh"
    grep -Fq -- 'OLLAMA_MODEL_DIR=' "${ai_root}/provision-ollama-cpu.sh"
    ! grep -Fq 'OLLAMA_LLM_LIBRARY' "${ai_root}/run-ollama-cpu.sh"
    grep -Fq -- '\"num_gpu\":0' "${ai_root}/provision-ollama-cpu.sh"
    grep -Fq -- '\"think\":false' "${ai_root}/provision-ollama-cpu.sh"
    unit_path="${work_dir}/core-${arch}/build/sysroot/usr/lib/systemd/system/6dainas-ollama.service"
    [[ -f ${unit_path} && ! -L ${unit_path} && ! -x ${unit_path} ]] || {
        echo "Core ${arch} Ollama systemd unit has an unsafe file mode." >&2
        exit 1
    }
    grep -Fxq 'ExecStart=/usr/share/6dainas-os/ai/run-ollama-cpu.sh run' "${unit_path}"
    grep -Fxq 'Wants=docker.service network-online.target' "${unit_path}"
    ! grep -Fq 'Requires=docker.service' "${unit_path}"
    grep -Fxq 'Restart=always' "${unit_path}"
    grep -Fxq 'NoNewPrivileges=yes' "${unit_path}"
    grep -Fxq 'ProtectSystem=strict' "${unit_path}"
    grep -Fxq 'RestrictAddressFamilies=AF_UNIX' "${unit_path}"
    tar -xOf "${core_archive}" './build/sysroot/etc/6dainas-os/casaos.conf.sample' \
        > "${work_dir}/casaos-${arch}.conf"
    grep -Fxq '[security]' "${work_dir}/casaos-${arch}.conf"
    grep -Fxq '[copilot]' "${work_dir}/casaos-${arch}.conf"
    awk '$0 == "[copilot]" { in_copilot=1; next }
         /^\[/ { in_copilot=0 }
         in_copilot && $0 == "Enabled = true" { found=1 }
         END { exit !found }' "${work_dir}/casaos-${arch}.conf"
    grep -Fxq 'Endpoint = http://127.0.0.1:11435' "${work_dir}/casaos-${arch}.conf"
    grep -Fxq 'Model = qwen3:0.6b' "${work_dir}/casaos-${arch}.conf"
done

checksum_file="${release_dir}/checksums.txt"
[[ -s ${checksum_file} ]] || { echo 'checksums.txt is missing or empty' >&2; exit 1; }
awk 'NF != 2 || $2 ~ /\// { exit 1 }' "${checksum_file}"
awk '{ print $2 }' "${checksum_file}" | sort > "${work_dir}/checksum-names"
diff -u "${expected_names}" "${work_dir}/checksum-names"
(cd "${release_dir}" && sha256sum --check --strict checksums.txt)

echo "Validated 22 release packages for ${version}."
