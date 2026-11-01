// Tests installer/cloudflare-install-worker.js (issue #12).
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
