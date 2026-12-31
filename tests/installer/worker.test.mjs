// Tests installer/cloudflare-install-worker.js (issues #12, #60).
// Run: node --test tests/installer/worker.test.mjs
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const source = fs.readFileSync(path.join(here, '../../installer/cloudflare-install-worker.js'), 'utf8')
// The Worker is an ES module outside any "type": "module" package.
const worker = (await import('data:text/javascript,' + encodeURIComponent(source))).default

const env = { GITHUB_TOKEN: 'test-token' }

// Answers GitHub API calls from a list of releases and records the URLs.
function fakeGitHub(releases, files = { 'installer/install.sh': '#!/bin/bash\necho install\n' }) {
  const calls = []
  globalThis.fetch = async (url) => {
    calls.push(String(url))
    const u = new URL(url)
    if (u.pathname.endsWith('/releases')) {
      return new Response(JSON.stringify(releases), { status: 200 })
    }
    const m = u.pathname.match(/\/contents\/(.+)$/)
    if (u.pathname.includes('/releases/assets/')) {
      return new Response(`asset ${u.pathname.split('/').pop()}`, { status: 200 })
    }
    if (m && files[m[1]] !== undefined) {
      return new Response(`${files[m[1]]}# ref=${u.searchParams.get('ref')}\n`, { status: 200 })
    }
    return new Response('not found', { status: 404 })
  }
  return calls
}

const releases = [
  { tag_name: 'v0.7.0', draft: true, prerelease: false },
  { tag_name: 'v0.6.1-beta.1', draft: false, prerelease: true },
  { tag_name: 'v0.6.0', draft: false, prerelease: false },
]

