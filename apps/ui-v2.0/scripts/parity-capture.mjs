#!/usr/bin/env node

import { createHash } from 'node:crypto'
import { copyFile, mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, isAbsolute, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawnSync } from 'node:child_process'
import { chromium } from 'playwright-core'
import { createFixtureResolver, FIXTURE_MODES } from './parity-fixtures.mjs'

const SCRIPT_DIR = dirname(fileURLToPath(import.meta.url))
const APP_ROOT = resolve(SCRIPT_DIR, '..')
const REPOSITORY_ROOT = resolve(APP_ROOT, '../..')
const REFERENCE_ROOT = join(REPOSITORY_ROOT, 'docs/6DAINAS-Assets/ui-v2.0 MockUp')
const DEFAULT_GATEWAY = 'http://10.0.0.6/ui-v2/'
const DEFAULT_EVIDENCE_ROOT = join(APP_ROOT, 'docs/parity-evidence/2026-08-13')
const VIEWPORT = { width: 1672, height: 941 }
const FIXED_NOW = '2026-08-13T07:45:00.000Z'

const ROUTES = [
  { slug: 'dashboard', hash: '/', title: 'Dashboard', reference: 'ChatGPT Image Aug 12, 2026, 10_19_52 AM.png' },
  { slug: 'analytics', hash: '/analytics', title: 'Analytics', reference: 'ChatGPT Image Aug 12, 2026, 12_42_28 PM.png' },
  { slug: 'alerts', hash: '/alerts', title: 'Alerts & Notifications', reference: 'ChatGPT Image Aug 12, 2026, 12_42_39 PM.png' },
  { slug: 'store', hash: '/store', title: '6D AI Store', reference: 'ChatGPT Image Aug 12, 2026, 12_42_48 PM.png' },
  { slug: 'marketplace', hash: '/marketplace', title: '6D AI Marketplace', reference: 'ChatGPT Image Aug 12, 2026, 12_42_55 PM.png' },
  { slug: 'connect', hash: '/connect', title: '6D AI Connect', reference: 'ChatGPT Image Aug 12, 2026, 12_43_02 PM.png' },
  { slug: 'apps', hash: '/apps', title: 'Apps', reference: 'ChatGPT Image Aug 12, 2026, 12_43_15 PM.png' },
  { slug: 'security', hash: '/security', title: '6D AI Security', reference: 'ChatGPT Image Aug 12, 2026, 12_43_32 PM.png' },
  { slug: 'network', hash: '/network', title: '6D AI Network', reference: 'ChatGPT Image Aug 12, 2026, 12_43_43 PM.png' },
  { slug: 'files', hash: '/files', title: 'File Manager', reference: 'ChatGPT Image Aug 12, 2026, 04_42_58 PM.png' },
]

