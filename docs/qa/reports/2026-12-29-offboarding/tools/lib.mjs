// Hands-on test: a real browser for people, plain requests for what an app's server does.
import { createHash, createHmac, randomBytes } from 'node:crypto'
import { appendFileSync, mkdirSync, readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs'
import http from 'node:http'
import { createRequire } from 'node:module'
const { chromium, request, expect } = createRequire('/tmp/all/web/e2e/')('@playwright/test')
export { expect }
export const RUN = process.env.RUN ?? 'after'
const DIR = `/tmp/qa/hands/${RUN}`
mkdirSync(DIR, { recursive: true })
export const CON = 'https://console.e2e.localhost:4000', IDN = 'https://identity.e2e.localhost:4001', RP = 'https://rp.e2e.localhost:4002'
const MAIL = '/tmp/all/web/e2e/.stack/mail'
let ip = 0
export const api = (base) => request.newContext({ baseURL: base, ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': `203.0.113.${++ip}` } })
export async function call(ctx, method, url, body, token, headers = {}) {
  const r = await ctx.fetch(url, { method, data: body, headers: { ...headers, ...(token && { Authorization: `Bearer ${token}` }) } })
  const t = await r.text()
  if (!r.ok()) throw new Error(`${method} ${url} ${r.status()} ${t}`)
  return t ? JSON.parse(t).data : undefined
}
export async function form(url, body) {
  const c = await api('https://localhost:4001'); const r = await c.post(url, { form: body }); const t = await r.text(); await c.dispose()
  let j; try { j = JSON.parse(t) } catch { j = { raw: t } }
  return { s: r.status(), j: j.data ?? j }
}
let last = 0
export async function totp(secret) {
  let s = Math.max(Math.floor(Date.now() / 30000), last + 1)
  while (s > Math.floor(Date.now() / 30000) + 1) await new Promise((r) => setTimeout(r, 300))
  last = s
  let b = ''; for (const c of secret.replace(/=+$/, '')) b += 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')
  const y = []; for (let i = 0; i + 8 <= b.length; i += 8) y.push(parseInt(b.slice(i, i + 8), 2))
  const k = Buffer.alloc(8); k.writeBigUInt64BE(BigInt(s)); const m = createHmac('sha1', Buffer.from(y)).update(k).digest(); const o = m[19] & 15
  return String((m.readUInt32BE(o) & 0x7fffffff) % 1e6).padStart(6, '0')
}
const browser = await chromium.launch({ args: ['--ignore-certificate-errors'] })
export const problems = []
export async function person(name) {
  const x = await browser.newContext({ viewport: { width: 1280, height: 800 }, ignoreHTTPSErrors: true, timezoneId: 'Asia/Manila', extraHTTPHeaders: { 'X-Forwarded-For': `198.51.100.${++ip}` } })
  const p = await x.newPage(); p.setDefaultTimeout(12000)
  p.on('pageerror', (e) => problems.push(`${name}: page error ${e.message.slice(0, 200)}`))
  p.on('response', (r) => { if (r.status() >= 500) problems.push(`${name}: ${r.status()} ${r.url()}`) })
  p.shot = async (label) => { await p.waitForTimeout(500); await p.screenshot({ path: `${DIR}/${label}.png` }) }
  return p
}
export async function mail(to, since, re) {
  for (let i = 0; i < 60; i++) {
    for (const f of readdirSync(MAIL)) if (statSync(`${MAIL}/${f}`).mtimeMs >= since) {
      const m = JSON.parse(readFileSync(`${MAIL}/${f}`, 'utf8'))
      const raw = m.raw.replace(/=\r?\n/g, '').replace(/=3D/g, '=').replace(/&amp;/g, '&')
      if (m.to.join().includes(to) && (!re || re.test(raw))) return raw
    }
    await new Promise((r) => setTimeout(r, 250))
  }
  throw new Error(`no mail for ${to}`)
}
export function pkce() { const v = randomBytes(48).toString('base64url'); return { v, c: createHash('sha256').update(v).digest('base64url') } }
// where the apps are told that a session ended (OIDC back-channel logout)
export const told = []
export const receiver = http.createServer((q, s) => { let b = ''; q.on('data', (d) => (b += d)); q.on('end', () => { const t = new URLSearchParams(b).get('logout_token'); told.push(JSON.parse(Buffer.from(t.split('.')[1], 'base64url').toString())); s.end() }) }).listen(4777, '127.0.0.1')
let good = 0, bad = 0
writeFileSync(`${DIR}/results.jsonl`, '')
export async function C(id, title, steps, expected, fn, page) {
  let status = 'pass', actual
  try { actual = (await fn()) ?? 'As expected'; good++ } catch (e) { status = 'fail'; actual = String(e.message).replace(/\u001b\[[0-9;]*m/g, '').replace(/\s+/g, ' ').slice(0, 500); bad++ }
  if (page) await page.shot(id).catch(() => {})
  appendFileSync(`${DIR}/results.jsonl`, JSON.stringify({ id, area: 'Somebody leaves the company', title, steps, expected, status, actual }) + '\n')
  console.log(`${status === 'pass' ? 'PASS' : 'FAIL'} ${id} ${title}\n     ${actual}`)
}
export async function done() { console.log(`== ${RUN}: ${good} passed, ${bad} failed; page problems: ${problems.length ? problems.join(' | ') : 'none'}`); await browser.close(); receiver.close(); process.exit(0) }
export const toast = async (p, re) => { const t = p.locator('.Toastify__toast').filter({ hasText: re }).first(); await t.waitFor(); return (await t.innerText()).trim() }
export const text = async (p) => (await p.locator('body').innerText()).replace(/\s+/g, ' ')
