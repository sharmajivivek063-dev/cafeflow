import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import { mockCatalog } from './mock/catalog'

export default defineConfig(({ mode }) => ({
  plugins: [react(), ...(mode === 'mock' ? [mockCatalog()] : [])],
  server: { port: 5173, strictPort: true },
  test: { environment: 'jsdom', setupFiles: ['./src/test/setup.ts'], include: ['src/**/*.test.{ts,tsx}'] },
}))
