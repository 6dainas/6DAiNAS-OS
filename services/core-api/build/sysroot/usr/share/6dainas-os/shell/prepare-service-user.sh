#!/usr/bin/env bash
#
# Prepares the system for a 6DAiNAS-OS service that runs as its own user
# (#24): gateway, message-bus and user-service. Each unit runs it as root
# (ExecStartPre=+) right before the service starts, so it also covers an
# update that restarts services without a reboot. Every step is idempotent.
#
#   prepare-service-user.sh gateway|message-bus|user-service
#   prepare-service-user.sh accounts
#
# "accounts" only creates the accounts and the shared directories. The
# installer runs it before starting the services: systemd resolves User=
# before it runs any ExecStartPre=, so the users must already exist.
#
# What it does:
#   - creates the group 6dainas and the service's user (groupadd/useradd:
#     systemd-sysusers refuses names that start with a digit);
#   - /run/6dainas-os becomes root:6dainas 3775 (setgid: files inherit the
#     group; sticky: a service can only replace its own files) and the
#     discovery files and service token in it become group-readable;
#   - /var/log/6dainas-os becomes root:6dainas 1775 and the service's own
#     log files are given to it;
#   - /var/lib/6dainas-os/audit gets a folder per audit log writer;
#   - the service's state moves out of directories only root may write:
#       gateway       /etc/6dainas-os/gateway.ini → gateway.d/gateway.ini
#                     (the old path stays as a symlink)
#       message-bus   db/message-bus.db           → message-bus/
#       user-service  db/user.db                  → user-service/
#                     /var/lib/6dainas-os/<id>/   → user-service/files/<id>/
#                     (user-service.conf is pointed at the new places)
#                     auth/ (role and token-revocation files it writes)
#     and that state is owned by the service's user.
#
# The services' own directories are writable by those services, so nothing
# here follows a link inside them: no chmod of their files (chmod follows
# symlinks), chown only with -h, mv -T, and cp only to a path that is absent.
#
# For tests: SIXDAINAS_PREPARE_ROOT runs it against a scratch tree,
# SIXDAINAS_PREPARE_NO_ACCOUNTS=1 skips account creation and chown/chgrp, and
# SIXDAINAS_PREPARE_ROOT_UID names the uid that stands in for root.

set -euo pipefail

readonly GROUP=6dainas
readonly ROOT="${SIXDAINAS_PREPARE_ROOT:-}"
readonly NO_ACCOUNTS="${SIXDAINAS_PREPARE_NO_ACCOUNTS:-0}"
# The uid whose files count as "root's" (tests run unprivileged).
readonly ROOT_UID="${SIXDAINAS_PREPARE_ROOT_UID:-0}"

readonly ETC="${ROOT}/etc/6dainas-os"
readonly DATA="${ROOT}/var/lib/6dainas-os"
readonly RUNTIME="${ROOT}/var/run/6dainas-os"
readonly LOGS="${ROOT}/var/log/6dainas-os"

SERVICE="${1:-}"
case "${SERVICE}" in
    gateway)      USER_NAME=6dainas-gateway ;;
    message-bus)  USER_NAME=6dainas-message-bus ;;
    user-service) USER_NAME=6dainas-user-service ;;
    accounts)     USER_NAME="" ;;
    *)
        echo "usage: $0 gateway|message-bus|user-service|accounts" >&2
        exit 2
        ;;
esac
readonly SERVICE USER_NAME
readonly ALL_USERS=(6dainas-gateway 6dainas-message-bus 6dainas-user-service)

log() { printf 'prepare-service-user[%s]: %s\n' "${SERVICE}" "$*"; }

set_owner() { # <owner:group> <path>...
    [[ "${NO_ACCOUNTS}" == 1 ]] || chown -h "$@"
}

set_owner_tree() { # <owner:group> <dir>
    [[ "${NO_ACCOUNTS}" == 1 ]] || chown -R -h "$1" "$2"
}

set_group() { # <path>...
    [[ "${NO_ACCOUNTS}" == 1 ]] || chgrp -h "${GROUP}" "$@"
}

ensure_accounts() {
    [[ "${NO_ACCOUNTS}" == 1 ]] && return 0
    if ! getent group "${GROUP}" >/dev/null; then
        groupadd --system "${GROUP}"
    fi
    local user shell=/usr/sbin/nologin
    [[ -x "${shell}" ]] || shell=/sbin/nologin
    [[ -x "${shell}" ]] || shell=/bin/false
    for user in "${ALL_USERS[@]}"; do
        if ! id -u "${user}" >/dev/null 2>&1; then
            useradd --system --user-group --no-create-home --home-dir / \
                --shell "${shell}" --comment "6DAiNAS ${user#6dainas-}" "${user}"
        fi
        if ! id -nG "${user}" | tr ' ' '\n' | grep -qx "${GROUP}"; then
            usermod -a -G "${GROUP}" "${user}"
        fi
    done
}

