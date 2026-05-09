const state = {
  // ── Auth — source of truth is httpOnly cookies (server-managed) ──────────
  // In-memory only: populated after successful login or checkAuth action.
  // These fields are NEVER read from or written to localStorage.
  access_token:  '',
  refresh_token: '',

  // false = not authenticated (default; also set on logout/session expiry)
  // true  = authenticated (cookie validated with server via GET /v1/users/current)
  authenticated: false,

  // false = initial checkAuth has not yet completed (boot in progress)
  // true  = checkAuth completed at least once (result may be true or false)
  // Router guards MUST wait for authChecked===true before making auth decisions.
  // Set to true in the finally{} block of the checkAuth action, and also on
  // login / init success so the flag is always correct after any auth event.
  authChecked: false,

  // ── User profile — display only; non-sensitive, safe to keep in localStorage
  user: {
    avatar: '',
    created_at: '',
    description: '',
    email: '',
    id: 0,
    nickname: '',
    role: '',
    updated_at: '',
    username: '',
    onboarding_completed: false,
  },
  // Role and onboarding rehydrated from localStorage for instant UI rendering
  // before the checkAuth API call completes.  authoritative value comes from server.
  role: (() => {
    try { return (JSON.parse(localStorage.getItem('user') || '{}').role || '').toUpperCase() } catch (_) { return '' }
  })(),
  onboardingCompleted: !!localStorage.getItem('onboardingCompleted'),

  initKey: '',

  sidebarOpen: false,

  // System Config
  searchEngine: '',
  searchEngineSwitch: true,
  existingAppsSwitch: true,
  recommendSwitch: true,
  rssSwitch: false,

  siteLoading: true,
  needInitialization: false,
  hardwareInfo: {
    _ts: 0,
    _seq: 0, // Sprint.26: monotonic sequence for stale-state rejection
    sys_disk: { size: 1, used: 0, avail: 1, health: 'Unknown' },
    sys_usb: [],
    sys_cpu: { percent: 0, num: 1, temperature: 0, model: 'arm' },
    sys_mem: { total: 1, used: 0, available: 1, usedPercent: 0 },
    net: [],
  },
  // true once the first real hardware metrics arrive (API or socket)
  hardwareInfoReady: false,
  isMobile: false,

  // Files
  operateObject: null,
  currentPath: '',
  isViewGird: true,

  // Wallpaper
  wallpaperObject: {
    path: require('@/assets/background/wallpaper01.jpg'),
    from: 'Built-in',
  },

  // Samba and NFS share list (non-sensitive config)
  networkStorage: (() => { try { return JSON.parse(localStorage.getItem('networkStorage') || '[]') } catch (_) { return [] } })(),

  shortcutData: [],

  device_id: 'xxx',
  access_id: 'dsdad',
  app_lang: 'zh',
  casaos_lang: 'zh', // kept for backward-compat read in message_bus.js fallback
  notImportList: [],

  // WebSocket runtime state (managed by socketManager)
  socketStatus: 'disconnected', // 'connected' | 'disconnected'
}
export default state
