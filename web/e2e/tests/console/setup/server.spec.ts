import { expect, test, uniqueName } from '../../../lib/qa/fixtures'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { CONSOLE_API } from '../../../lib/stack'
import { SETUP_TOKEN, WRONG_TOKEN } from './setup'

// Console › Setup › the server side of first-run setup, on a stack whose setup
// is complete (docs/qa/README.md, console/setup C-SET-40…). The server
// validates a setup request's DTO before it looks at the setup state, so every
// rule can still be checked with a crafted request; a request that passes the
// rules must be answered "setup is complete and locked" and create nothing.

test.describe.configure({ timeout: 60_000 })

const ENDPOINTS = ['create_tenant', 'create_admin', 'complete', 'register-control-service'] as const

// The setup writes are rate limited per client IP (a credential-style budget), so every
// request comes from an address of its own.
async function request(method: 'GET' | 'POST', path: string, opts: { headers?: Record<string, string>; data?: unknown } = {}) {
  const ctx = await apiFromRandomIp(CONSOLE_API)
  try {
    const res = await ctx.fetch(path, { method, ...opts })
    const text = await res.text()
    return { status: () => res.status(), text: async () => text }
  } finally {
    await ctx.dispose()
  }
}

function send(endpoint: string, body: unknown, token: string | null = SETUP_TOKEN) {
  return request('POST', `/api/v1/setup/${endpoint}`, { headers: token === null ? {} : { 'X-Setup-Token': token }, data: body })
}

const validTenant = (name = uniqueName('qa-setup')) => ({ name, display_name: 'QA setup probe' })
const validAdmin = (n = uniqueName('qa-setup')) => ({ username: n, fullname: 'QA', email: `${n}@e2e.test`, password: 'Abcdef1!xyz' })

