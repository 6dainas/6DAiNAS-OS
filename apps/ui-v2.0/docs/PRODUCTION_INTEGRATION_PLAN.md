# UI 2.0 Production Integration Plan

## Goal

Turn the dashboard visual foundation into an authenticated, service-backed UI without replacing
the production UI 1.x until parity and rollback requirements are met.

## Confirmed service map

| UI capability | Gateway contract | Integration status |
| --- | --- | --- |
| Initialization state | `GET /v1/users/status` | Implemented |
| Login | `POST /v1/users/login` | Implemented |
| Token refresh | `POST /v1/users/refresh` | Implemented |
| Current user | `GET /v1/users/current` | Implemented |
| CPU, memory, network, system disk | `GET /v1/sys/utilization` | Implemented |
| Mounted storage | `GET /v1/storage?system=show` | Implemented |
| Installed application grid | `GET /v2/app_management/web/appgrid` | Implemented |
| System version | `GET /v1/sys/version` | Implemented |
| Notifications | `GET /v2/users/events` | Implemented |
| Alert dismissal | `DELETE /v2/users/event/{uuid}` | Implemented with confirmation for stored events only |
| Container resource detail | `GET /v1/container/usage` | Implemented on Apps page |
| Live system analytics | `GET /v1/sys/utilization` | Implemented as a bounded, session-only time series on Analytics page |
| Network adapter counters | `GET /v1/sys/utilization` | Implemented read-only on Network page |
| Gateway ingress port | `GET /v1/gateway/port` | Implemented read-only on Network page |
| Declared app web ports | `GET /v2/app_management/web/appgrid` | Implemented read-only; explicitly not presented as firewall verification |
| Installed compose apps | `GET /v2/app_management/web/appgrid` | Implemented on Apps page |
| Available app updates | `GET /v2/app_management/apps/upgradable` | Implemented on Apps page |
| App lifecycle | `PUT /v2/app_management/compose/{id}/status` | Implemented with confirmation |
| App update | `PATCH /v2/app_management/compose/{id}` | Implemented with confirmation |
| App health | `GET /v2/app_management/compose/{id}/healthcheck` | Implemented on demand |
| App logs | `GET /v2/app_management/compose/{id}/logs` | Implemented on demand, limited to 200 lines |
| Realtime events | `/v2/message_bus/socket.io/` | Planned |
| Password reset | `PUT /v1/users/current/password` | Implemented |
| First-run account | `POST /v1/users/register` | Implemented on the Welcome page |
| Profile and picture | `PUT /v1/users/current`, `GET` and `PUT /v1/users/avatar` | Implemented |
| Disks | `GET /v1/disks`, `DELETE /v1/disks` (unmount) | Implemented on Storage page with confirmation |
| Disk health and alerts | `GET /v1/disks/health` | Implemented on Alerts page; the Storage page reads the same result from `GET /v1/disks` |
| RAID and pool state | `GET /v1/disks/pools` | Implemented read-only on Storage page |
| Create and format storage | `POST /v1/storage`, `PUT /v1/storage` | Implemented on Storage page with confirmation |
| Merged storage | `GET` and `POST /v2/local_storage/merge`, `GET` and `POST /v2/local_storage/merge/init` | Implemented on Storage page |
| Custom app install, settings and removal | `POST /v2/app_management/compose`, `GET`, `PUT` and `DELETE /v2/app_management/compose/{id}` | Implemented on Apps page |
| App store sources | `POST /v2/app_management/appstore`, `DELETE /v2/app_management/appstore/{id}` | Implemented on Store page |
| Folder sharing | `POST /v1/samba/shares`, `DELETE /v1/samba/shares/{id}`, `GET` and `PUT /v1/samba/credentials` | Implemented on Files page |
| Logs and terminal | `GET /v1/sys/logs`, `GET /v2/casaos/health/logs`, `POST /v1/sys/ssh-login` | Implemented on System page |
| System update | `POST /v1/sys/update`, `GET /v1/file/content` (update log) | Implemented in Settings with confirmation |
| Restart and shut down | `PUT /v1/sys/state/{state}` | Implemented in Settings with confirmation |
| Web port | `PUT /v1/gateway/port`, `GET /v1/port/state/{port}` | Implemented in Settings |
| USB auto-mount | `GET` and `PUT /v1/usb/usb-auto-mount` | Implemented in Settings |
| Hardware | `GET /v1/sys/hardware` | Implemented on Store, Security and Settings |
| Local AI Copilot status and chat | `GET /v1/copilot/status`, `POST /v1/copilot/chat` | Source implemented with access-token auth and release-managed CPU-only Ollama provisioning |
| Email / SMTP | No server contract yet | Gated in UI; backend required |
| Domain control | No server contract yet | Gated in UI; backend required |
| Cloudflare | No server contract yet | Gated in UI; backend required |
| Adapter, firewall, DNS, tunnel and VPN management | No supported server contracts yet | Gated on Network page |
| Security posture observations | Existing user, version, hardware, utilization, SMB and app-grid reads | Implemented read-only on Security page; the generic user event store is not treated as security telemetry |
| Cyber Attack Map | `GET /v1/security/attack-map` | Source implemented: authenticated read-only Suricata/Fail2Ban collectors, bounded `security.db`, local MMDB enrichment, health/freshness states, server-side filtering, and the interactive map UI. Supported release installs automatically run the validated host provisioner. |
| Firewall, Fail2Ban, IDS, session-revocation and remediation writes | No supported security mutation contracts | Gated on Security page; the telemetry producer is deliberately read-only |
| Connection topology | `GET /v1/sys/utilization`, `GET /v1/file/peers`, `GET /v1/samba/connections`, `GET /v1/samba/shares`, and SMB runtime status | Implemented as a read-only observation graph; interfaces and file-peer state are observed, while SMB/share edges are labelled configuration-only |
| AI catalog | `GET /v2/app_management/apps?category=AI` plus categories, stores and hardware reads | Implemented on Store page |
| Catalog install validation | Store Compose YAML + `POST /v2/app_management/compose?dry_run=true&check_port_conflict=true` | Implemented before confirmation |
| Catalog installation | `POST /v2/app_management/compose?check_port_conflict=true` | Implemented only after validation and explicit confirmation |
| Store ratings, reviews, purchases and publisher verification | No server contracts yet | Gated on Store page |
| Full registered marketplace | `GET /v2/app_management/apps` plus category, store and hardware reads | Implemented with bounded pagination |
| Marketplace credits, purchases, publishing, ratings and creator verification | No server contracts yet | Gated on Marketplace page |
| File Manager directory listing | `GET /v1/file-manager?path=/DATA` | Source implemented with explicit per-source unavailability |
| File Manager create folder | `POST /v1/file-manager/folder` | Source implemented inside the `/DATA` boundary |
| File Manager rename | `PUT /v1/file-manager/name` | Source implemented; root, hidden and shared-path safeguards enforced |
| File Manager copy / move | `POST /v1/file-manager/operate` | Source implemented; no overwrite, traversal or symlink following |
| File Manager permanent delete | `POST /v1/file-manager/permanent-delete` | Source implemented with exact confirmation phrase; no fictional trash |
| File Manager open / edit | `GET` and `PUT /v1/file-manager/content`, `GET /v3/file` for pictures, video and sound | Text up to 2 MB, saved only from the version that was opened; file content never runs with the NAS session (`src/utils/isolated-page.ts`) |
| File Manager upload / download | `POST /v1/file-manager/upload`, `GET /v1/file-manager/download` | Source implemented with size, path and file-type checks |
| File trash, history, secure links, cloud drives and cross-device sync | No server contracts yet | Gated on File Manager page |

