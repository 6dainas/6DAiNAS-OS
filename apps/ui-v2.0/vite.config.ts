import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  base: '/ui-v2/',
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/v1': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true, ws: true },
      '/v2': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true, ws: true },
    },
  },
  preview: {
    proxy: {
      '/v1': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true, ws: true },
      '/v2': { target: process.env.VITE_API_PROXY_TARGET ?? 'http://10.0.0.6', changeOrigin: true, ws: true },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: './src/test/setup.ts',
  },
})
