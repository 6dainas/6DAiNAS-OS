import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createFixtureResolver } from '../../scripts/parity-fixtures.mjs'

// The widths of docs/IMPLEMENTATION_PLAN.md, Milestone 1.
const WIDTHS = [[1672, 941], [1440, 900], [1024, 768], [768, 1024], [390, 844]] as const
const PHONE = { width: 390, height: 844 }

// The app names Inter but does not ship it. The tests load it, so text has the same width on every machine.
const require = createRequire(import.meta.url)
const fontFaces = [400, 600, 700].map((weight) => {
  const file = readFileSync(require.resolve(`@fontsource/inter/files/inter-latin-${weight}-normal.woff2`))
  return `@font-face{font-family:Inter;font-weight:${weight};src:url(data:font/woff2;base64,${file.toString('base64')})}`
}).join('')

const copilotReady = JSON.stringify({ success: 200, data: {
  enabled: true, provider: 'ollama', state: 'ready', ready: true, configured_model: 'qwen3:0.6b', available_models: [], version: '0.32.5',
  limits: { max_messages: 12, max_message_bytes: 2048, max_conversation_bytes: 3072, max_output_tokens: 256, context_tokens: 4096 },
  message: '', retry_available: false,
} })

async function openDashboard(page: Page): Promise<void> {
  const fixtureFor = createFixtureResolver('representative')
  // The clock keeps running: Vue ignores bubbling events when Date.now() stands still.
  await page.clock.install({ time: new Date('2026-08-13T07:45:00Z') })
  await page.addInitScript(() => {
    localStorage.setItem('access_token', 'visual-test')
    localStorage.setItem('refresh_token', 'visual-test')
    localStorage.setItem('expires_at', '4102444800')
  })
  await page.route((url) => /^\/v[12]\//.test(url.pathname), (route) => {
    if (route.request().url().endsWith('/v1/copilot/status')) return route.fulfill({ contentType: 'application/json', body: copilotReady })
    const fixture = route.request().method() === 'GET' ? fixtureFor(new URL(route.request().url())) : null
    return route.fulfill(fixture ?? { status: 501, contentType: 'application/json', body: '{"message":"No fixture"}' })
  })
  await page.goto('./#/')
  await page.addStyleTag({ content: fontFaces })
  await page.locator('.dash').waitFor()
  await expect(page.getByRole('button', { name: /^Notifications, \d+ unread/ })).toBeVisible()
  await page.evaluate(() => Promise.all([400, 600, 700].map((weight) => document.fonts.load(`${weight} 14px Inter`))))
}

/** Tabs through the whole page once and returns the controls that took focus outside the window. */
async function focusedOffScreen(page: Page): Promise<string[]> {
  const lost: string[] = []
  const seen = new Set<string>()
  for (let step = 0; step < 80; step += 1) {
    await page.keyboard.press('Tab')
    const stop = await page.evaluate(() => {
      const element = document.activeElement as HTMLElement
      const box = element.getBoundingClientRect()
      const all = [...document.querySelectorAll('*')]
      return {
        id: String(all.indexOf(element)),
        name: element.getAttribute('aria-label') || element.textContent?.trim().slice(0, 40) || element.tagName,
        // Past the last control, focus leaves the page and the body holds it.
        visible: element === document.body || (box.right > 0 && box.left < innerWidth && box.bottom > 0 && box.top < innerHeight),
      }
    })
    if (seen.has(stop.id)) break
    seen.add(stop.id)
    if (!stop.visible) lost.push(stop.name)
  }
  expect(seen.size).toBeGreaterThan(10)
  return lost
}

for (const [width, height] of WIDTHS) {
  test.describe(`${width}px`, () => {
    test.use({ viewport: { width, height } })

    test('shell looks right, fits, and is readable', async ({ page }) => {
      await openDashboard(page)
      await expect(page).toHaveScreenshot(`dashboard-${width}.png`)
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()
      expect(violations.map(({ id, nodes }) => `${id}: ${nodes.map((node) => node.target).join(', ')}`)).toEqual([])
    })

    test('Tab only reaches controls that are on the screen', async ({ page }) => {
      await openDashboard(page)
      expect(await focusedOffScreen(page)).toEqual([])
    })
  })
}

test('6D AI drawer takes focus, closes with Esc and gives focus back', async ({ page }) => {
  await page.setViewportSize({ width: 1024, height: 768 })
  await openDashboard(page)
  const ask = page.getByRole('button', { name: 'Ask 6D AI' })
  await ask.focus()
  await page.keyboard.press('Enter')
  const panel = page.getByRole('complementary', { name: '6D AI Copilot' })
  await expect(panel.getByRole('textbox')).toBeFocused()
  await expect(page).toHaveScreenshot('copilot-1024.png')
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
  await expect(ask).toBeFocused()
})

test.describe('phone', () => {
  test.use({ viewport: PHONE })

  test('menu takes focus, keeps Tab inside, closes with Esc and gives focus back', async ({ page }) => {
    await openDashboard(page)
    const more = page.getByRole('button', { name: 'More pages' })
    await more.focus()
    await page.keyboard.press('Enter')
    const menu = page.getByRole('complementary', { name: 'Main navigation' })
    await expect(menu.getByRole('button', { name: 'Close navigation' })).toBeFocused()
    await expect(page).toHaveScreenshot('menu-390.png')
    await page.keyboard.press('Shift+Tab')
    await expect(menu.getByRole('button', { name: 'Sign out' })).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(more).toBeFocused()
    await expect(menu).toHaveAttribute('inert', '')
  })

  test('Edit profile from the menu opens the dialog and Esc closes it', async ({ page }) => {
    await openDashboard(page)
    await page.getByRole('button', { name: 'More pages' }).click()
    await page.getByRole('button', { name: /Edit profile/ }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.locator(':focus')).toHaveCount(1)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('button', { name: 'More pages' })).toBeFocused()
  })

  test('search icon opens the search box, which stays open while it filters', async ({ page }) => {
    await openDashboard(page)
    await page.locator('.global-search').click()
    const box = page.getByRole('searchbox')
    await expect(box).toBeFocused()
    await box.fill('immich')
    await box.blur()
    expect((await box.boundingBox())!.width).toBeGreaterThan(200)
    await expect(page).toHaveScreenshot('search-390.png')
    await expect(page.locator('.dash')).toContainText('Immich')
    await expect(page.locator('.dash')).not.toContainText('Jellyfin')
    await page.getByRole('button', { name: 'Clear search' }).click()
    await box.blur()
    expect((await page.locator('.global-search').boundingBox())!.width).toBeLessThan(50)
  })
})
