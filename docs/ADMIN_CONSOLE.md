# Users, roles and invitations

An owner or admin gives other people their own account. In UI 2.0 this is
**Admin › Users and access**.

## Roles

| | Owner | Admin | Member | Guest |
| --- | --- | --- | --- | --- |
| Dashboard, opening installed apps, own profile | yes | yes | yes | yes |
| Files, apps, storage, network, system settings | yes | yes | no | no |
| Users, invitations, sessions, audit log | yes | yes | no | no |
| Make, change, suspend or delete an owner | yes | no | no | no |

- The first account is the owner. On an installed system the first admin
  becomes the owner at the update.
- Nobody can change their own role or suspend themselves, and the last owner
  can't be deleted. So there is always an owner.
- Members and guests can do the same today. **They have no access to Files**:
  the file API can't tell yet which folders a person may open.
- Apps have their own sign-in. A role here does not stop anyone on the network
  from opening an app's address.
- The classic UI has no screens for members and guests: what the NAS refuses
  shows up empty there. Give them the UI 2.0 address, `/ui-v2/`.

Every service checks the role itself (`platform.Authorize` in
`pkg/platform/roles.go`). To open a route to members or guests, add it to
`nonAdminRoutes` and to `TestWhatEachRoleMayCall`.

## Invitations

An invitation is a link (also shown as a QR code) that works once, for 24
hours, 7 days or 30 days. The person who opens it picks a name and password.

- The link is shown only when it is made; the NAS stores the SHA-256 of its
  token. **New link** replaces a lost one and the old one stops working.
- It stops working when it is revoked, or when whoever made it is no longer an
  active owner or admin.
- One admin can make 20 links an hour.
- The link has the address the admin used to open the NAS. The other person
  must be able to reach that address.

## Suspending, resetting, signing out

- **Suspend** signs the account out everywhere and refuses it until the
  suspension ends.
- **Reset password** shows a new random password once and signs the account out
  everywhere.
- **Sessions** lists every signed-in browser and app. Signing one out takes
  effect at once. A restart of the user service signs everyone out.

All of this goes into the [audit log](AUDIT_LOG.md).

## API

All need the access token of an owner or admin, except `preview` and `accept`.

| Request | What it does |
| --- | --- |
| `GET /v2/users` | lists the accounts |
| `PATCH /v2/users/:id` | `{"role", "status"}`, either or both |
| `POST /v2/users/:id/reset-password` | answers the new password |
| `DELETE /v2/users/:id/sessions` | signs the account out everywhere |
| `DELETE /v1/users/:id` | deletes the account |
| `GET /v2/sessions`, `DELETE /v2/sessions/:id` | lists sessions, ends one |
| `GET /v2/roles` | what each role can do |
| `GET /v2/invitations`, `POST` `{"role", "note", "hours"}` | lists them, makes one (answers its token) |
| `POST /v2/invitations/:id/renew`, `DELETE /v2/invitations/:id` | new link, revoke |
| `POST /v2/invitations/preview` `{"token"}` | who invited, and the role |
| `POST /v2/invitations/accept` `{"token", "username", "password"}` | makes the account |

## Not built

Custom roles, two-step sign-in, storage quotas, shared folders for members,
requests for access, and sending invitations by email.
