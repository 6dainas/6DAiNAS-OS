# Configuration backups

6DAiNAS-OS backs up its own configuration every night, around 03:30. A NAS that
was off at that time does it after it starts. See #199 for the background.

**In a backup:** accounts and passwords, settings, the databases, the compose
files of the apps and the key their passwords derive from, the alert settings,
the password of the shared folders, and the service logs.

**Not in a backup:** your files in `/DATA`, and what apps store in `AppData`.

A backup holds password hashes and app secrets. Keep a downloaded one private.

## In the UI

UI 2.0, Settings > System > Configuration backups:

- turn the nightly backup on or off, and choose how many to keep (7 at first);
- save to another disk, in its folder `6dainas-os-backups`. Backups on the
  system disk are lost with that disk. When the chosen disk is not connected,
  the backup fails and raises an alert; it never goes to the system disk
  instead;
- back up now, download a backup, upload one (up to 60 MB) and restore one.

## Restoring

Restoring first saves the current configuration as a backup, then replaces the
configuration and restarts the services. Everyone has to sign in again, with an
account from the backup. The web port is also the one from the backup.

To move to a new NAS: install 6DAiNAS-OS, create any account, then upload the
backup and restore it, or connect the disk that holds the backups and choose it
under "Save to". Apps without containers are then installed from their compose
files and started, which takes a while and needs the internet. Apps that were
stopped when the backup was made are started too.

A backup from a newer version is refused: update the NAS first.

## On the command line

```bash
sudo bash /usr/share/6dainas-os/backup/backup.sh                     # back up now
sudo bash /usr/share/6dainas-os/backup/backup.sh restore <file>      # asks first
systemctl list-timers 6dainas-backup.timer                           # next run
journalctl -u 6dainas-backup                                         # what happened
```

The settings are in `/etc/6dainas-os/backup.conf`. With neither `sqlite3` nor
`python3` installed, the services stop for a moment while the databases are
copied.

## Alerts

A failed backup publishes `casaos:config_backup` on the message bus, with
`severity` `critical`; the next good one publishes `resolved`. Both have the
`id` `config-backup`.
