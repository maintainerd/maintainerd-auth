#!/usr/bin/env node
// `npm run qa:report [-- <playwright args>]`: runs the suite and writes the
// committed QA report to docs/qa/reports/<date>/ (docs/qa/README.md "Reports"):
// the Playwright HTML report in html/ (kept out of git), plus summary.json and summary.md.
// QA_REPORT_DATE=YYYY-MM-DD overrides the folder date (default: today, UTC).
// Example: npm run qa:report -- tests/console/users
import { spawnSync } from 'node:child_process'
import { rmSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const date = process.env.QA_REPORT_DATE ?? new Date().toISOString().slice(0, 10)
if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) {
  console.error(`QA_REPORT_DATE must be YYYY-MM-DD, got ${date}`)
  process.exit(2)
}
const dir = fileURLToPath(new URL(`../../../docs/qa/reports/${date}`, import.meta.url))
// One run per folder: a stale html/ would mix two runs' data.
rmSync(`${dir}/html`, { recursive: true, force: true })

const run = spawnSync('npx', ['playwright', 'test', ...process.argv.slice(2)], {
  stdio: 'inherit',
  env: { ...process.env, QA_REPORT_DIR: dir },
})
console.log(`\nQA report: ${dir}/summary.md`)
process.exit(run.status ?? 1)
