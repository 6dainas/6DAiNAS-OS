#!/usr/bin/env node

import { mkdir, writeFile } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'
import { createFixtureResolver } from './parity-fixtures.mjs'

const APP_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const BASE_URL = 'http://10.0.0.6/ui-v2/'
const OUTPUT = resolve(APP_ROOT, 'docs/parity-evidence/2026-08-13/responsive-smoke.json')
const ROUTES = [
  ['dashboard', '/'], ['analytics', '/analytics'], ['alerts', '/alerts'], ['store', '/store'],
  ['marketplace', '/marketplace'], ['connect', '/connect'], ['apps', '/apps'],
  ['security', '/security'], ['network', '/network'], ['files', '/files'],
]
const VIEWPORTS = [
  { label: '1440x900', width: 1440, height: 900 },
  { label: '1280x800', width: 1280, height: 800 },
  { label: '1024x768', width: 1024, height: 768 },
  { label: '390x844', width: 390, height: 844 },
  { label: '200%-reflow-equivalent', width: 836, height: 471, note: '1672x941 CSS viewport reflowed to half width and height' },
]

async function measure(page) {
  return page.evaluate(() => {
    const round = (value) => Math.round(value * 100) / 100
    const descriptor = (element) => {
      const id = element.id ? `#${element.id}` : ''
      const classes = [...element.classList].slice(0, 3).map((name) => `.${name}`).join('')
      return `${element.tagName.toLowerCase()}${id}${classes}`
    }
    const box = (element) => {
      if (!(element instanceof Element)) return null
      const rect = element.getBoundingClientRect()
      return { x: round(rect.x), y: round(rect.y), width: round(rect.width), height: round(rect.height) }
    }
    const intersects = (rect) => rect.width > 0 && rect.height > 0 && rect.right > 0 && rect.bottom > 0
      && rect.left < innerWidth && rect.top < innerHeight
    const rendered = (element) => {
      if (!(element instanceof Element)) return false
      const style = getComputedStyle(element)
      return style.display !== 'none' && style.visibility !== 'hidden' && Number(style.opacity) > 0
        && !element.closest('[aria-hidden="true"]') && intersects(element.getBoundingClientRect())
    }
    const textSamples = []
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const text = node.textContent?.replace(/\s+/g, ' ').trim()
      const parent = node.parentElement
      if (!text || !parent || !rendered(parent) || parent.closest('.sr-only')) continue
      const range = document.createRange()
      range.selectNodeContents(node)
      if (![...range.getClientRects()].some(intersects)) continue
      const px = Number.parseFloat(getComputedStyle(parent).fontSize)
      if (Number.isFinite(px)) textSamples.push({ px: round(px), text: text.slice(0, 80), element: descriptor(parent) })
    }
    const visibleText = (control) => {
      const range = document.createRange()
      const text = control.textContent?.replace(/\s+/g, ' ').trim() || ''
      if (!text) return ''
      range.selectNodeContents(control)
      return [...range.getClientRects()].some(intersects) ? text : ''
    }
    const iconViolations = [...document.querySelectorAll('button, a[href], [role="button"]')]
      .filter(rendered)
      .filter((element) => !visibleText(element) && (element.getAttribute('aria-label') || element.getAttribute('title'))
        && element.querySelector('svg, img'))
      .map((element) => ({ element: descriptor(element), box: box(element) }))
      .filter((entry) => entry.box.width < 36 || entry.box.height < 36)
    const main = document.querySelector('main.dashboard-page')
    const html = document.documentElement
    const body = document.body
    return {
      viewport: { width: innerWidth, height: innerHeight, devicePixelRatio, scale: visualViewport?.scale ?? null },
      geometry: {
        header: box(document.querySelector('.app-header')),
        navigation: box(document.querySelector('.side-navigation')),
        main: box(main),
        copilot: box(document.querySelector('.copilot-panel')),
        status: box(document.querySelector('.system-status-bar')),
      },
      text: {
        minimumPx: textSamples.length ? Math.min(...textSamples.map((sample) => sample.px)) : null,
        undersized: textSamples.filter((sample) => sample.px < 12),
      },
      overflow: {
        documentX: Math.max(0, Math.max(html.scrollWidth, body.scrollWidth) - innerWidth),
        mainX: main ? Math.max(0, main.scrollWidth - main.clientWidth) : null,
        mainVerticalScrollAvailable: main ? main.scrollHeight > main.clientHeight : null,
      },
      iconTargetViolations: iconViolations,
    }
  })
}

async function exerciseDrawers(page, width) {
  const result = { navigation: 'not-applicable', copilot: 'not-applicable' }
  // Up to 680px the sidebar is a drawer opened from the tab bar. From 681px it is in the layout.
  if (width <= 680) {
    await page.locator('.mobile-tab-bar button[aria-label="More pages"]').click()
    const nav = page.locator('.side-navigation')
    await nav.waitFor({ state: 'visible' })
    await page.waitForTimeout(260)
    const rect = await nav.boundingBox()
    result.navigation = Boolean(rect && rect.x >= 0 && rect.x + rect.width <= width)
    await page.locator('.curved-nav .nav-close').click()
    await page.waitForTimeout(260)
  }
  // 6D AI is a drawer at every width.
  await page.locator('.ask-ai-button').click()
  const copilot = page.locator('.copilot-panel')
  await page.waitForTimeout(260)
  const rect = await copilot.boundingBox()
  result.copilot = Boolean(rect && rect.x >= 0 && rect.x + rect.width <= width)
  await page.locator('.mobile-copilot-close').click()
  await page.waitForTimeout(260)
  return result
}

