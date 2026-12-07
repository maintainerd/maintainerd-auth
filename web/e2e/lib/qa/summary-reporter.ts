import { mkdirSync, readdirSync, writeFileSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { FullConfig, FullResult, Reporter, TestCase, TestResult } from '@playwright/test/reporter'

// Writes the committed QA report (docs/qa/README.md "Reports"): summary.json
// (one record per case) and summary.md (pass, fail, known-bug and flaky counts
// per area, with the tickets). The Playwright HTML report sits next to them.
//
// The area is the folder under tests/<app>/: tests/console/users/create.spec.ts
// is console/users. Specs directly under tests/<app>/ count as <app>/other.

type Outcome = 'pass' | 'fail' | 'known-bug' | 'fixed?' | 'flaky' | 'skipped'

interface CaseRecord {
  area: string
  id: string
  title: string
  file: string
  outcome: Outcome
  durationMs: number
  tickets: string[]
  error?: string
}

const CASE_ID = /^([A-Z]+(?:-[A-Z]+)*-\d+)\b/
// Terminal colour codes in Playwright's error messages.
// eslint-disable-next-line no-control-regex
const ANSI = /\u001b\[[0-9;]*m/g
/** Text safe inside a markdown table cell: backslashes first, then pipes, no line breaks. */
export function tableCell(text: string): string {
  return text.replace(/\\/g, '\\\\').replace(/\|/g, '\\|').replace(/\r?\n/g, ' ')
}

const BACKLOG = fileURLToPath(new URL('../../../../docs/planning/backlog', import.meta.url))

/** The backlog file of ticket `id` (e.g. UIX-212), searched in the area folders. */
function ticketFile(id: string): string | undefined {
  for (const area of readdirSync(BACKLOG, { withFileTypes: true })) {
    if (!area.isDirectory()) continue
    const file = readdirSync(join(BACKLOG, area.name)).find((f) => f.startsWith(`${id}-`) && f.endsWith('.md'))
    if (file) return join(BACKLOG, area.name, file)
  }
  return undefined
}

export default class SummaryReporter implements Reporter {
  private readonly outputDir: string
  private testsDir = ''
  private readonly cases = new Map<string, CaseRecord>()

  constructor(options: { outputDir?: string } = {}) {
    if (!options.outputDir) throw new Error('summary-reporter needs outputDir')
    this.outputDir = options.outputDir
  }

  onBegin(config: FullConfig): void {
    this.testsDir = config.rootDir
  }

  onTestEnd(test: TestCase, result: TestResult): void {
    const file = relative(this.testsDir, test.location.file).split(sep).join('/')
    const parts = file.split('/')
    const area = parts.length > 2 ? `${parts[0]}/${parts[1]}` : `${parts[0]}/other`
    const outcome = this.outcome(test, result)
    const title = test.titlePath().slice(3).join(' › ')
    this.cases.set(test.id, {
      area,
      id: CASE_ID.exec(test.title)?.[1] ?? '',
      title,
      file,
      outcome,
      durationMs: result.duration,
      tickets: test.annotations.filter((a) => a.type === 'ticket' && a.description).map((a) => a.description!),
      ...(outcome === 'fail' || outcome === 'fixed?'
        ? { error: (result.error?.message ?? '').replace(ANSI, '').split('\n').slice(0, 6).join('\n') }
        : {}),
    })
  }

  private outcome(test: TestCase, result: TestResult): Outcome {
    if (result.status === 'skipped') return 'skipped'
    const o = test.outcome()
    if (o === 'flaky') return 'flaky'
    if (test.expectedStatus === 'failed') return o === 'expected' ? 'known-bug' : 'fixed?'
    return o === 'expected' ? 'pass' : 'fail'
  }

  onEnd(result: FullResult): void {
    const cases = [...this.cases.values()].sort((a, b) => a.area.localeCompare(b.area) || a.id.localeCompare(b.id, 'en', { numeric: true }))
    const areas = [...new Set(cases.map((c) => c.area))]
    const count = (list: CaseRecord[], o: Outcome) => list.filter((c) => c.outcome === o).length
    const date = new Date().toISOString()

    mkdirSync(this.outputDir, { recursive: true })
    writeFileSync(
      join(this.outputDir, 'summary.json'),
      JSON.stringify({ generatedAt: date, status: result.status, totals: this.totals(cases), areas: Object.fromEntries(areas.map((a) => [a, this.totals(cases.filter((c) => c.area === a))])), cases }, null, 2) + '\n',
    )

    const idLink = (id: string) => {
      const file = ticketFile(id) ?? join(BACKLOG, 'README.md')
      return `[${id}](${relative(this.outputDir, file).split(sep).join('/')})`
    }
    const link = (ticket: string) => {
      const id = ticket.split(':')[0]
      return `${idLink(id)} — ${ticket.slice(id.length + 1).trim()}`
    }
    const md: string[] = [
      `# QA report`,
      '',
      `Generated ${date} by \`npm run qa:report\` (web/e2e). Run status: **${result.status}**.`,
      '',
      'Outcomes: ✅ pass, ❌ known bug (fails on a filed ticket, `knownBug()`), 💥 unexpected failure, ⚠️ flaky (passed on retry), ❓ a known-bug case that now passes (update the ticket), ⏭️ skipped.',
      '',
      '| Area | Cases | ✅ Pass | ❌ Known bug | 💥 Fail | ⚠️ Flaky | ❓ Fixed? | ⏭️ Skipped |',
      '|---|---|---|---|---|---|---|---|',
      ...areas.map((a) => {
        const list = cases.filter((c) => c.area === a)
        return `| ${a} | ${list.length} | ${count(list, 'pass')} | ${count(list, 'known-bug')} | ${count(list, 'fail')} | ${count(list, 'flaky')} | ${count(list, 'fixed?')} | ${count(list, 'skipped')} |`
      }),
      `| **Total** | ${cases.length} | ${count(cases, 'pass')} | ${count(cases, 'known-bug')} | ${count(cases, 'fail')} | ${count(cases, 'flaky')} | ${count(cases, 'fixed?')} | ${count(cases, 'skipped')} |`,
      '',
    ]
    // One line per ticket id (two cases may describe the same ticket differently).
    const tickets = [...new Map(cases.flatMap((c) => c.tickets).map((t) => [t.split(':')[0], t])).values()].sort()
    md.push('## Tickets filed from these cases', '')
    md.push(...(tickets.length ? tickets.map((t) => `- ${link(t)}`) : ['None.']), '')
    const icon: Record<Outcome, string> = { pass: '✅', 'known-bug': '❌', fail: '💥', flaky: '⚠️', 'fixed?': '❓', skipped: '⏭️' }
    for (const a of areas) {
      md.push(`## ${a}`, '', '| Case | Title | Outcome | Ticket |', '|---|---|---|---|')
      for (const c of cases.filter((x) => x.area === a)) {
        const title = tableCell(c.title.replace(CASE_ID, '').trim())
        md.push(`| ${c.id || '—'} | ${title} | ${icon[c.outcome]} | ${c.tickets.map((t) => idLink(t.split(':')[0])).join(', ')} |`)
      }
      md.push('')
    }
    const failures = cases.filter((c) => c.error)
    if (failures.length) {
      md.push('## Unexpected results', '')
      for (const c of failures) md.push(`### ${c.id || c.title}`, '', '```', c.error ?? '', '```', '')
    }
    md.push('The Playwright HTML report for this run is [`html/index.html`](html/index.html) (open it with `npx playwright show-report <dir>/html`).', '')
    writeFileSync(join(this.outputDir, 'summary.md'), md.join('\n'))
  }

  private totals(list: CaseRecord[]) {
    const t: Record<string, number> = { cases: list.length }
    for (const c of list) t[c.outcome] = (t[c.outcome] ?? 0) + 1
    return t
  }

  printsToStdio(): boolean {
    return false
  }
}