## Architecture

1. UI components consume only normalized `DashboardSnapshot` data.
2. The HTTP client owns authentication headers, request timeouts, one-at-a-time token refresh, and
   session-expiry signaling.
3. The live dashboard adapter maps legacy and OpenAPI response shapes into stable UI v2 types.
4. Polling runs every 10 seconds and pauses in background tabs. Realtime events can later replace
   polling without changing cards.
5. Partial service failures retain available data and show explicit warnings; mock values are never
   substituted in production.
6. UI v2 must be served from `/ui-v2/` on the gateway origin. Development uses a local reverse proxy.
7. Analytics retains at most 120 samples in browser memory. Persistent history, baselines,
   forecasts and anomaly detection stay disabled until the OS provides a durable time-series API.

## Security boundary

- No credentials, tokens, or response bodies are logged.
- AI credentials, SMTP passwords, Cloudflare tokens, and domain credentials remain server-side.
- Destructive and machine-state actions require fresh authorization, an explicit confirmation, and
  an auditable backend operation.
- The current services return bearer tokens to browser JavaScript, matching UI 1.x. Before general
  availability, migrate the gateway session to an HttpOnly, SameSite cookie or document and accept
  the compatibility risk explicitly.
- `/v2/app_management/web/appgrid` is marked internal by its own contract. Replace it with a stable
  supported dashboard endpoint before UI v2 becomes the default UI.
