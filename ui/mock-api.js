/**
 * mock-api.js — Local mock API server for UI development
 *
 * Serves fake auth + App Store data so the dev server works without
 * touching the live CasaOS system at all.
 *
 * Run:  node mock-api.js
 * Port: 4000
 */

const express = require('./node_modules/.pnpm/express@4.21.1/node_modules/express/index.js')
const app = express()
app.use(express.json())

// Allow all CORS + credentials
app.use((req, res, next) => {
  res.header('Access-Control-Allow-Origin', req.headers.origin || '*')
  res.header('Access-Control-Allow-Credentials', 'true')
  res.header('Access-Control-Allow-Headers', 'Content-Type, Authorization, Language')
  res.header('Access-Control-Allow-Methods', 'GET, POST, PUT, DELETE, OPTIONS')
  if (req.method === 'OPTIONS') return res.sendStatus(204)
  next()
})

const ok = (data) => ({ success: 0, message: 'ok', data })

// ── Auth ──────────────────────────────────────────────────────────────────────

app.get('/v1/users/status', (req, res) => res.json(ok({ initialized: true })))

app.get('/v1/users/current', (req, res) => res.json(ok({
  id: 1, username: 'pmpksamy', role: 'admin',
  email: 'pmpksamy@gmail.com', description: '', avatar: '',
  casaos_user: { onboarding_completed: true }
})))

app.post('/v1/users/login', (req, res) => {
  res.cookie('6dainas_access_token', 'mock-token', { httpOnly: true, path: '/' })
  res.cookie('6dainas_refresh_token', 'mock-refresh', { httpOnly: true, path: '/' })
  res.json(ok({ token: 'mock-token' }))
})

app.post('/v1/users/refresh', (req, res) => {
  res.cookie('6dainas_access_token', 'mock-token', { httpOnly: true, path: '/' })
  res.json(ok({ token: 'mock-token' }))
})

app.get('/v1/users/current/custom/:key', (req, res) => res.json({ success: 0, data: { data: [] }, message: 'ok' }))
app.post('/v1/users/current/custom/:key', (req, res) => res.json(ok(null)))
app.get('/v1/users/image', (req, res) => res.status(404).json({ message: 'no avatar' }))
app.get('/v1/system/runtime/degraded', (req, res) => res.json(ok(false)))

// ── App Store ─────────────────────────────────────────────────────────────────

app.get('/v2/app_management/appstore/categories', (req, res) => res.json({
  data: [
    { id: 0, name: 'All',          font: 'apps',             count: 4 },
    { id: 1, name: 'Media',        font: 'movie',            count: 2 },
    { id: 2, name: 'Utilities',    font: 'wrench',           count: 2 },
  ]
}))

app.get('/v2/app_management/appstore/apps', (req, res) => res.json({
  data: {
    list: {
      'jellyfin': {
        title:         { en_us: 'Jellyfin' },
        tagline:       { en_us: 'Free media server' },
        icon:          'https://cdn.jsdelivr.net/gh/IceWhaleTech/CasaOS-AppStore@main/Apps/Jellyfin/icon.png',
        thumbnail:     '',
        screenshot_link: [],
        category:      'Media',
        architectures: ['amd64', 'arm64', 'arm'],
      },
      'plex': {
        title:         { en_us: 'Plex' },
        tagline:       { en_us: 'Stream your media' },
        icon:          'https://cdn.jsdelivr.net/gh/IceWhaleTech/CasaOS-AppStore@main/Apps/Plex/icon.png',
        thumbnail:     '',
        screenshot_link: [],
        category:      'Media',
        architectures: ['amd64', 'arm64'],
      },
      'portainer': {
        title:         { en_us: 'Portainer' },
        tagline:       { en_us: 'Docker management UI' },
        icon:          'https://cdn.jsdelivr.net/gh/IceWhaleTech/CasaOS-AppStore@main/Apps/Portainer/icon.png',
        thumbnail:     '',
        screenshot_link: [],
        category:      'Utilities',
        architectures: ['amd64', 'arm64', 'arm'],
      },
      'heimdall': {
        title:         { en_us: 'Heimdall' },
        tagline:       { en_us: 'Application dashboard' },
        icon:          'https://cdn.jsdelivr.net/gh/IceWhaleTech/CasaOS-AppStore@main/Apps/Heimdall/icon.png',
        thumbnail:     '',
        screenshot_link: [],
        category:      'Utilities',
        architectures: ['amd64', 'arm64', 'arm'],
      },
    },
    installed: [],
  }
}))

app.get('/v2/app_management/appstore/list', (req, res) => res.json({ data: [] }))

// ── Home: installed apps + link apps ─────────────────────────────────────────

app.get('/v2/app_management/web/appgrid', (req, res) => res.json(ok([])))

// ── Message bus (WebSocket falls back gracefully) ─────────────────────────────

app.get('/v2/message_bus/event_type', (req, res) => res.json([]))

// ── Catch-all ─────────────────────────────────────────────────────────────────

app.use((req, res) => {
  console.log(`[mock] unhandled: ${req.method} ${req.path}`)
  res.json(ok(null))
})

app.listen(4000, () => {
  console.log('Mock API running at http://localhost:4000')
  console.log('Start dev server:  pnpm dev')
  console.log('Open browser:      http://10.0.0.2:8082')
})