const REGION_SELECTORS = {
  dashboard: {
    content: '.dashboard-content', hero: '.dashboard-hero', summaries: '.metric-grid',
    primaryRow: '.dashboard-grid-top', secondaryRow: '.dashboard-grid-bottom',
  },
  analytics: {
    content: '.analytics-content', heading: '.analytics-heading', summaries: '.analytics-summary-grid',
    performance: '.performance-panel', details: '.analytics-detail-grid',
  },
  alerts: {
    content: '.alerts-content', heading: '.alerts-heading', summaries: '.alert-summary-grid',
    main: '.alerts-main-grid', toolbar: '.alerts-toolbar', list: '.alert-list', support: '.alerts-sidebar',
  },
  store: {
    content: '.store-content', heading: '.store-heading', boundary: '.store-boundary',
    summaries: '.store-summary-grid', toolbar: '.store-toolbar', main: '.store-main-grid',
    catalog: '.store-catalog-panel', appGrid: '.store-app-grid', support: '.store-sidebar',
  },
  marketplace: {
    content: '.marketplace-content', heading: '.marketplace-heading', boundary: '.marketplace-boundary',
    summaries: '.marketplace-summary-grid', categories: '.marketplace-category-strip',
    toolbar: '.marketplace-toolbar', main: '.marketplace-body-grid',
    catalog: '.marketplace-catalog', appGrid: '.marketplace-app-grid', support: '.marketplace-sidebar',
  },
  connect: {
    content: '.connect-content', heading: '.connect-heading', boundary: '.connect-boundary',
    summaries: '.connect-summary-grid', main: '.connect-main-grid', resources: '.connect-resource-grid',
    topology: '.connect-topology-card', capabilityBoundary: '.connect-capability-card', operations: '.connect-operations-card',
  },
  apps: {
    content: '.apps-content', heading: '.apps-page-heading', summaries: '.app-summary-grid',
    toolbar: '.apps-toolbar', installed: '.installed-apps-panel', appGrid: '.managed-app-grid',
    details: '.apps-detail-grid',
  },
  security: {
    content: '.security-content', heading: '.security-heading', boundary: '.security-boundary',
    summaries: '.security-summary-grid', attackMap: '.cyber-attack-map-card', top: '.security-top-grid', controls: '.security-controls-card',
    events: '.security-events-card', lower: '.security-lower-grid', actions: '.security-action-grid',
  },
  network: {
    content: '.network-content', heading: '.network-heading', boundary: '.network-boundary',
    summaries: '.network-summary-grid', main: '.network-main-grid', adapters: '.network-table-card',
    traffic: '.network-traffic-card', lower: '.network-lower-grid', capabilities: '.network-capability-grid',
  },
  files: {
    content: '.files-content', heading: '.files-heading', boundary: '.files-boundary',
    summaries: '.files-summary-grid', toolbar: '.files-toolbar', pathbar: '.files-pathbar',
    browser: '.files-browser-grid', locations: '.files-sidebar', list: '.files-list-panel',
    details: '.files-details-panel', capabilityGates: '.files-capability-grid',
  },
}

function printHelp() {
  process.stdout.write(`Production-gateway UI 2.0 parity capture\n\n`)
  process.stdout.write(`Usage: pnpm parity:capture [options]\n\n`)
  process.stdout.write(`  --mode <${FIXTURE_MODES.join('|')}>\n`)
  process.stdout.write(`  --base-url <url>            Default: ${DEFAULT_GATEWAY}\n`)
  process.stdout.write(`  --output-dir <path>         Default: docs/parity-evidence/2026-08-13\n`)
  process.stdout.write(`  --chrome <path>             Explicit Chromium/Chrome executable\n`)
  process.stdout.write(`  --headed                    Show the browser during capture\n`)
  process.stdout.write(`  --no-compare                Skip ffmpeg overlays and diffs\n`)
  process.stdout.write(`  --allow-non-gateway         Permit a base URL other than the required gateway\n`)
  process.stdout.write(`  --help                      Show this help\n`)
}

function parseArguments(argv) {
  const options = {
    mode: 'representative',
    baseUrl: DEFAULT_GATEWAY,
    outputDir: DEFAULT_EVIDENCE_ROOT,
    chrome: process.env.PARITY_CHROME || '',
    headed: false,
    compare: true,
    allowNonGateway: false,
  }

  for (let index = 0; index < argv.length; index += 1) {
    const argument = argv[index]
    const next = () => {
      index += 1
      if (index >= argv.length) throw new Error(`${argument} requires a value.`)
      return argv[index]
    }
    if (argument === '--') continue
    if (argument === '--mode') options.mode = next()
    else if (argument === '--base-url') options.baseUrl = next()
    else if (argument === '--output-dir') options.outputDir = next()
    else if (argument === '--chrome') options.chrome = next()
    else if (argument === '--headed') options.headed = true
    else if (argument === '--no-compare') options.compare = false
    else if (argument === '--allow-non-gateway') options.allowNonGateway = true
    else if (argument === '--help' || argument === '-h') {
      printHelp()
      process.exit(0)
    } else throw new Error(`Unknown argument ${JSON.stringify(argument)}.`)
  }

  if (!FIXTURE_MODES.includes(options.mode)) {
    throw new Error(`Unknown fixture mode ${JSON.stringify(options.mode)}. Choose ${FIXTURE_MODES.join(', ')}.`)
  }
  options.baseUrl = new URL(options.baseUrl).href
  if (options.baseUrl !== DEFAULT_GATEWAY && !options.allowNonGateway) {
    throw new Error(`Capture must target ${DEFAULT_GATEWAY}. Pass --allow-non-gateway only for local harness debugging.`)
  }
  if (!isAbsolute(options.outputDir)) options.outputDir = resolve(APP_ROOT, options.outputDir)
  if (options.mode === 'failure' && options.outputDir === DEFAULT_EVIDENCE_ROOT) {
    options.outputDir = join(options.outputDir, 'failure')
  }
  return options
}