# The folder this service writes its audit log entries to.
audit_dir() {
    mkdir -p "${DATA}/audit/${USER_NAME}"
    set_owner "${USER_NAME}:${GROUP}" "${DATA}/audit/${USER_NAME}"
    chmod 2750 "${DATA}/audit/${USER_NAME}"
}

# Move <from> to <to> unless <to> already exists. When both exist the new
# location wins and the old file is kept aside, never deleted.
move_once() { # <from> <to>
    local from="$1" to="$2"
    [[ -e "${from}" || -L "${from}" ]] || return 0
    if [[ -e "${to}" || -L "${to}" ]]; then
        local aside
        aside="${from}.superseded-$(date -u +%Y%m%dT%H%M%SZ)"
        log "both ${from} and ${to} exist; keeping ${to}, moving the old one to ${aside}"
        mv -T -- "${from}" "${aside}"
        return 0
    fi
    mkdir -p "$(dirname "${to}")"
    mv -T -- "${from}" "${to}"
    log "moved ${from} → ${to}"
}

# A SQLite database together with its -wal/-shm/-journal companions.
move_database_once() { # <from.db> <to.db>
    local from="$1" to="$2" suffix
    [[ -e "${from}" ]] || return 0
    if [[ -e "${to}" ]]; then
        move_once "${from}" "${to}"
        for suffix in -wal -shm -journal; do
            [[ -e "${from}${suffix}" ]] && mv -T -- "${from}${suffix}" "${from}${suffix}.superseded-$(date -u +%Y%m%dT%H%M%SZ)"
        done
        return 0
    fi
    for suffix in -wal -shm -journal ""; do
        # The .db itself last, so a crash in between leaves it at the old
        # place, where the next run picks it up again.
        [[ -e "${from}${suffix}" ]] && move_once "${from}${suffix}" "${to}${suffix}"
    done
}

copy_sample_if_missing() { # <conf>
    local conf="$1"
    if [[ ! -e "${conf}" && -f "${conf}.sample" ]]; then
        cp -- "${conf}.sample" "${conf}"
        chmod 0644 "${conf}"
        log "created ${conf} from its sample"
    fi
}

prepare_shared_dirs() {
    mkdir -p "${RUNTIME}" "${LOGS}"
    set_owner "root:${GROUP}" "${RUNTIME}" "${LOGS}"
    chmod 3775 "${RUNTIME}"
    chmod 1775 "${LOGS}"

    # The audit log (#200): each writer has a folder only it may change (see
    # audit_dir), and the group may read, because the user service shows the
    # whole log. The setgid bit gives new files the group.
    mkdir -p "${DATA}/audit/root"
    set_owner "root:${GROUP}" "${DATA}/audit" "${DATA}/audit/root"
    chmod 2750 "${DATA}/audit" "${DATA}/audit/root"
    # Files from before the folder had the group.
    set_owner_tree "root:${GROUP}" "${DATA}/audit/root"

    # Every service reads the other services' addresses (*.url, routes.json)
    # to decide where the service token may be sent, and all of them need
    # the token itself.
    # Only root's files are touched: in the sticky directory nobody else can
    # swap them for a link. The services write theirs group-readable.
    local f
    shopt -s nullglob
    for f in "${RUNTIME}"/*.url "${RUNTIME}/routes.json" "${RUNTIME}/service-token"; do
        [[ -f "${f}" && ! -L "${f}" && "$(stat -c %u "${f}")" == "${ROOT_UID}" ]] || continue
        set_group "${f}"
        if [[ "${f}" == */service-token ]]; then
            chmod 0640 "${f}"
        else
            chmod g+r,g-wx,o-wx "${f}"
        fi
    done
    shopt -u nullglob
}

# Files a previous (root) run of this service left behind; the service
# rewrites them and, in the sticky runtime dir, may only replace its own.
give_runtime_files() { # <name>...
    local name f
    for name in "$@"; do
        f="${RUNTIME}/${name}"
        [[ -e "${f}" && ! -L "${f}" ]] || continue
        set_owner "${USER_NAME}:${GROUP}" "${f}"
    done
}

give_logs() { # <log base name>
    local f
    shopt -s nullglob
    for f in "${LOGS}/$1".log*; do
        [[ -f "${f}" && ! -L "${f}" ]] || continue
        set_owner "${USER_NAME}:${GROUP}" "${f}"
    done
    shopt -u nullglob
}

state_dir() { # <dir> <mode>
    mkdir -p "$1"
    set_owner_tree "${USER_NAME}:${GROUP}" "$1"
    chmod "$2" "$1"
}

