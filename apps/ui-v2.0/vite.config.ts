import { cpSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import pkg from './package.json' with { type: 'json' }

// The browser policy lives in package.json; the build is compiled for exactly those versions.
const buildTarget = pkg.browserslist.map((entry) => entry.replace('ios_saf', 'ios').replace(' >= ', ''))

// The fonts, character maps and decoders that the PDF viewer loads when a file needs them.
const pdfAssets = {
  name: 'pdf-assets',
  apply: 'build' as const,
  writeBundle() {
    for (const folder of ['cmaps', 'iccs', 'standard_fonts', 'wasm']) {
      cpSync(new URL(`./node_modules/pdfjs-dist/${folder}`, import.meta.url), new URL(`./dist/pdfjs/${folder}`, import.meta.url), { recursive: true })
    }
  },
}

export default defineConfig({
  base: '/ui-v2/',
  plugins: [vue(), pdfAssets],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  build: {
    target: buildTarget,
    outDir: 'dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/v1': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true, ws: true },
      '/v2': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true, ws: true },
      '/v3': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true },
    },
  },
  preview: {
    proxy: {
      '/v1': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true, ws: true },
      '/v2': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true, ws: true },
      '/v3': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: './src/test/setup.ts',
  },
})