function commandOutput(command, args) {
  const result = spawnSync(command, args, { cwd: REPOSITORY_ROOT, encoding: 'utf8' })
  return result.status === 0 ? result.stdout.trim() : ''
}

async function sha256(path) {
  return createHash('sha256').update(await readFile(path)).digest('hex')
}

function compareImages(referencePath, candidatePath, overlayPath, diffPath) {
  const common = ['-hide_banner', '-loglevel', 'error', '-y', '-i', referencePath, '-i', candidatePath]
  const overlay = spawnSync('ffmpeg', [
    ...common,
    '-filter_complex', '[0:v][1:v]blend=all_expr=A*0.5+B*0.5',
    '-frames:v', '1', overlayPath,
  ], { encoding: 'utf8' })
  const diff = spawnSync('ffmpeg', [
    ...common,
    '-filter_complex', '[0:v][1:v]blend=all_mode=difference',
    '-frames:v', '1', diffPath,
  ], { encoding: 'utf8' })
  return {
    overlay: overlay.status === 0,
    diff: diff.status === 0,
    errors: [overlay.status === 0 ? '' : overlay.stderr, diff.status === 0 ? '' : diff.stderr].filter(Boolean),
  }
}

async function settlePage(page) {
  await page.waitForSelector('.app-shell', { state: 'visible', timeout: 20_000 })
  await page.waitForSelector('main.dashboard-page', { state: 'visible', timeout: 20_000 })
  await page.waitForLoadState('networkidle', { timeout: 5_000 }).catch(() => undefined)
  await page.evaluate(async () => {
    if (document.fonts?.ready) await document.fonts.ready
    await new Promise((resolveFrame) => requestAnimationFrame(() => requestAnimationFrame(resolveFrame)))
    document.documentElement.scrollTop = 0
    document.body.scrollTop = 0
    const main = document.querySelector('main.dashboard-page')
    if (main) main.scrollTop = 0
  })
  await page.addStyleTag({ content: `
    *, *::before, *::after {
      animation-delay: 0s !important;
      animation-duration: 0s !important;
      caret-color: transparent !important;
      scroll-behavior: auto !important;
      transition-delay: 0s !important;
      transition-duration: 0s !important;
    }
  ` })
  await page.waitForTimeout(500)
}

