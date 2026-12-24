import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { mockApi } from './mock/plugin.ts'

export default defineConfig(({ command, mode }) => ({
  plugins: [
    react(),
    tailwindcss(),
    // `npm run dev:mock`: an in-memory API for working without the Go server. Never part of a build.
    ...(command === 'serve' && mode.startsWith('mock') ? [mockApi(mode)] : []),
  ],
  // public/.gitkeep is copied along, so emptying the directory does not lose the tracked file.
  build: { outDir: '../internal/webui/dist', emptyOutDir: true, assetsInlineLimit: 0 },
  server: mode.startsWith('mock') ? {} : { proxy: { '/api': 'http://localhost:8080', '/llms.txt': 'http://localhost:8080' } },
  worker: { format: 'es' },
  test: { environment: 'jsdom', include: ['src/**/*.test.{ts,tsx}'], setupFiles: ['src/test/setup.ts'] },
}))
