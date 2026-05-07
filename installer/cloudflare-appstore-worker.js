/**
 * 6DAiNAS AppStore — Cloudflare Worker (v1.6.0 Sprint.26)
 * Deploy to: apps.6dainas.cloud
 *
 * Routes:
 *   GET /                         — AppStore landing / API docs
 *   GET /v1/catalogue             — full signed app catalogue (JSON)
 *   GET /v1/catalogue/arm         — ARM-compatible apps only
 *   GET /v1/catalogue/:category   — filter by category
 *   GET /v1/app/:id               — single app manifest entry
 *   GET /v1/app/:id/compose       — docker-compose.yml download
 *   GET /v1/health                — worker health
 *
 * The catalogue JSON is stored in Cloudflare KV under key "catalogue:v1".
 * Signature is stored under key "catalogue:v1:sig".
 */

const CATALOGUE_KV_KEY = 'catalogue:v1'
const SIG_KV_KEY       = 'catalogue:v1:sig'
const CACHE_TTL        = 300  // 5 min browser cache
const CORS_ORIGIN      = '*'

const JSON_HEADERS = {
  'Content-Type': 'application/json',
  'Access-Control-Allow-Origin': CORS_ORIGIN,
  'Cache-Control': `public, max-age=${CACHE_TTL}`,
}

// ── Router ──────────────────────────────────────────────────────────────────

export default {
  async fetch (request, env) {
    const url = new URL(request.url)
    const path = url.pathname.replace(/\/$/, '') || '/'

    if (request.method === 'OPTIONS') {
      return new Response(null, {
        headers: {
          'Access-Control-Allow-Origin': CORS_ORIGIN,
          'Access-Control-Allow-Methods': 'GET, OPTIONS',
          'Access-Control-Allow-Headers': 'Content-Type',
        },
      })
    }

    if (request.method !== 'GET') {
      return jsonError(405, 'Method not allowed')
    }

    try {
      if (path === '/')                              return handleRoot()
      if (path === '/v1/health')                     return handleHealth()
      if (path === '/v1/catalogue')                  return handleCatalogue(env, null, false)
      if (path === '/v1/catalogue/arm')              return handleCatalogue(env, null, true)
      if (path.startsWith('/v1/catalogue/'))         return handleCatalogue(env, path.slice('/v1/catalogue/'.length), false)
      if (path.startsWith('/v1/app/') && path.endsWith('/compose')) {
        const id = path.slice('/v1/app/'.length).replace('/compose', '')
        return handleCompose(env, id)
      }
      if (path.startsWith('/v1/app/')) {
        const id = path.slice('/v1/app/'.length)
        return handleApp(env, id)
      }
      return jsonError(404, 'Not found')
    } catch (err) {
      return jsonError(500, `Worker error: ${err.message}`)
    }
  },
}

// ── Handlers ─────────────────────────────────────────────────────────────────

function handleRoot () {
  const body = JSON.stringify({
    service: '6DAiNAS AppStore',
    version: '1.6.0',
    endpoints: [
      'GET /v1/catalogue',
      'GET /v1/catalogue/arm',
      'GET /v1/catalogue/:category',
      'GET /v1/app/:id',
      'GET /v1/app/:id/compose',
      'GET /v1/health',
    ],
    categories: [
      'media', 'storage', 'network', 'security',
      'development', 'ai', 'system', 'other',
    ],
  }, null, 2)
  return new Response(body, { headers: JSON_HEADERS })
}

function handleHealth () {
  return new Response(JSON.stringify({ status: 'ok', ts: Date.now() }), { headers: JSON_HEADERS })
}

async function handleCatalogue (env, category, armOnly) {
  const raw = await env.APPSTORE_KV.get(CATALOGUE_KV_KEY)
  if (!raw) return jsonError(503, 'Catalogue not available')

  const catalogue = JSON.parse(raw)
  let apps = catalogue.apps || []

  if (armOnly) {
    apps = apps.filter(app =>
      (app.platforms || []).some(p => p.arch && p.arch.startsWith('arm'))
    )
  }

  if (category) {
    apps = apps.filter(app => app.category === category)
  }

  return new Response(JSON.stringify({ ...catalogue, apps }), { headers: JSON_HEADERS })
}

async function handleApp (env, id) {
  const raw = await env.APPSTORE_KV.get(CATALOGUE_KV_KEY)
  if (!raw) return jsonError(503, 'Catalogue not available')

  const catalogue = JSON.parse(raw)
  const app = (catalogue.apps || []).find(a => a.id === id)
  if (!app) return jsonError(404, `App '${id}' not found`)

  return new Response(JSON.stringify(app), { headers: JSON_HEADERS })
}

async function handleCompose (env, id) {
  const composeKey = `compose:${id}`
  const compose = await env.APPSTORE_KV.get(composeKey)
  if (!compose) return jsonError(404, `Compose file for '${id}' not found`)

  return new Response(compose, {
    headers: {
      'Content-Type': 'application/yaml',
      'Access-Control-Allow-Origin': CORS_ORIGIN,
      'Content-Disposition': `attachment; filename="${id}-compose.yml"`,
      'Cache-Control': `public, max-age=${CACHE_TTL}`,
    },
  })
}

// ── Helpers ───────────────────────────────────────────────────────────────────

function jsonError (status, message) {
  return new Response(JSON.stringify({ error: message }), {
    status,
    headers: { 'Content-Type': 'application/json', 'Access-Control-Allow-Origin': CORS_ORIGIN },
  })
}
