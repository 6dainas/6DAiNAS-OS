const mutations = {
  // ── Auth state ─────────────────────────────────────────────────────────────
  // SET_AUTHENTICATED drives ALL route guards.  Tokens live in httpOnly cookies
  // (server-managed); in-memory fields are for display/debugging only.
  SET_AUTHENTICATED(state, val) {
    state.authenticated = !!val
  },

  // SET_AUTH_CHECKED marks that the initial session check (GET /v1/users/current)
  // has completed.  Router guards must not make auth decisions until this is true.
  // It is set in the finally{} block of the checkAuth action and also explicitly
  // after any login/init so it is always accurate.
  SET_AUTH_CHECKED(state, val) {
    state.authChecked = !!val
  },

  // In-memory only — never written to localStorage.
  SET_ACCESS_TOKEN(state, token) {
    state.access_token = token
  },

  SET_REFRESH_TOKEN(state, token) {
    state.refresh_token = token
  },

  SET_USER(state, user) {
    if (!user) return
    state.user = user
    localStorage.setItem('user', JSON.stringify(user))
    state.role = (user.role || '').toUpperCase()
    if (typeof user.onboarding_completed !== 'undefined') {
      state.onboardingCompleted = !!user.onboarding_completed
      if (user.onboarding_completed) {
        localStorage.setItem('onboardingCompleted', 'true')
      }
    }
    console.log('[6DAiNAS] SET_USER → role:', state.role, 'onboardingCompleted:', state.onboardingCompleted)
  },

  SET_ROLE(state, role) {
    state.role = (role || '').toUpperCase()
  },

  SET_ONBOARDING_COMPLETED(state, val) {
    state.onboardingCompleted = !!val
    if (val) {
      localStorage.setItem('onboardingCompleted', 'true')
    } else {
      localStorage.removeItem('onboardingCompleted')
    }
    console.log('[6DAiNAS] SET_ONBOARDING_COMPLETED →', state.onboardingCompleted)
  },

  SET_INIT_KEY(state, key) {
    state.initKey = key
  },

  // Site
  SET_SITE_LOADING(state, loading) {
    state.siteLoading = loading
  },

  SET_NEED_INITIALIZATION(state, need) {
    state.needInitialization = need
  },

  SET_SIDEBAR_CLOSE(state) {
    state.sidebarOpen = false
  },

  TOOGLE_SIDEBAR_STATE(state) {
    state.sidebarOpen = !state.sidebarOpen
  },

  SET_WALLPAPER(state, wallpaper) {
    localStorage.setItem('wallpaper', wallpaper.path)
    state.wallpaperObject = wallpaper
  },

  SET_DEFAULT_WALLPAPER(state) {
    state.wallpaperObject = {
      path: require('@/assets/background/wallpaper01.jpg'),
      from: 'Built-in', // Built-in, Upload, Files
    }
  },

  SET_IS_MOBILE(state, val) {
    state.isMobile = val
  },

  SET_SEARCH_ENGINE(state, val) {
    state.searchEngine = val
  },

  SET_SEARCH_ENGINE_SWITCH(state, val) {
    state.searchEngineSwitch = val
  },

  SET_EXISTING_APPS_SWITCH(state, val) {
    state.existingAppsSwitch = val
  },

  SET_RECOMMEND_SWITCH(state, val) {
    state.recommendSwitch = val
  },

  SET_RSS_SWITCH(state, val) {
    state.rssSwitch = val
  },

  // ── Hardware info reactive merge ───────────────────────────────────────────
  //
  // safeReactiveMerge contract (Sprint.23 Module 4 + Sprint.26 Phase 6):
  //   1. Timestamp reconciliation: incoming payload with older _ts is silently dropped.
  //   2. Immutable merge safety: always creates a NEW object (triggers Vue reactivity).
  //   3. Stale state rejection: _ts must be within 60s of now unless it is 0 (API).
  //   4. Partial update merge: only non-null/undefined keys from payload overwrite state.
  //   5. Async hydration protection: hardwareInfoReady flag gates widget rendering.
  //   6. WebSocket-safe: designed for high-frequency socket updates without race conditions.
  //   7. Reactive integrity: each call produces a new object reference (Vue 2 compatible).
  //   8. Sequence guard (Sprint.26): incoming _seq <= current _seq is rejected (stale).

  MERGE_HARDWARE_INFO(state, val) {
    if (!val || typeof val !== 'object') return
    const now = Date.now()
    const incomingTs = val._ts || 0
    // Reject stale payloads: older than current state timestamp.
    if (incomingTs && state.hardwareInfo._ts && incomingTs < state.hardwareInfo._ts) return
    // Reject payloads more than 60 s old (prevents replay of ancient socket events).
    if (incomingTs && (now - incomingTs) > 60_000) return
    // Sprint.26 Phase 6 — sequence-based stale rejection.
    // If the server embeds a monotonic _seq in the payload, only accept it when
    // it is strictly greater than the last accepted sequence.
    const incomingSeq = val._seq || 0
    const currentSeq = state.hardwareInfo._seq || 0
    if (incomingSeq > 0 && incomingSeq <= currentSeq) return
    // Build a NEW object so Vue 2 reactivity triggers correctly.
    const merged = Object.assign({}, state.hardwareInfo)
    for (const [key, v] of Object.entries(val)) {
      if (key === '_ts') continue
      if (v !== null && v !== undefined) merged[key] = v
    }
    if (incomingTs) merged._ts = incomingTs
    if (incomingSeq > 0) merged._seq = incomingSeq
    state.hardwareInfo = merged
    state.hardwareInfoReady = true
  },

  // SET_HARDWARE_INFO routes through safe merge — never overwrites the whole object.
  // Called by the HTTP polling path (API returns cpu/mem; socket returns sys_disk/sys_usb).
  SET_HARDWARE_INFO(state, val) {
    if (!val || typeof val !== 'object') return
    const merged = Object.assign({}, state.hardwareInfo)
    for (const [key, v] of Object.entries(val)) {
      if (v !== null && v !== undefined) merged[key] = v
    }
    // Stamp with current time when the API doesn't provide one.
    if (!merged._ts) merged._ts = Date.now()
    state.hardwareInfo = merged
    state.hardwareInfoReady = true
  },

  SET_CURRENT_PATH(state, val) {
    state.currentPath = val
  },

  SET_IS_VIEW_GRID(state, val) {
    state.isViewGird = val
  },

  SET_OPERATE_OBJECT(state, val) {
    state.operateObject = val
  },

  SET_NETWORK_STORAGE(state, val) {
    localStorage.setItem('networkStorage', JSON.stringify(val))
    state.networkStorage = val
  },

  // shortcut data mutations
  SET_SHORTCUT_DATA(state, val) {
    state.shortcutData = val
  },
  REMOVE_SHORTCUT(state, path) {
    state.shortcutData = state.shortcutData.filter(item => item.path !== path)
  },

  // public params
  SET_DEVICE_ID(state, val) {
    state.device_id = val
  },

  SET_ACCESS_ID(state, val) {
    state.access_id = val
  },

  SET_LANGUAGE(state, val) {
    state.app_lang = val
    state.casaos_lang = val // keep in sync for backward-compat reads
  },

  // TODO v2 does not have.
  SET_NOTIMPORT_LIST(state, val) {
    state.notImportList = val
  },

  // WebSocket lifecycle state (managed by socketManager — Module 3)
  SET_SOCKET_STATUS(state, status) {
    state.socketStatus = status
  },

}
export default mutations
