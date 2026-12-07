/* Comparison and gaps for UI 2.0 as built (apps/ui-v2.0, branch ui-v2.0, PR #125). Checked against the captures and the source. */
window.U2CMP = [
  ['Shell', 'White top bar with 4 icons over a wallpaper desktop', 'Dark navy app: header (search, notifications, settings, Copilot, account menu), sidebar in two groups, Copilot column, status bar', 'Native window frames'],
  ['Sign in and first run', 'Glass card on wallpaper; Welcome wizard creates the first account', 'Dark sign-in card; first-run setup at #/welcome creates the administrator account with the one-time setup key', 'Pairing by QR or code, invitation acceptance'],
  ['Dashboard', 'Clock, System status, Storage, Network widgets beside the app grid', '5 metric cards, System Health ring, Storage Overview, Favorite Apps, System Insights', 'Widget toggles carried over'],
  ['Apps', 'Cards with ⋮: Open, Tips, Settings, Check then update, Uninstall, restart, power', 'Apps page: filters, status, CPU/RAM, Open, Restart, Logs, Health, Update, and + Add App for custom Docker Compose installs (dry run first)', 'Uninstall and compose settings editor'],
  ['App Store', 'Modal: Featured carousel, filters, Custom Install', '6D AI Store (install review with dry run) and 6D AI Marketplace (all catalog apps)', '—'],
  ['Files', 'Full-screen panel with viewers, Location, Shared', 'File Manager confined to /DATA: toolbar, table, details panel, create / rename / delete / upload / download; share and cloud disabled', 'Per-user shares and viewers'],
  ['Storage', 'Storage Manager: Storage and Drive tabs, create, format, remove, merge', 'Storage page: storages and merged pool, Drives tab with health and temperature, create / format / remove with typed confirmation, mergerfs merge (beta)', '—'],
  ['Terminal & Logs', 'Modal: SSH terminal and system log', 'Terminal & Logs page: SSH terminal (credentials sent inside the socket, never in a URL) and log viewer with filter and download', '—'],
  ['Analytics', 'None', 'Live session charts (no stored history)', 'Stored history'],
  ['Alerts', 'None (events loaded, no inbox)', 'Alerts & Notifications page; header bell disabled', 'Notification centre and push'],
  ['Security / Network / Connect', 'None', 'Read-only observation pages: attack map, adapters and traffic, peers and SMB; every write action disabled', 'Write actions behind admin roles'],
  ['Settings', 'Popover (search bar, language, port, wallpaper, news, recommended apps, USB automount, update, restart, shutdown) and #/settings', 'Settings page: password, Copilot status, OS update, web UI port, USB auto-mount, restart and shut down; Email/SMTP, Domain, Cloudflare disabled', 'Language'],
  ['Account', 'Popover: name, password, avatar, logout', 'Account menu: Edit profile (name, username, avatar), Change password, Sign out', '—'],
  ['AI', 'None', '6D AI Copilot on every page, local Ollama (qwen3:0.6b) with quick prompts', '—'],
  ['Users and admin', 'Single account', 'Single account; Invite user disabled in Connect', 'Users, invitations, roles, audit, sessions (#122)'],
  ['Phone and tablet', 'Same page; widgets behind ☰ on phone', 'Phone: bottom tab bar (Home, Files, Apps, Alerts, More); tablet: icon rail; Copilot slide-over', 'Native Android and iOS apps']
];
window.U2GAPS = [
  ['Closed on the branch (PR #125)', 'Storage Manager, Terminal & Logs, first-run setup, account editing, custom app install, and the release settings (OS update, web UI port, USB auto-mount, restart, shut down) are now in UI 2.0.', 'storage'],
  ['Not released yet', 'UI 2.0 is version 2.0.0-alpha.1 on branch ui-v2.0. PR #125 brings it to main; v0.6.0-beta.7 and earlier releases ship only the old UI.', null],
  ['No users or roles', 'Still one account. The admin console (users, invitations, roles, audit, sessions) is designed but waits for the role model (#17, #122).', 'account'],
  ['Language is missing', 'UI 2.0 has no translations yet, so the release’s language setting was not carried over.', 'settings'],
  ['Many controls are visible but disabled', 'Notifications, theme, activity, cloud downloads, scheduled tasks, USB, file sharing and cloud, alert acknowledge, all Security / Network / Connect write actions, all Marketplace commercial features, SMTP, Domain and Cloudflare.', 'security'],
  ['Release extras not carried over', 'Wallpaper, search-bar toggle, news feed and recommended apps are not part of the UI 2.0 design.', null]
];
window.U2DIFF = [
  ['Sidebar', 'UI 2.0 has two groups (main pages and 6D AI) and opens Settings from the header gear; the proposal adds a System group with Settings and the Admin console.', 'dashboard'],
  ['Dashboard', 'UI 2.0 shows five metric cards (with Containers), a health ring and System Insights; the proposal shows four metrics with 7-day trends, per-service health and AI insights that link to Alerts and Users.', 'dashboard'],
  ['Header', 'UI 2.0 has search, notifications (disabled), theme and activity (disabled), settings, Copilot and an account menu; the proposal adds an invitations badge.', 'account'],
  ['Analytics', 'UI 2.0 keeps samples only for the open session; the proposal adds a 1H–30D range, which needs a metrics history store.', 'analytics'],
  ['Admin', 'UI 2.0 has no Users, Invitations, Roles, Audit log or Sessions pages; these exist only in the proposal (#122).', null],
  ['Phone navigation (now matching)', 'UI 2.0 adopted the proposal’s bottom tab bar on phones and icon rail on tablets.', 'nav']
];
