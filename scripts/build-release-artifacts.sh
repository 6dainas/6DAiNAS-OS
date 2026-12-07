#!/usr/bin/env bash

set -euo pipefail

version=${1:?Usage: build-release-artifacts.sh <version> <output-dir>}
output_dir=${2:?Usage: build-release-artifacts.sh <version> <output-dir>}
[[ ${version} =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z][0-9A-Za-z.-]*)?$ ]] || {
    echo "Invalid release version: ${version}" >&2
    exit 1
}

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
security_provisioner_dir="${repo_root}/installer/security"
security_provisioners=(provision-security.sh provision-security-sensors.sh)
for security_provisioner in "${security_provisioners[@]}"; do
    security_provisioner_path="${security_provisioner_dir}/${security_provisioner}"
    [[ -f ${security_provisioner_path} && ! -L ${security_provisioner_path} && -x ${security_provisioner_path} ]] || {
        echo "Security provisioner is missing or not executable: ${security_provisioner_path}" >&2
        exit 1
    }
    bash -n "${security_provisioner_path}"
done
ai_provisioner_dir="${repo_root}/installer/ai"
ai_executables=(provision-ollama.sh provision-ollama-cpu.sh run-ollama-cpu.sh 6dainas-ai-retry)
for ai_executable in "${ai_executables[@]}"; do
    ai_executable_path="${ai_provisioner_dir}/${ai_executable}"
    [[ -f ${ai_executable_path} && ! -L ${ai_executable_path} && -x ${ai_executable_path} ]] || {
        echo "AI runtime file is missing or not executable: ${ai_executable_path}" >&2
        exit 1
    }
    bash -n "${ai_executable_path}"
done
[[ -f ${ai_provisioner_dir}/ollama-pins.env && ! -L ${ai_provisioner_dir}/ollama-pins.env ]] || {
    echo "AI runtime pin file is missing or unsafe." >&2
    exit 1
}
grep -Fxq 'readonly SIXDAINAS_OLLAMA_IMAGE_VERSION="0.32.5"' \
    "${ai_provisioner_dir}/ollama-pins.env"
grep -Fxq 'readonly SIXDAINAS_OLLAMA_NETWORK="6dainas-ai-net"' \
    "${ai_provisioner_dir}/ollama-pins.env"
[[ -f installer/6dainas-uninstall.sh && ! -L installer/6dainas-uninstall.sh && \
   -x installer/6dainas-uninstall.sh ]] || {
    echo "Packaged uninstaller source is missing or not executable." >&2
    exit 1
}
bash -n installer/6dainas-uninstall.sh
mkdir -p "${output_dir}"
output_dir=$(realpath "${output_dir}")
[[ -z $(find "${output_dir}" -mindepth 1 -maxdepth 1 -print -quit) ]] || {
    echo "Output directory must be empty: ${output_dir}" >&2
    exit 1
}

work_dir=$(mktemp -d)
trap 'rm -rf -- "${work_dir}"' EXIT
cd "${repo_root}"

(cd apps/ui && pnpm run build)
(cd apps/ui-v2.0 && pnpm run build:sysroot)

