#!/bin/bash
# Turns on the nightly configuration backup (#199). Whether it makes one is a
# setting (/etc/6dainas-os/backup.conf). A NAS must install and update without
# the timer too, so a failure, such as a masked unit, is only reported.
set -e

systemctl daemon-reload
systemctl enable --force --no-ask-password 6dainas-backup.timer \
    && systemctl restart 6dainas-backup.timer \
    || echo "Could not turn on 6dainas-backup.timer; there will be no nightly backups."
