#!/bin/bash
#
# Promotes the app catalog shipped with this release to the default app store.
# The release packages it as /var/lib/6dainas-os/appstore/default.new (copied
# in with the sysroot); app-management loads /var/lib/6dainas-os/appstore/default.

set -e

DEFAULT_APPSTORE_PATH="/var/lib/6dainas-os/appstore/default"

if [ ! -d "${DEFAULT_APPSTORE_PATH}.new" ]; then
    # Leave the current store alone; moving it aside here used to leave the
    # system without any default store.
    echo "🟨 This release ships no default app store; keeping the current one."
    exit 0
fi

echo "🟩 Updating default appstore..."
rm -rf "${DEFAULT_APPSTORE_PATH}.old"
if [ -d "${DEFAULT_APPSTORE_PATH}" ]; then
    mv -f "${DEFAULT_APPSTORE_PATH}" "${DEFAULT_APPSTORE_PATH}.old"
fi

if ! mv -f "${DEFAULT_APPSTORE_PATH}.new" "${DEFAULT_APPSTORE_PATH}"; then
    echo "🟥 Failed to install the new default appstore... restoring the previous one..."
    if [ -d "${DEFAULT_APPSTORE_PATH}.old" ]; then
        rm -rf "${DEFAULT_APPSTORE_PATH}"
        mv -f "${DEFAULT_APPSTORE_PATH}.old" "${DEFAULT_APPSTORE_PATH}"
    fi
    exit 1
fi

rm -rf "${DEFAULT_APPSTORE_PATH}.old" || echo "🟨 Failed to remove old default appstore backup"
echo "✅ Default appstore updated."
