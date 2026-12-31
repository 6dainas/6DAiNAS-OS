import { defineConfig } from '@playwright/test'

/*
 * Visual tests for the shell. They run against the production build (pnpm build first)
 * with every API answered from scripts/parity-fixtures.mjs, so they need no NAS.
 * Set PLAYWRIGHT_CHROMIUM_PATH to use a browser that is already on the machine.
 */
const PORT = 4183

export default defineConfig({
  testDir: 'tests/visual',
  testMatch: '*.visual.ts',
  outputDir: 'node_modules/.tmp/visual-results',
  snapshotPathTemplate: 'tests/visual/screenshots/{arg}{ext}',
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  reporter: [['list']],
  // Text edges and blur differ a little between browser builds; a moved or missing block is far more than this.
  expect: { toHaveScreenshot: { maxDiffPixelRatio: 0.01 } },
  use: {
    baseURL: `http://127.0.0.1:${PORT}/ui-v2/`,
    colorScheme: 'dark',
    contextOptions: { reducedMotion: 'reduce' },
    locale: 'en-IN',
    timezoneId: 'Asia/Kolkata',
    launchOptions: {
      executablePath: process.env.PLAYWRIGHT_CHROMIUM_PATH || undefined,
      args: ['--font-render-hinting=none'],
    },
  },
  webServer: {
    command: `node node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port ${PORT} --strictPort`,
    url: `http://127.0.0.1:${PORT}/ui-v2/`,
    reuseExistingServer: false,
    // Vite keeps a lock per project and removes it only on a clean exit.
    gracefulShutdown: { signal: 'SIGTERM', timeout: 2_000 },
  },
})