- `/v2/users/events` currently contains local-storage notifications only. Security and Connect do
  not reinterpret its rows as IDS, attack, authentication, transfer, peer, or remote-session
  telemetry. The Cyber Attack Map uses only `/v1/security/attack-map`; its producer HMACs source
  addresses, persists only sanitized aggregates, and performs optional GeoIP enrichment locally.
- Suricata, Fail2Ban, and the local DB-IP MMDB are host capabilities managed by the packaged
  security provisioner on supported Debian/Ubuntu installs. Suricata is passive and alert-only;
  the Fail2Ban jail uses conservative administration-network exclusions. Updates refresh these
  capabilities only after the OS transaction commits and preserve later administrator-disabled
  service policy. See `docs/CYBER_ATTACK_MAP_TELEMETRY.md` for the operational and privacy boundary.
- The Connect topology never queries the legacy raw `/v1/zt/*` proxy, never performs a LAN scan,
  and never presents configured SMB records as active mounts or network sessions.

## Rollout phases

1. **Read-only dashboard:** session, metrics, storage, apps, version, notifications. **Implemented.**
2. **Safe app interaction:** launch, resource/status display, start/restart/update with confirmations,
   plus health and bounded log inspection. **Implemented for compose apps.** Legacy-container write
   operations remain disabled until they have a stable supported contract.
3. **Operational pages:** settings/password, Apps, Alerts, Analytics, Network, Security, Store,
   Marketplace, Connect and the hardened File Manager source are implemented. File Manager is
   confined to `/DATA`; trash/history/share-link/cloud/sync concepts remain gated. Updates and
   recovery remain planned. Alerts combines stored events with explicit live-derived system
   conditions; unsupported acknowledgement/assignment/silence workflows remain gated.
4. **AI and external services:** the local CPU-only Copilot provider is source implemented;
   provider-pluggable AI, SMTP, domain and Cloudflare server APIs remain planned.
5. **Hardening:** realtime reconnects, offline/stale state, audit trail, localization, accessibility,
   performance and browser testing.
6. **Controlled release:** same-origin package, opt-in toggle, migration tests, rollback drill,
   feature-parity sign-off, then default-route switch.

## Deployment-state ledger — 2026-08-13

These labels describe different states and must not be collapsed into one “done” claim.

| State | Current result | Evidence / limitation |
| --- | --- | --- |
| Source implemented | Yes | UI routes, typed adapters, hardened File Manager contract, and Cyber Attack Map collector/API/UI exist in this worktree. |
| Sandbox deployed | Frontend and security backend active | The UI 2 preview is reachable on port 4174. The sandbox runs the beta5 core plus passive Suricata, Fail2Ban, and local DB-IP enrichment; all three attack-map sensors report healthy. |
| Gateway integrated | Yes, on the production/test sandbox | `http://10.0.0.6/ui-v2/` returns 200 through an additive `/ui-v2` gateway route; UI 1.x `/` remains byte-for-byte unchanged in the deployment check. |
| Release verified | No | No tagged installer/release artifact containing this exact worktree has been built and installed end-to-end. `build:sysroot` verifies the staged static payload only. |
| Production default | No | UI 1.x remains the `/` route. UI 2.0 is additive and is not promoted to the default interface. |

The `10.0.0.6` sandbox now has passwordless administrative access for the test identity and runs
the matched beta5 core, passive Suricata, the conservative Fail2Ban `sshd` jail, and a verified
DB-IP City Lite MMDB. `/v1/security/attack-map` returns HTTP 200 and reports Suricata, Fail2Ban,
and GeoIP healthy. This validates the live runtime path only; it does not mean a tagged release
containing the current worktree has been published.

The current sandbox gateway route forwards `/ui-v2` to the user-owned preview service. The new
production frontend bundle is active there and was captured from the gateway origin. It proves
same-origin gateway behavior for this sandbox but is not a release-package promotion. Fresh
install packaging stages the UI at `/var/lib/6dainas-os/www/ui-v2`; the static gateway already
serves that tree from `/`, so a built release will expose `/ui-v2/` additively once the installer
artifact is assembled and verified. The sandbox route must not be used as evidence that such a
release has already shipped.

## Release gates

- UI 1.x production build continues to pass.
- No dashboard card displays fixture data in a production build.
- Every write operation has permission enforcement and confirmation coverage.
- Authentication expiry, partial service failure, offline mode and rollback are tested on the
  production/test sandbox.
