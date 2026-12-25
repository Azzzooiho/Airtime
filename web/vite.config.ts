// SPDX-License-Identifier: AGPL-3.0-or-later
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// For development: run the Go service, then "npm run dev".
export default defineConfig({
  plugins: [react()],
  server: { port: 5173, proxy: { '/api': 'http://127.0.0.1:8460' } },
  // light-dark() and nesting reach the browser as written.
  build: { target: 'esnext', cssTarget: 'esnext' },
  test: { environment: 'jsdom', globals: true, setupFiles: ['./src/test/setup.ts'], css: false },
})
