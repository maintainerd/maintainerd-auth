import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

// No app here: the console and identity bundle this source themselves (ARC-017).
// This config only runs the package's own tests.
export default defineConfig({
  plugins: [react()],
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts', './src/test/i18n.ts'],
    css: false,
    testTimeout: 15000,
    coverage: {
      provider: 'v8',
      reporter: ['text', 'text-summary', 'lcov'],
      include: ['src/**'],
      exclude: ['**/*.test.{ts,tsx}', '**/*.d.ts', 'src/test/**'],
      // The floor CI enforces through `npm run test:cov`: measured on 2026-12-06,
      // rounded down. Raise it as coverage grows; never lower it to make a PR pass.
      thresholds: {
        statements: 100,
        branches: 94,
        functions: 100,
        lines: 100,
      },
    },
  },
})
