const state = {
  // ── Auth — source of truth is httpOnly cookies (server-managed) ──────────
  // In-memory only: populated after successful login or checkAuth action.
  // These fields are NEVER read from or written to localStorage.
  access_token:  '',
  refresh_token: '',

  // null = auth check not yet performed (page just loaded)
  // true  = authenticated (cookie validated with server)
  // false = not authenticated
  authenticated: null,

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
  hardwareInfo: {},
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
  casaos_lang: 'zh',
  notImportList: [],
}
export default state