prepare_gateway() {
    local dir="${ETC}/gateway.d" legacy="${ETC}/gateway.ini"
    mkdir -p "${dir}"
    # A real file at the old path is the current config (an installer or a
    # rollback wrote it after the move): it replaces the gateway.d copy,
    # which is kept aside.
    if [[ -f "${legacy}" && ! -L "${legacy}" ]]; then
        if [[ -e "${dir}/gateway.ini" || -L "${dir}/gateway.ini" ]]; then
            mv -T -- "${dir}/gateway.ini" "${dir}/gateway.ini.superseded-$(date -u +%Y%m%dT%H%M%SZ)"
        fi
        move_once "${legacy}" "${dir}/gateway.ini"
    fi
    # The file in gateway.d is always a regular file; a link there (which
    # only the gateway itself could have made) is set aside, not followed.
    if [[ -L "${dir}/gateway.ini" ]]; then
        mv -T -- "${dir}/gateway.ini" "${dir}/gateway.ini.link-$(date -u +%Y%m%dT%H%M%SZ)"
    fi
    if [[ ! -e "${dir}/gateway.ini" && -f "${ETC}/gateway.ini.sample" ]]; then
        # Copied in root's directory, then renamed in: rename replaces
        # whatever is at the target instead of writing through it.
        cp -- "${ETC}/gateway.ini.sample" "${ETC}/.gateway.ini.$$"
        mv -T -- "${ETC}/.gateway.ini.$$" "${dir}/gateway.ini"
        log "created ${dir}/gateway.ini from its sample"
    fi
    if [[ ! -e "${legacy}" && ! -L "${legacy}" ]]; then
        ln -s gateway.d/gateway.ini "${legacy}"
    fi
    state_dir "${dir}" 2750

    give_runtime_files gateway.pid management.url static.url routes.json
    give_logs gateway
    audit_dir
}

prepare_message_bus() {
    copy_sample_if_missing "${ETC}/message-bus.conf"
    local dir="${DATA}/message-bus"
    move_database_once "${DATA}/db/message-bus.db" "${dir}/message-bus.db"
    state_dir "${dir}" 0750

    # The runtime database is rebuilt at every start.
    rm -f -- "${RUNTIME}/message-bus.db" "${RUNTIME}/message-bus.db-wal" "${RUNTIME}/message-bus.db-shm"
    give_runtime_files message-bus.url message-bus.pid message-bus.sock
    give_logs message-bus
}

prepare_user_service() {
    local conf="${ETC}/user-service.conf"
    local dir="${DATA}/user-service" files="${DATA}/user-service/files"
    copy_sample_if_missing "${conf}"

    move_database_once "${DATA}/db/user.db" "${dir}/user.db"

    # Per-user folders (avatars) used to live straight in the data dir.
    local d name
    if [[ -L "${files}" ]]; then rm -f -- "${files}"; fi
    mkdir -p "${files}"
    shopt -s nullglob
    for d in "${DATA}"/*/; do
        name="$(basename "${d}")"
        [[ "${name}" =~ ^[0-9]+$ ]] || continue
        move_once "${DATA}/${name}" "${files}/${name}"
    done
    shopt -u nullglob

    # Point the config at the new places, but only where it still names the
    # old defaults: a custom path is left alone.
    if [[ -f "${conf}" ]]; then
        sed -i -E \
            -e 's#^([[:space:]]*DBPath[[:space:]]*=[[:space:]]*)/var/lib/6dainas-os/db/?[[:space:]]*$#\1/var/lib/6dainas-os/user-service#' \
            -e 's#^([[:space:]]*UserDataPath[[:space:]]*=[[:space:]]*)/var/lib/6dainas-os/?[[:space:]]*$#\1/var/lib/6dainas-os/user-service/files#' \
            "${conf}"
    fi
    state_dir "${dir}" 0750

    # Role and token-revocation files: written by the user service, read by
    # the gateway (group 6dainas) and the services that run as root.
    # Files a root run left (0600) become group-readable; the service writes
    # its own that way. Only root's files: chmod would follow a link.
    local f
    shopt -s nullglob
    for f in "${DATA}/auth"/*.json; do
        [[ -f "${f}" && ! -L "${f}" && "$(stat -c %u "${f}")" == "${ROOT_UID}" ]] && chmod 0640 "${f}"
    done
    shopt -u nullglob
    state_dir "${DATA}/auth" 2750

    give_runtime_files user-service.url user-service.pid
    give_logs user-service
    audit_dir
    give_logs user
}

main() {
    ensure_accounts
    prepare_shared_dirs
    case "${SERVICE}" in
        gateway)      prepare_gateway ;;
        message-bus)  prepare_message_bus ;;
        user-service) prepare_user_service ;;
        accounts)     ;;
    esac
}

main
