/* Comparison and gaps for UI 2.0 as built (apps/ui-v2.0, branch ui-v2.0). Checked against the captures and the source. */
window.U2CMP = [
  ['Shell', 'White top bar with 4 icons over a wallpaper desktop', 'Dark navy app: header (search, notifications, settings, Copilot, avatar), left sidebar in two groups, right Copilot column, bottom status bar', 'Native window frames, phone tab bar and tablet rail'],
  ['Sign in', 'Glass card on wallpaper; Welcome wizard creates the first account', 'Dark card “Welcome back”; no first-run wizard', 'Pairing by QR or code, invitation acceptance'],
  ['Dashboard', 'Clock, System status, Storage, Network widgets beside the app grid', '5 metric cards, System Health ring, Storage Overview, Favorite Apps, System Insights', 'Widget toggles carried over'],
  ['Apps', 'Cards with ⋮: Open, Tips, Settings, Check then update, Uninstall, restart, power', 'Apps page: filters, status, CPU/RAM, Open, Restart, Logs, Health, Update, confirmation and logs dialogs; + Add App disabled', 'Uninstall and compose settings editor'],
  ['App Store', 'Modal: Featured carousel, filters, Custom Install', '6D AI Store (AI catalog, install review with dry run) and 6D AI Marketplace (all catalog apps, commercial features disabled)', 'Custom Install (compose / docker run)'],
  ['Files', 'Full-screen panel with viewers, Location, Shared', 'File Manager confined to /DATA: toolbar, table, details panel, create / rename / delete / upload / download; share and cloud disabled', 'Per-user shares and viewers'],
  ['Storage', 'Storage Manager: Storage and Drive tabs, create, format, remove, merge', 'Storage Overview card and Main Storage Pool card only', 'Full storage manager'],
  ['Terminal & Logs', 'Modal: SSH terminal and system log', 'Not present (only per-app logs)', 'Terminal and system log'],
  ['Analytics', 'None', 'Live session charts (no stored history)', 'Stored history'],
  ['Alerts', 'None (events loaded, no inbox)', 'Alerts & Notifications page; header bell disabled', 'Notification centre and push'],
  ['Security / Network / Connect', 'None', 'Read-only observation pages: attack map, adapters and traffic, peers and SMB; every write action disabled', 'Write actions behind admin roles'],
  ['Settings', 'Popover (search bar, language, port, wallpaper, news, recommended apps, USB automount, update, restart, shutdown) and #/settings', 'Settings page: Reset password and Copilot status work; Email/SMTP, Domain, Cloudflare disabled', 'One settings page with every release option'],
  ['AI', 'None', '6D AI Copilot on every page, local Ollama (qwen3:0.6b) with quick prompts', '—'],
  ['Users and admin', 'Single account', 'Single account; avatar button only signs out; Invite user disabled in Connect', 'Users, invitations, roles, audit, sessions'],
  ['Phone and tablet', 'Same page; widgets behind ☰ on phone', 'Responsive: ☰ navigation drawer, Copilot slide-over, stacked cards', 'Native Android and iOS apps']
];
window.U2GAPS = [
  ['Storage Manager is missing', 'The release can create, format, remove and merge storages and shows drive health and temperature. UI 2.0 only shows usage.', 'dashboard'],
  ['No terminal or system log', 'The release has an SSH terminal and a log viewer; UI 2.0 has per-app logs only.', 'apps-logs'],
  ['No first-run setup', 'UI 2.0 has no Welcome / create-account step, so a new NAS still needs the old UI.', 'login'],
  ['Release settings not moved yet', 'Language, WebUI port, wallpaper, USB automount, OS update, restart and shutdown are only in the old UI.', 'settings'],
  ['Account editing is missing', 'The avatar button signs out; there is no way to change name or avatar.', 'dashboard'],
  ['Custom install and external links are missing', '+ Add App is disabled; the release supports compose / docker-run installs and link tiles.', 'apps'],
  ['Many controls are visible but disabled', 'Notifications, theme, activity, cloud downloads, scheduled tasks, USB, file sharing and cloud, alert acknowledge, all Security / Network / Connect write actions, all Marketplace commercial features, SMTP, Domain and Cloudflare.', 'security'],
  ['Not shipped', 'UI 2.0 is version 2.0.0-alpha.1 on branch ui-v2.0. No GitHub release includes it, and the gateway does not serve it yet (issue #50).', null]
];
window.U2DIFF = [
  ['Phone navigation', 'UI 2.0 uses a ☰ drawer; the proposal uses a bottom tab bar (Home, Files, Apps, Alerts, More) and a rail on tablet.', 'nav'],
  ['Sidebar', 'UI 2.0 has two groups (main pages and 6D AI) and opens Settings from the header gear; the proposal adds a System group with Settings and the Admin console.', 'dashboard'],
  ['Dashboard', 'UI 2.0 shows five metric cards (with Containers), a health ring and System Insights; the proposal shows four metrics with 7-day trends, per-service health and AI insights that link to Alerts and Users.', 'dashboard'],
  ['Header', 'UI 2.0 has search, notifications (disabled), theme and activity (disabled), settings, Copilot and a sign-out avatar; the proposal adds an invitations badge and an account menu.', 'dashboard'],
  ['Analytics', 'UI 2.0 keeps samples only for the open session; the proposal adds a 1H–30D range, which needs a metrics history store.', 'analytics'],
  ['Admin', 'UI 2.0 has no Users, Invitations, Roles, Audit log or Sessions pages; these exist only in the proposal.', null]
];