test('scripts come from the newest published release, never from main', async () => {
  const calls = fakeGitHub(releases)
  const res = await worker.fetch(new Request('https://install.6dainas.cloud/'), env)
  assert.equal(res.status, 200)
  assert.equal(res.headers.get('x-6dainas-release'), 'v0.6.1-beta.1')
  assert.match(await res.text(), /# ref=v0\.6\.1-beta\.1/)
  assert.ok(calls.every((c) => !c.includes('ref=main')), calls.join('\n'))
})

test('drafts are skipped, prereleases too when ALLOW_PRERELEASE=false', async () => {
  fakeGitHub(releases)
  const res = await worker.fetch(new Request('https://install.6dainas.cloud/install.sh'), { ...env, ALLOW_PRERELEASE: 'false' })
  assert.equal(res.status, 200)
  assert.equal(res.headers.get('x-6dainas-release'), 'v0.6.0')
})

test('no published release: no script', async () => {
  fakeGitHub([{ tag_name: 'v0.7.0', draft: true, prerelease: false }])
  const res = await worker.fetch(new Request('https://install.6dainas.cloud/'), env)
  assert.equal(res.status, 503)
})

test('unknown paths and methods are refused', async () => {
  fakeGitHub(releases)
  assert.equal((await worker.fetch(new Request('https://install.6dainas.cloud/../etc/passwd'), env)).status, 404)
  assert.equal((await worker.fetch(new Request('https://install.6dainas.cloud/', { method: 'POST' }), env)).status, 405)
})

// ── Caching and rate limiting (#60) ─────────────────────────────────────────
// A cache with a clock the test can move. Bodies are stored in full.
function fakeCache() {
  const store = new Map()
  const clock = { now: 0 }
  globalThis.caches = {
    default: {
      async match(req) {
        const e = store.get(req.url)
        return e && e.expires > clock.now ? new Response(e.body, { headers: e.headers }) : undefined
      },
      async put(req, res) {
        const ttl = Number(/max-age=(\d+)/.exec(res.headers.get('cache-control'))[1])
        const headers = [...res.headers]
        store.set(req.url, { body: await res.arrayBuffer(), headers, expires: clock.now + ttl })
      },
    },
  }
  return clock
}

const pkg = (id, name = 'pkg.tar.gz') => ({
  id, name, size: `asset ${id}`.length, content_type: 'application/gzip',
  url: `https://api.github.com/repos/6dainas/6DAiNAS-OS/releases/assets/${id}`,
})
const published = (id) => [{ tag_name: 'v0.6.0', draft: false, prerelease: false, assets: [pkg(id)] }]

async function get(urlPath, extraEnv = {}, init = {}) {
  const pending = []
  const ctx = { waitUntil: (p) => pending.push(p) }
  const res = await worker.fetch(new Request(`https://install.6dainas.cloud${urlPath}`, init), { ...env, ...extraEnv }, ctx)
  const body = await res.text()
  await Promise.all(pending)
  return { status: res.status, headers: res.headers, body }
}

test('repeated requests are answered from the cache', async (t) => {
  t.after(() => delete globalThis.caches)
  const clock = fakeCache()
  const calls = fakeGitHub(published(7))
  for (let i = 0; i < 5; i++) {
    assert.equal((await get('/releases/v0.6.0/pkg.tar.gz')).body, 'asset 7')
    assert.match((await get('/')).body, /# ref=v0\.6\.0/)
  }
  assert.equal(calls.length, 3, calls.join('\n')) // list, asset, script
  clock.now += 61
  assert.equal((await get('/releases/v0.6.0/pkg.tar.gz')).headers.get('content-length'), '7')
  assert.equal(calls.length, 4, 'only the release list is asked for again')
})

test('made-up tags and files cost no GitHub request', async (t) => {
  t.after(() => delete globalThis.caches)
  fakeCache()
  const calls = fakeGitHub(published(7))
  for (let i = 0; i < 5; i++) {
    assert.equal((await get(`/releases/v9.9.${i}/pkg.tar.gz`)).status, 404)
    assert.equal((await get(`/releases/v0.6.0/nope-${i}`)).status, 404)
  }
  assert.equal(calls.length, 1, calls.join('\n'))
})

test('a version that is released again is not served from the old copy', async (t) => {
  t.after(() => delete globalThis.caches)
  const clock = fakeCache()
  fakeGitHub(published(7), { 'installer/install.sh': 'old\n' })
  await get('/releases/v0.6.0/pkg.tar.gz')
  assert.match((await get('/')).body, /^old/)
  fakeGitHub(published(8), { 'installer/install.sh': 'new\n' })
  clock.now += 61
  assert.equal((await get('/releases/v0.6.0/pkg.tar.gz')).body, 'asset 8')
  assert.match((await get('/')).body, /^new/)
})

test('installs keep working when the GitHub quota is used up', async (t) => {
  t.after(() => delete globalThis.caches)
  const clock = fakeCache()
  fakeGitHub(published(7))
  await get('/')
  await get('/releases/v0.6.0/pkg.tar.gz')
  globalThis.fetch = async () => new Response('rate limited', { status: 403 })
  clock.now += 3600
  assert.equal((await get('/')).status, 200)
  assert.equal((await get('/releases/v0.6.0/pkg.tar.gz')).body, 'asset 7')
})

test('an error from GitHub is not cached', async (t) => {
  t.after(() => delete globalThis.caches)
  fakeCache()
  globalThis.fetch = async () => new Response('rate limited', { status: 403 })
  assert.equal((await get('/')).status, 503)
  assert.equal((await get('/releases/v0.6.0/pkg.tar.gz')).status, 502)
  fakeGitHub(published(7))
  assert.equal((await get('/')).status, 200)
})

test('HEAD answers without downloading the file', async (t) => {
  t.after(() => delete globalThis.caches)
  fakeCache()
  const calls = fakeGitHub(published(7))
  const res = await get('/releases/v0.6.0/pkg.tar.gz', {}, { method: 'HEAD' })
  assert.equal(res.status, 200)
  assert.equal(res.headers.get('content-length'), '7')
  assert.equal(calls.length, 1)
})

test('the optional rate limiter counts per client IP', async () => {
  fakeGitHub(published(7))
  const seen = []
  const RATE_LIMITER = { limit: async ({ key }) => (seen.push(key), { success: key !== '192.0.2.1' }) }
  const from = (ip) => get('/', { RATE_LIMITER }, { headers: { 'cf-connecting-ip': ip } })
  assert.equal((await from('192.0.2.1')).status, 429)
  assert.equal((await from('192.0.2.2')).status, 200)
  assert.deepEqual(seen, ['192.0.2.1', '192.0.2.2'])
})