test.describe('after setup', () => {
  test('C-SET-40 a valid request to every setup write is refused 409 "setup is complete and locked" and creates nothing', async ({ operator }) => {
    const tenant = validTenant()
    const admin = validAdmin()
    const answers = [
      await send('create_tenant', tenant),
      await send('create_admin', admin),
      await send('register-control-service', { name: uniqueName('qa-control'), display_name: 'QA control probe' }),
    ]
    expect(answers.map((a) => a.status())).toEqual([409, 409, 409])
    for (const a of answers) expect(await a.text()).toContain('setup is complete and locked')
    const found = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/tenants?page=1&limit=10&name=${tenant.name}`)
    expect(found.rows).toHaveLength(0)
    expect(await operator.findUsers(admin.username)).toHaveLength(0)
  })

  test('C-SET-41 a missing or wrong setup token is refused 401 on every setup write, before any other check', async () => {
    for (const endpoint of ENDPOINTS) {
      for (const token of [null, '', WRONG_TOKEN, SETUP_TOKEN.toUpperCase(), `x${SETUP_TOKEN}`]) {
        const res = await send(endpoint, endpoint === 'create_tenant' ? validTenant() : {}, token)
        expect(res.status(), `${endpoint} with token ${JSON.stringify(token)}`).toBe(401)
        expect(await res.text()).toContain('setup token')
      }
    }
  })

  test('C-SET-42 the status is public and tells a visitor only where setup stands; it never repeats the token', async () => {
    const res = await request('GET', '/api/v1/setup/status')
    expect(res.status()).toBe(200)
    const text = await res.text()
    const { data } = JSON.parse(text) as { data: Record<string, unknown> }
    expect(data).toMatchObject({ is_tenant_setup: true, is_admin_setup: true, is_setup_complete: true, setup_token_required: true })
    expect(text).not.toContain(SETUP_TOKEN)
  })

  test('C-SET-43 the wizard\'s pages in the browser: a set-up instance sends the visitor to the sign-in page and shows no form', async ({ page }) => {
    for (const path of ['/setup/tenant', '/setup/admin']) {
      await page.goto(path)
      await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
      await expect(page.getByRole('heading', { name: /Create your tenant|Create admin account/ })).toHaveCount(0)
      await expect(page.getByLabel(/^Setup token/)).toHaveCount(0)
    }
  })
})

test.describe('the server\'s rules for the setup requests (crafted)', () => {
  test('C-SET-44 create_tenant: names under 3 or over 63 characters, capitals, underscores, hyphen edges, spaces, unicode and reserved names are refused 400', async () => {
    const bad = ['', 'ab', 'a'.repeat(64), 'Acme', 'acme_corp', '-acme', 'acme-', 'ac me', 'acmé', 'admin', 'system', 'console', 'control-api', 'www']
    for (const name of bad) {
      const res = await send('create_tenant', { name, display_name: 'Valid Name' })
      expect(res.status(), `name ${JSON.stringify(name.slice(0, 20))}`).toBe(400)
    }
  })

  test('C-SET-45 create_tenant: display names of 1 and 101 characters and a description over 200 are refused 400', async () => {
    for (const body of [
      { ...validTenant(), display_name: '' },
      { ...validTenant(), display_name: 'a' },
      { ...validTenant(), display_name: 'a'.repeat(101) },
      { ...validTenant(), description: 'd'.repeat(201) },
    ]) {
      expect((await send('create_tenant', body)).status(), JSON.stringify(body).slice(0, 80)).toBe(400)
    }
  })

  test('C-SET-46 create_tenant: values on the allowed side of every limit pass validation and meet the lock (409, not 400)', async () => {
    for (const body of [
      { name: 'abc', display_name: 'ab' },
      { name: `a${'b'.repeat(61)}c`, display_name: 'a'.repeat(100), description: 'd'.repeat(200) },
      { name: 'a-b', display_name: 'é'.repeat(50) },
    ]) {
      expect((await send('create_tenant', body)).status(), JSON.stringify(body).slice(0, 60)).toBe(409)
    }
  })

  test('C-SET-47 create_admin: a username with "@", under 3 or over 50 characters, or with spaces, a malformed or over-long email, and weak or over-long passwords are refused 400', async () => {
    const ok = validAdmin()
    const bad: Record<string, unknown>[] = [
      { ...ok, username: 'a@b.test' },
      { ...ok, username: 'ab' },
      { ...ok, username: 'a'.repeat(51) },
      { ...ok, username: 'has space' },
      { ...ok, email: 'not-an-email' },
      { ...ok, email: `${'a'.repeat(101 - '@e.test'.length)}@e.test` },
      { ...ok, email: '' },
      { ...ok, password: 'Abcde1!' },
      { ...ok, password: `Ab1!${'a'.repeat(97)}` },
      { ...ok, password: '' },
    ]
    for (const body of bad) {
      expect((await send('create_admin', body)).status(), JSON.stringify({ ...body, password: '…' }).slice(0, 90)).toBe(400)
    }
  })

  test('C-SET-48 create_admin: values on the allowed side of every limit pass validation and meet the lock (409, not 400)', async () => {
    const n = uniqueName('qa-set')
    for (const body of [
      { username: 'abc', fullname: 'A', email: 'a@b.co', password: 'Abcdef1!' },
      { username: `${n}.x_y-z`, fullname: 'A', email: `${n}@e2e.test`, password: `Ab1!${'a'.repeat(96)}` },
      { username: 'a'.repeat(50), fullname: 'A', email: `${'a'.repeat(100 - '@e.test'.length)}@e.test`, password: 'Abcdef1!' },
    ]) {
      expect((await send('create_admin', body)).status(), JSON.stringify({ ...body, password: '…' }).slice(0, 70)).toBe(409)
    }
  })

  test('C-SET-49 register-control-service: a missing name or display name is refused 400', async () => {
    for (const body of [{}, { name: 'only-name' }, { display_name: 'only display' }]) {
      expect((await send('register-control-service', body)).status(), JSON.stringify(body)).toBe(400)
    }
  })

  test('C-SET-50 setup writes are POST-only JSON: other methods and a non-JSON body are refused, nothing changes', async () => {
    for (const endpoint of ENDPOINTS) {
      const get = await request('GET', `/api/v1/setup/${endpoint}`, { headers: { 'X-Setup-Token': SETUP_TOKEN } })
      expect(get.status(), `GET ${endpoint}`).toBeGreaterThanOrEqual(400)
    }
    const text = await request('POST', '/api/v1/setup/create_tenant', { headers: { 'X-Setup-Token': SETUP_TOKEN, 'Content-Type': 'text/plain' }, data: 'name=x' })
    expect(text.status()).toBeGreaterThanOrEqual(400)
    expect(text.status()).toBeLessThan(500)
  })
})