async function measurePage(page, route) {
  return page.evaluate(({ routeSlug, routeTitle, regionSelectors }) => {
    const round = (value) => Math.round(value * 100) / 100
    const rectFor = (element) => {
      if (!(element instanceof Element)) return null
      const rect = element.getBoundingClientRect()
      return {
        x: round(rect.x), y: round(rect.y), width: round(rect.width), height: round(rect.height),
        right: round(rect.right), bottom: round(rect.bottom),
      }
    }
    const intersectsViewport = (rect) => rect.width > 0 && rect.height > 0
      && rect.right > 0 && rect.bottom > 0 && rect.left < window.innerWidth && rect.top < window.innerHeight
    const isRendered = (element) => {
      if (!(element instanceof Element)) return false
      const style = getComputedStyle(element)
      const rect = element.getBoundingClientRect()
      return style.display !== 'none' && style.visibility !== 'hidden' && Number.parseFloat(style.opacity || '1') > 0
        && !element.closest('[aria-hidden="true"]') && intersectsViewport(rect)
    }
    const nodeDescriptor = (element) => {
      if (!(element instanceof Element)) return ''
      const id = element.id ? `#${element.id}` : ''
      const classes = [...element.classList].slice(0, 3).map((name) => `.${name}`).join('')
      return `${element.tagName.toLocaleLowerCase()}${id}${classes}`
    }
    const textRectangles = (node) => {
      const range = document.createRange()
      range.selectNodeContents(node)
      return [...range.getClientRects()].filter(intersectsViewport)
    }
    const isScreenReaderOnly = (element) => Boolean(element.closest('.sr-only, [aria-hidden="true"]'))

    const textSamples = []
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const text = node.textContent?.replace(/\s+/g, ' ').trim() || ''
      const parent = node.parentElement
      if (!text || !parent || !isRendered(parent) || isScreenReaderOnly(parent)) continue
      const rectangles = textRectangles(node)
      if (!rectangles.length) continue
      const size = Number.parseFloat(getComputedStyle(parent).fontSize)
      if (!Number.isFinite(size)) continue
      textSamples.push({
        px: round(size),
        text: text.slice(0, 160),
        element: nodeDescriptor(parent),
        box: rectFor(parent),
      })
    }
    textSamples.sort((left, right) => left.px - right.px || left.text.localeCompare(right.text))
    const undersizedText = textSamples.filter((sample) => sample.px < 12)

    const visibleTextInside = (control) => {
      const parts = []
      const controlWalker = document.createTreeWalker(control, NodeFilter.SHOW_TEXT)
      for (let node = controlWalker.nextNode(); node; node = controlWalker.nextNode()) {
        const parent = node.parentElement
        const text = node.textContent?.replace(/\s+/g, ' ').trim() || ''
        if (!text || !parent || isScreenReaderOnly(parent) || !isRendered(parent)) continue
        if (textRectangles(node).length) parts.push(text)
      }
      return parts.join(' ').trim()
    }

    const actionableSelector = 'button, a[href], input[type="button"], input[type="submit"], [role="button"]'
    const iconOnlyControls = [...document.querySelectorAll(actionableSelector)]
      .filter(isRendered)
      .map((element) => {
        const visibleText = visibleTextInside(element)
        const accessibleName = element.getAttribute('aria-label') || element.getAttribute('title') || ''
        const hasGraphic = Boolean(element.querySelector('svg, img, [class*="icon"]'))
        if (visibleText || (!accessibleName && !hasGraphic)) return null
        const box = rectFor(element)
        return {
          element: nodeDescriptor(element),
          accessibleName,
          disabled: element.matches(':disabled, [aria-disabled="true"]'),
          box,
          violation: Boolean(box && (box.width < 36 || box.height < 36)),
        }
      })
      .filter(Boolean)

    const html = document.documentElement
    const body = document.body
    const main = document.querySelector('main.dashboard-page')
    const overflowCandidates = [...document.querySelectorAll('body *')]
      .filter((element) => isRendered(element) && element.scrollWidth > element.clientWidth + 1)
      .map((element) => ({
        element: nodeDescriptor(element),
        clientWidth: round(element.clientWidth),
        scrollWidth: round(element.scrollWidth),
        overflowX: getComputedStyle(element).overflowX,
        box: rectFor(element),
      }))
      .slice(0, 30)

    const geometry = {
      shell: rectFor(document.querySelector('.app-shell')),
      header: rectFor(document.querySelector('.app-header')),
      leftNavigation: rectFor(document.querySelector('.side-navigation')),
      mainCanvas: rectFor(main),
      copilot: rectFor(document.querySelector('.copilot-panel')),
      statusBar: rectFor(document.querySelector('.system-status-bar')),
    }
    const shellAcceptance = {
      header: Boolean(geometry.header && geometry.header.height >= 56 && geometry.header.height <= 64),
      statusBar: Boolean(geometry.statusBar && geometry.statusBar.height >= 36 && geometry.statusBar.height <= 44),
      leftNavigation: Boolean(geometry.leftNavigation && geometry.leftNavigation.width >= 232 && geometry.leftNavigation.width <= 248),
      copilot: Boolean(geometry.copilot && geometry.copilot.width >= 288 && geometry.copilot.width <= 312),
      mainCanvas: Boolean(geometry.mainCanvas && geometry.mainCanvas.width >= 1070 && geometry.mainCanvas.width <= 1086),
    }
    const routeRegions = Object.fromEntries(Object.entries(regionSelectors).map(([name, selector]) => {
      const element = document.querySelector(selector)
      return [name, element ? {
        selector,
        box: rectFor(element),
        clientWidth: round(element.clientWidth), clientHeight: round(element.clientHeight),
        scrollWidth: round(element.scrollWidth), scrollHeight: round(element.scrollHeight),
        horizontalScroll: element.scrollWidth > element.clientWidth + 1,
        verticalScroll: element.scrollHeight > element.clientHeight + 1,
      } : null]
    }))

    return {
      route: routeSlug,
      title: routeTitle,
      url: window.location.href,
      documentTitle: document.title,
      viewport: {
        width: window.innerWidth,
        height: window.innerHeight,
        devicePixelRatio: window.devicePixelRatio,
        visualViewportScale: window.visualViewport?.scale ?? null,
      },
      geometry,
      routeRegions,
      shellAcceptance,
      visibleText: {
        count: textSamples.length,
        minimumPx: textSamples[0]?.px ?? null,
        undersizedCount: undersizedText.length,
        undersized: undersizedText.slice(0, 100),
      },
      horizontalOverflow: {
        documentPx: Math.max(0, Math.max(html.scrollWidth, body.scrollWidth) - window.innerWidth),
        documentScrollWidth: Math.max(html.scrollWidth, body.scrollWidth),
        mainPx: main ? Math.max(0, main.scrollWidth - main.clientWidth) : null,
        mainClientWidth: main?.clientWidth ?? null,
        mainScrollWidth: main?.scrollWidth ?? null,
        overflowingElements: overflowCandidates,
      },
      iconOnlyControls: {
        count: iconOnlyControls.length,
        violationCount: iconOnlyControls.filter((control) => control.violation).length,
        controls: iconOnlyControls,
      },
    }
  }, { routeSlug: route.slug, routeTitle: route.title, regionSelectors: REGION_SELECTORS[route.slug] })
}

