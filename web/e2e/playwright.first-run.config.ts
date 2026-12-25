import { defineConfig, devices } from '@playwright/test'
import { CONSOLE, IDENTITY_API, SETUP_TOKEN } from './lib/stack'

// The first-run wizard end to end (C-SET-92). It needs an instance nobody has
// set up, which global-setup.ts of the main suite makes impossible, so it runs
// on its own: the same stack on its own empty database and Redis database.
//
//   createdb maintainerd_first_run
//   npx playwright test --config playwright.first-run.config.ts
export default defineConfig({
  testDir: './tests/first-run',
  outputDir: './test-results/first-run',
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never', outputFolder: 'playwright-report/first-run' }]] : [['list']],
  use: {
    ...devices['Desktop Chrome'],
    baseURL: CONSOLE,
    ignoreHTTPSErrors: true,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  webServer: [
    {
      command: 'scripts/stack.sh run',
      url: 'http://localhost:8082/ready',
      env: {
        SETUP_BOOTSTRAP_TOKEN: SETUP_TOKEN,
        DB_NAME: 'maintainerd_first_run',
        REDIS_ADDR: `redis://${process.env.REDIS_ADDR ?? '127.0.0.1:6379'}/1`,
      },
      timeout: 120_000,
      stdout: 'pipe',
    },
    {
      command: 'scripts/stack.sh tls',
      url: `${IDENTITY_API}/login`,
      ignoreHTTPSErrors: true,
      timeout: 30_000,
    },
  ],
})
