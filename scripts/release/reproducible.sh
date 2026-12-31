# shellcheck shell=bash
# Sourced by the release scripts so that building the same commit twice gives
# the same files (#42): every timestamp is the commit's own time.
if [[ -z "${SOURCE_DATE_EPOCH:-}" ]]; then
    SOURCE_DATE_EPOCH="$(git log -1 --format=%ct 2>/dev/null || date +%s)"
fi
export SOURCE_DATE_EPOCH

# reproducible_tar <file.tar.gz> <directory>
reproducible_tar() {
    tar --sort=name --mtime="@${SOURCE_DATE_EPOCH}" --owner=0 --group=0 --numeric-owner \
        -cf - -C "$2" . | gzip -n > "$1"
}