function markdownSummary(manifest) {
  const lines = [
    '# UI 2.0 production-gateway parity evidence',
    '',
    `- Captured: ${manifest.capturedAt}`,
    `- Gateway: \`${manifest.baseUrl}\``,
    `- Fixture mode: \`${manifest.fixtureMode}\` (browser-level GET interception; test-only token)`,
    `- Viewport: ${manifest.viewport.width} × ${manifest.viewport.height} CSS px; DPR ${manifest.deviceScaleFactor}`,
    `- Browser: ${manifest.browser.version}`,
    `- Commit at capture: \`${manifest.commit || 'unavailable'}\``,
    `- Gateway entry asset: \`${manifest.gatewayEntryAsset || 'not detected'}\``,
    '',
    '## Automated measurements',
    '',
    '| Route | HTTP | Candidate | Overlay | Diff | Header | Nav | Main | Copilot | Status | Min text | <12px | Page overflow | Icon target violations |',
    '| --- | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |',
  ]
  for (const result of manifest.routes) {
    const geometry = result.measurements.geometry
    const relative = (path) => path.replace(`${manifest.outputDir}/`, '')
    const overlay = result.artifacts.overlay ? `[50%](${relative(result.artifacts.overlay)})` : 'not generated'
    const diff = result.artifacts.diff ? `[difference](${relative(result.artifacts.diff)})` : 'not generated'
    lines.push(`| ${result.title} | ${result.navigation.status ?? '—'} | [PNG](${relative(result.artifacts.candidate)}) | ${overlay} | ${diff} | ${geometry.header?.height ?? '—'} | ${geometry.leftNavigation?.width ?? '—'} | ${geometry.mainCanvas?.width ?? '—'} | ${geometry.copilot?.width ?? '—'} | ${geometry.statusBar?.height ?? '—'} | ${result.measurements.visibleText.minimumPx ?? '—'} | ${result.measurements.visibleText.undersizedCount} | ${result.measurements.horizontalOverflow.documentPx} | ${result.measurements.iconOnlyControls.violationCount} |`)
  }
  lines.push(
    '',
    '## Fixture and safety boundary',
    '',
    '- All `/v1/*` and `/v2/*` GET requests are fulfilled or explicitly rejected by the capture process. Unknown API reads receive 501 and never reach production.',
    '- Non-GET API requests are blocked. The token exists only in the isolated browser context and is never written to an artifact or log.',
    '- The fixture module is under `scripts/` and is not imported by `src/`, the Vite entry graph, or the production bundle.',
    '- `populated`, `long`, `warning`, and combined `representative` profiles are available. `failure` forces 503 responses and writes to a separate evidence subdirectory by default.',
    '',
    '## Interpretation limits',
    '',
    '- These images prove gateway-served shell/layout behavior with deterministic representative reads; they do not prove live backend correctness or release promotion state.',
    '- The difference images are intentionally unmasked. Text and conceptual content differences from the mockups therefore contribute to every diff.',
    '- The harness inventories visible geometry and icon-only target sizes. It does not open every modal or replace keyboard/focus acceptance testing.',
    '- Automated guardrails do not by themselves establish visual parity; overlays still require route-by-route human review.',
    '',
  )
  return lines.join('\n')
}

