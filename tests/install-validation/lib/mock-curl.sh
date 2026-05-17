#!/usr/bin/env bash
# Mock curl wrapper. Only intercepts requests for the uninstall script
# (install.6dainas.cloud/uninstall.sh) — emits a dummy file so install.sh
# can complete without network. All other curl invocations are passed
# through to the real curl binary at /usr/bin/curl.

REAL_CURL=/usr/bin/curl

# Scan args for the uninstall URL pattern
for arg in "$@"; do
    case "$arg" in
        *install.6dainas.cloud/uninstall.sh*)
            cat <<'EOF'
#!/bin/bash
# Stub uninstall script (created by test mock for sealed container test).
echo "6DAiNAS-OS uninstall (mock — not for production)"
EOF
            exit 0
            ;;
    esac
done

# Real curl for everything else
exec "${REAL_CURL}" "$@"