async function checkVisibleFocus(page) {
  const selector = '.app-header a[href], .app-header button:not(:disabled), .app-header input:not(:disabled)'
  await page.locator(selector).first().focus()
  await page.keyboard.press('Tab')
  return page.evaluate(() => {
    const active = document.activeElement
    if (!(active instanceof Element)) return { element: null, visible: false, boxShadow: '', outline: '' }
    const style = getComputedStyle(active)
    const id = active.id ? `#${active.id}` : ''
    const classes = [...active.classList].slice(0, 3).map((name) => `.${name}`).join('')
    return {
      element: `${active.tagName.toLowerCase()}${id}${classes}`,
      visible: style.outlineStyle !== 'none' || style.boxShadow !== 'none',
      boxShadow: style.boxShadow,
      outline: `${style.outlineStyle} ${style.outlineWidth}`,
    }
  })
}

async function main() {
  const fixtureFor = createFixtureResolver('representative')
  const browser = await chromium.launch({ channel: 'chrome', headless: true, args: ['--force-device-scale-factor=1'] })
  const results = []
  const requestAudit = []
  let gatewayEntryAsset = ''
  try {
    for (const viewport of VIEWPORTS) {
      const context = await browser.newContext({
        viewport: { width: viewport.width, height: viewport.height }, deviceScaleFactor: 1,
        reducedMotion: 'reduce', colorScheme: 'dark', locale: 'en-IN', timezoneId: 'Asia/Kolkata', serviceWorkers: 'block',
      })
      await context.addInitScript(() => {
        localStorage.setItem('access_token', 'ui-v2-responsive-smoke-token')
        localStorage.setItem('refresh_token', 'ui-v2-responsive-smoke-refresh')
        localStorage.setItem('expires_at', '4102444800')
      })
      await context.route('**/*', async (route) => {
        const request = route.request()
        const url = new URL(request.url())
        const api = url.pathname.startsWith('/v1/') || url.pathname.startsWith('/v2/')
        if (!api) {
          if (url.origin !== new URL(BASE_URL).origin) {
            requestAudit.push({ result: 'blocked-external', method: request.method(), url: url.href })
            await route.abort('blockedbyclient')
          } else await route.continue()
          return
        }
        if (request.method() !== 'GET') {
          requestAudit.push({ result: 'blocked-write', method: request.method(), path: url.pathname })
          await route.abort('blockedbyclient')
          return
        }
        const fixture = fixtureFor(url)
        requestAudit.push({ result: fixture ? `fixture-${fixture.status}` : 'blocked-unknown', method: 'GET', path: url.pathname })
        await route.fulfill(fixture || { status: 501, contentType: 'application/json', body: '{"message":"No fixture"}' })
      })
      for (const [slug, hash] of ROUTES) {
        const page = await context.newPage()
        const response = await page.goto(`${BASE_URL}#${hash}`, { waitUntil: 'domcontentloaded', timeout: 30_000 })
        await page.waitForSelector('main.dashboard-page', { state: 'visible' })
        await page.waitForLoadState('networkidle', { timeout: 5_000 }).catch(() => undefined)
        await page.evaluate(async () => {
          if (document.fonts?.ready) await document.fonts.ready
          await new Promise((resolveFrame) => requestAnimationFrame(() => requestAnimationFrame(resolveFrame)))
        })
        if (!gatewayEntryAsset) {
          gatewayEntryAsset = await page.evaluate(() => [...document.scripts]
            .find((entry) => /\/ui-v2\/assets\/index-[^/]+\.js/.test(entry.src))?.getAttribute('src') || '')
        }
        const focus = await checkVisibleFocus(page)
        const drawers = await exerciseDrawers(page, viewport.width)
        const measurements = await measure(page)
        results.push({ viewportLabel: viewport.label, route: slug, httpStatus: response?.status() ?? null, drawers, focus, ...measurements })
        await page.close()
      }
      await context.close()
    }
  } finally {
    await browser.close()
  }

  const failures = results.filter((result) => result.httpStatus !== 200
    || result.text.minimumPx < 12 || result.text.undersized.length
    || result.overflow.documentX || result.overflow.mainX
    || result.iconTargetViolations.length
    || result.drawers.navigation === false || result.drawers.copilot === false
    || !result.focus.visible)
  const output = {
    capturedAt: new Date().toISOString(), baseUrl: BASE_URL, gatewayEntryAsset, fixtureMode: 'representative',
    viewports: VIEWPORTS, routeCount: ROUTES.length, sampleCount: results.length,
    acceptance: { minimumTextPx: 12, minimumIconOnlyTargetPx: 36, horizontalOverflowPx: 0 },
    requestAudit: {
      total: requestAudit.length,
      fixture: requestAudit.filter((entry) => entry.result.startsWith('fixture-')).length,
      blockedExternal: requestAudit.filter((entry) => entry.result === 'blocked-external').length,
      blockedWrite: requestAudit.filter((entry) => entry.result === 'blocked-write').length,
      blockedUnknown: requestAudit.filter((entry) => entry.result === 'blocked-unknown').length,
    },
    failureCount: failures.length, failures, results,
  }
  await mkdir(dirname(OUTPUT), { recursive: true })
  await writeFile(OUTPUT, `${JSON.stringify(output, null, 2)}\n`)
  process.stdout.write(`Responsive evidence written to ${OUTPUT}\nSamples: ${results.length}; failures: ${failures.length}\n`)
  if (failures.length) process.exitCode = 1
}

main().catch((error) => {
  process.stderr.write(`${error instanceof Error ? error.stack || error.message : String(error)}\n`)
  process.exitCode = 1
})
