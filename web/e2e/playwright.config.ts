import { defineConfig, devices } from '@playwright/test'
import { CONSOLE, IDENTITY, IDENTITY_API, SETUP_TOKEN } from './lib/stack'

// One Playwright setup for both apps (UIX-019, UIX-118): one stack, one seed,
// a project per app. Chromium only.
export default defineConfig({
  testDir: './tests',
  globalSetup: './global-setup.ts',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  workers: process.env.CI ? 2 : undefined,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    ...devices['Desktop Chrome'],
    // The TLS edge uses a throwaway self-signed certificate.
    ignoreHTTPSErrors: true,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [
    { name: 'console', testDir: './tests/console', use: { baseURL: CONSOLE } },
    { name: 'identity', testDir: './tests/identity', use: { baseURL: IDENTITY } },
  ],
  // The binary and its TLS edge; Postgres and Redis must already be up.
  // Build first with `npm run stack:build`.
  webServer: [
    {
      command: 'scripts/stack.sh run',
      url: 'http://localhost:8082/ready',
      env: { SETUP_BOOTSTRAP_TOKEN: SETUP_TOKEN },
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
      stdout: 'pipe',
    },
    {
      command: 'scripts/stack.sh tls',
      url: `${IDENTITY_API}/login`,
      ignoreHTTPSErrors: true,
      reuseExistingServer: !process.env.CI,
      timeout: 30_000,
    },
  ],
})