release_version=${version#v}
commit=$(git rev-parse --short HEAD)
build_date=$(date -u +%Y-%m-%dT%H:%M:%SZ)
ldflags="-s -w -X main.commit=${commit} -X main.date=${build_date} \
-X github.com/IceWhaleTech/CasaOS-Gateway/common.Version=${release_version} \
-X github.com/IceWhaleTech/CasaOS-MessageBus/common.MessageBusVersion=${release_version} \
-X github.com/IceWhaleTech/CasaOS-UserService/common.Version=${release_version} \
-X github.com/IceWhaleTech/CasaOS/common.VERSION=${release_version} \
-X github.com/IceWhaleTech/CasaOS-LocalStorage/common.Version=${release_version} \
-X github.com/IceWhaleTech/CasaOS-AppManagement/common.AppManagementVersion=${release_version} \
-X main.version=${release_version}"

service_names=(gateway message-bus user-service core-api local-storage app-management cli)
service_dirs=(services/gateway services/message-bus services/user-service services/core-api services/storage-service services/app-management apps/cli)
service_bins=(6dainas-gateway 6dainas-message-bus 6dainas-user-service 6dainas 6dainas-local-storage 6dainas-app-management 6dainas-cli)
arch_specs=(amd64:amd64: arm64:arm64: arm-7:arm:7)

export GOOS=linux CGO_ENABLED=0 GOWORK="${repo_root}/go.work"
for spec in "${arch_specs[@]}"; do
    IFS=: read -r arch goarch goarm <<< "${spec}"
    export GOARCH=${goarch}
    unset GOARM
    [[ -z ${goarm} ]] || export GOARM=${goarm}
    arch_build="${work_dir}/bin-${arch}"
    mkdir -p "${arch_build}"

    for index in "${!service_names[@]}"; do
        service=${service_names[index]}
        service_dir=${service_dirs[index]}
        binary=${service_bins[index]}
        go build -ldflags "${ldflags}" -o "${arch_build}/${binary}" "./${service_dir}"

        stage="${work_dir}/stage-${arch}-${service}"
        mkdir -p "${stage}/build/sysroot/usr/bin"
        install -m755 "${arch_build}/${binary}" "${stage}/build/sysroot/usr/bin/${binary}"
        [[ ! -d ${service_dir}/build/sysroot ]] || cp -a "${service_dir}/build/sysroot/." "${stage}/build/sysroot/"
        if [[ -d ${service_dir}/build/scripts ]]; then
            cp -a "${service_dir}/build/scripts" "${stage}/build/"
        else
            mkdir -p "${stage}/build/scripts/migration/script.d" "${stage}/build/scripts/setup/script.d"
        fi
        if [[ ${service} == core-api ]]; then
            for security_provisioner in "${security_provisioners[@]}"; do
                install -Dm755 "${security_provisioner_dir}/${security_provisioner}" \
                    "${stage}/build/sysroot/usr/share/6dainas-os/security/${security_provisioner}"
            done
            for ai_executable in provision-ollama.sh provision-ollama-cpu.sh run-ollama-cpu.sh; do
                install -Dm755 "${ai_provisioner_dir}/${ai_executable}" \
                    "${stage}/build/sysroot/usr/share/6dainas-os/ai/${ai_executable}"
            done
            install -Dm755 "${ai_provisioner_dir}/6dainas-ai-retry" \
                "${stage}/build/sysroot/usr/bin/6dainas-ai-retry"
            install -Dm755 installer/6dainas-uninstall.sh \
                "${stage}/build/sysroot/usr/bin/6dainas-uninstall"
            install -Dm644 "${ai_provisioner_dir}/ollama-pins.env" \
                "${stage}/build/sysroot/usr/share/6dainas-os/ai/ollama-pins.env"
            chmod 0644 \
                "${stage}/build/sysroot/usr/lib/systemd/system/6dainas-ollama.service"
        fi
        install -Dm755 installer/6dainas-migrate-paths.sh "${stage}/build/scripts/6dainas-migrate-paths.sh"
        install -Dm755 installer/6dainas-migrate-paths-rollback.sh "${stage}/build/scripts/6dainas-migrate-paths-rollback.sh"
        tar -czf "${output_dir}/linux-${arch}-6dainas-${service}-${version}.tar.gz" -C "${stage}" .
    done

    if [[ ${arch} == amd64 ]]; then
        "${arch_build}/6dainas" -v >/dev/null
    fi
done

ui_stage="${work_dir}/stage-ui"
mkdir -p "${ui_stage}/build/sysroot" "${ui_stage}/build/scripts/migration/script.d" "${ui_stage}/build/scripts/setup/script.d"
cp -a apps/ui/build/sysroot/. "${ui_stage}/build/sysroot/"
cp -a apps/ui-v2.0/build/sysroot/. "${ui_stage}/build/sysroot/"
install -Dm755 installer/6dainas-migrate-paths.sh "${ui_stage}/build/scripts/6dainas-migrate-paths.sh"
install -Dm755 installer/6dainas-migrate-paths-rollback.sh "${ui_stage}/build/scripts/6dainas-migrate-paths-rollback.sh"
tar -czf "${output_dir}/linux-all-6dainas-${version}.tar.gz" -C "${ui_stage}" .

(cd "${output_dir}" && sha256sum *.tar.gz > checksums.txt)
"${repo_root}/scripts/validate-release-artifacts.sh" "${output_dir}" "${version}"
