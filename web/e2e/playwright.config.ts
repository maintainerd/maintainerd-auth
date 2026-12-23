import { defineConfig, devices, type ReporterDescription } from '@playwright/test'
import { CONSOLE, IDENTITY, IDENTITY_API, SETUP_TOKEN } from './lib/stack'

// `npm run qa:report` sets QA_REPORT_DIR (scripts/qa-report.mjs): the run
// then writes the committed report there (docs/qa/README.md "Reports") and
// retries once, so a case that passes only on retry is reported as flaky.
const QA_REPORT_DIR = process.env.QA_REPORT_DIR

const reporter: ReporterDescription[] = QA_REPORT_DIR
  ? [
      ['list'],
      ['html', { open: 'never', outputFolder: `${QA_REPORT_DIR}/html` }],
      ['./lib/qa/summary-reporter.ts', { outputDir: QA_REPORT_DIR }],
    ]
  : process.env.CI
    ? [['list'], ['html', { open: 'never' }]]
    : [['list']]

// One Playwright setup for both apps (UIX-019, UIX-118): one stack, one seed,
// a project per app. Chromium only.
export default defineConfig({
  testDir: './tests',
  globalSetup: './global-setup.ts',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: QA_REPORT_DIR ? 1 : 0,
  workers: process.env.CI ? 2 : undefined,
  reporter,
  use: {
    ...devices['Desktop Chrome'],
    // The TLS edge uses a throwaway self-signed certificate.
    ignoreHTTPSErrors: true,
    // The committed report keeps screenshots, not traces (a trace is megabytes).
    trace: QA_REPORT_DIR ? 'off' : 'retain-on-failure',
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
    // The test transport for email (lib/qa/mail.ts): a local SMTP sink.
    {
      command: 'node scripts/smtp-sink.mjs',
      port: 4025,
      reuseExistingServer: !process.env.CI,
      timeout: 15_000,
    },
  ],
})