async function main() {
  const options = parseArguments(process.argv.slice(2))
  const fixtureFor = createFixtureResolver(options.mode)
  const gatewayOrigin = new URL(options.baseUrl).origin
  const outputDirectories = {
    candidates: join(options.outputDir, 'candidates'),
    references: join(options.outputDir, 'references'),
    overlays: join(options.outputDir, 'overlays'),
    diffs: join(options.outputDir, 'diffs'),
    measurements: join(options.outputDir, 'measurements'),
  }
  await Promise.all(Object.values(outputDirectories).map((path) => mkdir(path, { recursive: true })))

  const launchOptions = {
    headless: !options.headed,
    args: [
      '--disable-background-networking',
      '--disable-component-update',
      '--disable-default-apps',
      '--disable-features=Translate,BackForwardCache',
      '--disable-renderer-backgrounding',
      '--force-device-scale-factor=1',
      '--hide-scrollbars=false',
      '--no-first-run',
    ],
  }
  if (options.chrome) launchOptions.executablePath = options.chrome
  else launchOptions.channel = 'chrome'

  const browser = await chromium.launch(launchOptions)
  const context = await browser.newContext({
    viewport: VIEWPORT,
    deviceScaleFactor: 1,
    reducedMotion: 'reduce',
    colorScheme: 'dark',
    locale: 'en-IN',
    timezoneId: 'Asia/Kolkata',
    serviceWorkers: 'block',
  })
  const requestLog = []
  let currentRoute = 'initialization'

  await context.addInitScript(({ fixedNow }) => {
    const TOKEN_KEY = 'access_token'
    const REFRESH_KEY = 'refresh_token'
    const EXPIRY_KEY = 'expires_at'
    localStorage.setItem('access_token', 'ui-v2-parity-harness-token')
    localStorage.setItem('refresh_token', 'ui-v2-parity-harness-refresh-token')
    localStorage.setItem('expires_at', '4102444800')
    localStorage.setItem('lang', 'en_in')
    const nativeGetItem = Storage.prototype.getItem
    const nativeSetItem = Storage.prototype.setItem
    const nativeRemoveItem = Storage.prototype.removeItem
    Storage.prototype.getItem = function getItem(key) {
      if (this === localStorage && key === TOKEN_KEY) return 'ui-v2-parity-harness-token'
      if (this === localStorage && key === REFRESH_KEY) return 'ui-v2-parity-harness-refresh-token'
      if (this === localStorage && key === EXPIRY_KEY) return '4102444800'
      return nativeGetItem.call(this, key)
    }
    Storage.prototype.setItem = function setItem(key, value) {
      if (this === localStorage && [TOKEN_KEY, REFRESH_KEY, EXPIRY_KEY].includes(key)) return undefined
      return nativeSetItem.call(this, key, value)
    }
    Storage.prototype.removeItem = function removeItem(key) {
      if (this === localStorage && [TOKEN_KEY, REFRESH_KEY, EXPIRY_KEY].includes(key)) return undefined
      return nativeRemoveItem.call(this, key)
    }
    const NativeDate = Date
    const fixedTimestamp = NativeDate.parse(fixedNow)
    class FixedDate extends NativeDate {
      constructor(...args) {
        super(...(args.length ? args : [fixedTimestamp]))
      }
      static now() { return fixedTimestamp }
    }
    Object.setPrototypeOf(FixedDate, NativeDate)
    globalThis.Date = FixedDate
  }, { fixedNow: FIXED_NOW })

  await context.route('**/*', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const isApi = url.pathname.startsWith('/v1/') || url.pathname.startsWith('/v2/')
    if (!isApi) {
      if (url.origin !== gatewayOrigin) {
        requestLog.push({ route: currentRoute, method: request.method(), path: `${url.origin}${url.pathname}`, result: 'blocked-external-request' })
        await route.abort('blockedbyclient')
        return
      }
      await route.continue()
      return
    }

    if (request.method() !== 'GET') {
      requestLog.push({ route: currentRoute, method: request.method(), path: `${url.pathname}${url.search}`, result: 'blocked-write' })
      await route.abort('blockedbyclient')
      return
    }

    const fixture = fixtureFor(url)
    if (!fixture) {
      requestLog.push({ route: currentRoute, method: 'GET', path: `${url.pathname}${url.search}`, result: 'blocked-unknown-read' })
      await route.fulfill({
        status: 501,
        contentType: 'application/json; charset=utf-8',
        headers: { 'Cache-Control': 'no-store', 'X-Parity-Fixture': options.mode },
        body: JSON.stringify({ success: 501, message: 'No parity fixture is registered for this read.', data: null }),
      })
      return
    }
    requestLog.push({ route: currentRoute, method: 'GET', path: `${url.pathname}${url.search}`, result: `fixture-${fixture.status}` })
    await route.fulfill({
      ...fixture,
      headers: { 'Cache-Control': 'no-store', 'X-Parity-Fixture': options.mode },
    })
  })

  const manifest = {
    schemaVersion: 1,
    capturedAt: new Date().toISOString(),
    fixedBrowserTime: FIXED_NOW,
    baseUrl: options.baseUrl,
    productionGatewayTarget: options.baseUrl === DEFAULT_GATEWAY,
    fixtureMode: options.mode,
    viewport: VIEWPORT,
    deviceScaleFactor: 1,
    reducedMotion: 'reduce',
    outputDir: options.outputDir,
    repositoryRoot: REPOSITORY_ROOT,
    commit: commandOutput('git', ['rev-parse', 'HEAD']),
    worktreeDirty: Boolean(commandOutput('git', ['status', '--porcelain'])),
    browser: { version: browser.version(), headless: !options.headed },
    runtime: {
      node: process.version,
      platform: `${process.platform}-${process.arch}`,
      ffmpeg: commandOutput('ffmpeg', ['-version']).split('\n')[0] || 'unavailable',
    },
    gatewayEntryAsset: '',
    routes: [],
    requestLog: [],
    comparisonErrors: [],
  }

  try {
    for (const route of ROUTES) {
      currentRoute = route.slug
      const consoleErrors = []
      const pageErrors = []
      const failedRequests = []
      const page = await context.newPage()
      page.on('console', (message) => {
        if (message.type() === 'error') consoleErrors.push(message.text())
      })
      page.on('pageerror', (error) => pageErrors.push(error.message))
      page.on('requestfailed', (request) => {
        const url = new URL(request.url())
        failedRequests.push({ method: request.method(), path: `${url.pathname}${url.search}`, error: request.failure()?.errorText || 'unknown' })
      })

      const url = `${options.baseUrl}#${route.hash}`
      process.stdout.write(`Capturing ${route.title} at ${url}\n`)
      const navigationResponse = await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 30_000 })
      await settlePage(page)
      if (!manifest.gatewayEntryAsset) {
        manifest.gatewayEntryAsset = await page.evaluate(() => {
          const script = [...document.scripts].find((entry) => /\/ui-v2\/assets\/index-[^/]+\.js/.test(entry.src))
          return script?.getAttribute('src') || ''
        })
      }

      const candidatePath = join(outputDirectories.candidates, `${route.slug}.png`)
      const referencePath = join(outputDirectories.references, `${route.slug}.png`)
      const overlayPath = join(outputDirectories.overlays, `${route.slug}.png`)
      const diffPath = join(outputDirectories.diffs, `${route.slug}.png`)
      const measurementPath = join(outputDirectories.measurements, `${route.slug}.json`)
      await page.screenshot({ path: candidatePath, fullPage: false, animations: 'disabled', caret: 'hide' })
      const measurements = await measurePage(page, route)
      await copyFile(join(REFERENCE_ROOT, route.reference), referencePath)
      await writeFile(measurementPath, `${JSON.stringify(measurements, null, 2)}\n`)

      let comparisons = { overlay: false, diff: false, errors: [] }
      if (options.compare) comparisons = compareImages(referencePath, candidatePath, overlayPath, diffPath)
      manifest.comparisonErrors.push(...comparisons.errors.map((error) => ({ route: route.slug, error })))
      manifest.routes.push({
        slug: route.slug,
        title: route.title,
        hash: route.hash,
        navigation: {
          status: navigationResponse?.status() ?? null,
          contentType: navigationResponse?.headers()['content-type'] || '',
        },
        referenceSource: join(REFERENCE_ROOT, route.reference),
        artifacts: {
          candidate: candidatePath,
          reference: referencePath,
          overlay: options.compare && comparisons.overlay ? overlayPath : null,
          diff: options.compare && comparisons.diff ? diffPath : null,
          measurements: measurementPath,
        },
        hashes: { candidate: await sha256(candidatePath), reference: await sha256(referencePath) },
        comparisons,
        consoleErrors,
        pageErrors,
        failedRequests,
        measurements,
      })
      await page.close()
    }
  } finally {
    manifest.requestLog = requestLog
    await context.close()
    await browser.close()
  }

  const manifestPath = join(options.outputDir, 'manifest.json')
  const summaryPath = join(options.outputDir, 'README.md')
  await writeFile(manifestPath, `${JSON.stringify(manifest, null, 2)}\n`)
  await writeFile(summaryPath, markdownSummary(manifest))
  process.stdout.write(`Evidence written to ${options.outputDir}\n`)
  process.stdout.write(`Manifest: ${manifestPath}\n`)
  process.stdout.write(`Summary: ${summaryPath}\n`)
}

main().catch((error) => {
  process.stderr.write(`${error instanceof Error ? error.stack || error.message : String(error)}\n`)
  process.exitCode = 1
})
