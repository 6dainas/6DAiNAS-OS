# Audit log

6DAiNAS-OS records who signed in and who changed the system. Administrators
read it in UI 2.0 under **Admin › Users and access › Audit log**.

Each entry holds the time, the account, its address, the action, its target
and the result:

| Result | Meaning |
|---|---|
| Done | The action succeeded. |
| Started | It was accepted and goes on in the background, such as an app install. Its outcome is in Alerts and Logs. |
| Refused | Nobody was signed in, the account was not allowed to, or there were too many tries. |
| Failed | The action was tried and did not work. This includes a wrong password. |

Recorded: sign-ins, account and role changes, invitations, signing others out,
shares, the recycle bin and network folders, storage
changes, app installs, updates, settings and removals, system updates,
restart, shutdown, the web port, alert delivery, opening the terminal of the system or of an
app, and making, downloading and restoring configuration backups. Changes to
single files are not recorded.

Passwords, tokens and file contents are never recorded. A failed sign-in names
the account only if it exists, because people sometimes type their password in
the name field.

## Keeping and protecting entries

- Entries are kept for 365 days and then deleted.
- No API changes or deletes them. Someone with root access to the device, over
  SSH or in the terminal, can.
- Anyone on the network can cause refused and failed entries. Once one of the
  log's files for the day reaches 1 MB, it takes no more of those until the
  next day (UTC) and says so. Actions that succeed are always recorded.
- The log is in `/var/lib/6dainas-os/audit`, one folder per writer and one file
  per day. It is not part of the backups `backup.sh` makes.

## API

`GET /v2/audit` needs the admin role. Query: `limit` (1 to 200, default 50),
`before` (the last id of the previous page), `action` (one action, or a group
such as `user.`), `user` and `result` (`ok`, `started`, `refused`, `failed`).

## Recording a new action

Add its route to `auditRoutes` in `pkg/platform/audit.go`, and its name on
screen to `apps/ui-v2.0/src/utils/audit.ts`. Every service already passes its
requests through `platform.AuditHandler`.
