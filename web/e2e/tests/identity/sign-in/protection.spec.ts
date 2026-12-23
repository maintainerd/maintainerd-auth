import { randomInt } from 'node:crypto'
import { clientIp, IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { apiFromRandomIp } from '../../../lib/qa/operator'
import { RP } from '../../../lib/seed'
import { expectIdentityAccessible as expectAccessible, loginUrlFor, rpClient } from '../../../lib/qa/hosted'
import { expect, knownBug, pageFetch, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import type { Page } from '@playwright/test'
import { LoginForm } from './sign-in'

// Identity › Sign-in flows › what protects the form: lockout, the credential
// rate limit, account enumeration and open redirects (I-LGN-30…45).

const WRONG = 'a-wrong-password-9'

test.describe('lockout', () => {
  /** Five wrong passwords answer "invalid" (the configured threshold); the next try meets the lock. */
  async function lockOut(page: Page, form: LoginForm, username: string): Promise<void> {
    await form.open()
    for (let attempt = 1; attempt <= 5; attempt++) {
      await form.fill(username, WRONG)
      await form.submit.click()
      await expect(form.alert).toHaveText(/invalid credentials/)
    }
    await form.fill(username, WRONG)
    await form.submit.click()
    await expect(form.alert).toContainText(/too many attempts/i)
    await expect(page.getByRole('status')).toContainText(/try again in [\d,]+ seconds?/)
  }

  test('I-LGN-30 A: five wrong passwords lock the account; the right one is refused while locked', async ({ page, readyUser, operator, seed }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    await lockOut(page, form, user.username)
    await expect(form.submit).toBeDisabled()
    await expect(page).toHaveURL(/\/login/)
    await expectNoRawTranslationKeys(page, '/login locked')
    await expectAccessible(page, '/login locked')
    // The right password from another network is refused as well: the lock is on the account, and the status is untouched.
    const owner = await (await apiFromRandomIp(IDENTITY_API)).post(`/api/v1/login?client_id=${seed.identityClientId}`, {
      data: { username: user.username, password: user.password },
    })
    expect(owner.status()).toBe(429)
    expect((await operator.getUser(user.id)).status).toBe('active')
  })

  test('I-LGN-34 A: a locked sign-in offers the way out: reset the password or use a backup code', async ({ page, readyUser }) => {
    knownBug('AUN-025', 'the lockout answer carries no account_locked code, so the page shows the throttle text and never the reset / backup-code links')
    const user = await readyUser()
    const form = new LoginForm(page)
    await lockOut(page, form, user.username)
    await expect(form.alert.getByRole('link', { name: 'Reset your password' })).toBeVisible()
    await expect(form.alert.getByRole('link', { name: 'use a backup code' })).toBeVisible()
  })

  test('I-LGN-31 A: an admin unlock lets the right password in again', async ({ page, readyUser, operator }) => {
    knownBug('AUN-026', 'POST /users/{id}/unlock answers success but the account stays locked (it clears the username and email keys, not the account key or the limiter lock)')
    const user = await readyUser()
    const form = new LoginForm(page)
    await lockOut(page, form, user.username)
    await operator.api('POST', `/api/v1/users/${user.id}/unlock`, {})
    // The user comes back from another network: this one has spent its credential budget on the failures above.
    await page.context().setExtraHTTPHeaders({ 'X-Forwarded-For': clientIp(randomInt(1, 0xffffff)) })
    await form.open()
    await form.signIn(user)
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  })

  test('I-LGN-32 H: the lockout is the account\'s, not the browser\'s: another IP is refused too', async ({ readyUser, seed }) => {
    const user = await readyUser()
    const client = seed.identityClientId
    const url = `/api/v1/login?client_id=${client}`
    const attacker = await apiFromRandomIp(IDENTITY_API)
    for (let attempt = 1; attempt <= 5; attempt++) {
      expect((await attacker.post(url, { data: { username: user.username, password: WRONG } })).status()).toBe(401)
    }
    const owner = await apiFromRandomIp(IDENTITY_API) // another client IP
    const refused = await owner.post(url, { data: { username: user.username, password: user.password } })
    expect(refused.status()).toBe(429)
    expect(await refused.text()).toContain('locked')
    expect(Number(refused.headers()['retry-after'])).toBeGreaterThan(0)
  })

  test('I-LGN-33 A: a name that does not exist is counted and locked like a real one, step for step', async ({ readyUser, seed }) => {
    const user = await readyUser()
    const url = `/api/v1/login?client_id=${seed.identityClientId}`
    const walk = async (username: string) => {
      const ctx = await apiFromRandomIp(IDENTITY_API)
      const steps: string[] = []
      for (let attempt = 1; attempt <= 6; attempt++) {
        const res = await ctx.post(url, { data: { username, password: WRONG } })
        steps.push(`${res.status()} ${(await res.text()).trim()}`)
      }
      return steps
    }
    const real = await walk(user.username)
    const fake = await walk(`no-such-${user.username}`)
    // 401 five times, then the lockout: the same for both, so a probe cannot tell the two apart.
    expect(fake).toEqual(real)
    expect(real[5]).toMatch(/^429 .*locked/)
  })
})

test.describe('rate limit', () => {
  test('I-LGN-40 G: past the credential limit the form shows a throttle message, not a raw error', async ({ page, seed }) => {
    const form = new LoginForm(page)
    await form.open()
    // The page's own boot calls count too, so go on until the server answers 429 (it must within the 10-a-minute budget).
    const statuses: number[] = []
    while (!statuses.includes(429) && statuses.length < 12) {
      const res = await pageFetch(page, 'POST', `/api/v1/login?client_id=${seed.identityClientId}`, { username: 'nobody-here', password: WRONG })
      statuses.push(res.status)
    }
    expect(statuses[statuses.length - 1], `statuses ${statuses}`).toBe(429)
    expect(statuses.filter((s) => s === 401).length).toBeLessThanOrEqual(10)
    await form.fill('nobody-here', WRONG)
    await form.submit.click()
    await expect(form.alert).toBeVisible()
    await expect(form.alert).not.toContainText(/^\s*\{/)
    await expect(page.getByRole('status')).toContainText(/try again in [\d,]+ seconds?/)
    await expect(form.submit).toBeDisabled()
    await expect(page).toHaveURL(/\/login/)
    await expectNoRawTranslationKeys(page, '/login throttled')
    await expectAccessible(page, '/login throttled')
  })

  test('I-LGN-41 A: the throttle is per IP: another IP signs in at the same moment', async ({ readyUser, seed }) => {
    const user = await readyUser()
    const url = `/api/v1/login?client_id=${seed.identityClientId}`
    const noisy = await apiFromRandomIp(IDENTITY_API)
    for (let i = 1; i <= 11; i++) await noisy.post(url, { data: { username: 'nobody-here', password: WRONG } })
    expect((await noisy.post(url, { data: { username: 'nobody-here', password: WRONG } })).status()).toBe(429)
    const calm = await apiFromRandomIp(IDENTITY_API)
    expect((await calm.post(url, { data: { username: user.username, password: user.password } })).status()).toBe(200)
  })
})

test.describe('account enumeration', () => {
  test('I-LGN-50 A: sign-in answers a stranger and a wrong password alike, in the same time class', async ({ readyUser, seed }) => {
    const user = await readyUser()
    const url = `/api/v1/login?client_id=${seed.identityClientId}`
    const timed = async (username: string) => {
      const ctx = await apiFromRandomIp(IDENTITY_API)
      const started = Date.now()
      const res = await ctx.post(url, { data: { username, password: WRONG } })
      return { ms: Date.now() - started, answer: `${res.status()} ${await res.text()}` }
    }
    const known: number[] = []
    const unknown: number[] = []
    const answers = new Set<string>()
    for (let i = 0; i < 4; i++) {
      const a = await timed(user.username)
      const b = await timed(`nobody-${i}-${user.username}`)
      known.push(a.ms)
      unknown.push(b.ms)
      answers.add(a.answer)
      answers.add(b.answer)
    }
    expect([...answers], 'one answer for both').toHaveLength(1)
    const median = (xs: number[]) => [...xs].sort((x, y) => x - y)[Math.floor(xs.length / 2)]
    expect(Math.abs(median(known) - median(unknown)), `known ${known} vs unknown ${unknown} ms`).toBeLessThan(120)
  })

  test('I-LGN-51 A: a suspended account answers a wrong password like a stranger; only the right password learns the state', async ({ seedUser, operator, seed }) => {
    const user = await seedUser({ label: 'qa-susp', status: 'active' })
    await operator.api('PATCH', `/api/v1/users/${user.id}/status`, { status: 'suspended' })
    const url = `/api/v1/login?client_id=${seed.identityClientId}`
    const wrong = await (await apiFromRandomIp(IDENTITY_API)).post(url, { data: { username: user.username, password: WRONG } })
    const stranger = await (await apiFromRandomIp(IDENTITY_API)).post(url, { data: { username: `nobody-${user.username}`, password: WRONG } })
    expect(wrong.status()).toBe(stranger.status())
    expect(await wrong.text()).toBe(await stranger.text())
  })
})

test.describe('open redirects', () => {
  const TARGETS = [
    '//evil.example/steal',
    'https://evil.example/steal',
    '///evil.example/steal',
    '/\\evil.example/steal',
    'javascript:alert(document.domain)',
    'https://identity.e2e.localhost:4001.evil.example/steal',
  ]

  test('I-LGN-60 A: a return_to that points off-site is ignored after sign-in', async ({ page, readyUser }) => {
    const user = await readyUser()
    const form = new LoginForm(page)
    for (const target of TARGETS) {
      await page.context().clearCookies()
      await form.open(`?return_to=${encodeURIComponent(target)}`)
      await form.signIn(user)
      await expect(page, `return_to=${target}`).toHaveURL(`${IDENTITY}/account/profile`)
    }
  })

  test('I-LGN-61 A: an authorize request with an unregistered redirect_uri never redirects there', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-redir' })
    const offsite = 'https://evil.example/cb'
    const authorize = new URLSearchParams({ response_type: 'code', client_id: client, redirect_uri: offsite, scope: 'openid', state: 's' })
    // Signed out first, then signed in: neither the login detour nor the authorize endpoint may send the browser off-site.
    await page.goto(`${IDENTITY}/oauth/authorize?${authorize}`)
    await expect.poll(() => new URL(page.url()).origin).toBe(IDENTITY)
    const form = new LoginForm(page)
    await form.open(`?client_id=${client}&return_to=${encodeURIComponent(`/oauth/authorize?${authorize}`)}`)
    await form.signIn(user)
    await expect(page.getByRole('alert').or(page.getByRole('heading', { name: /error|invalid|not/i })).first()).toBeVisible()
    expect(new URL(page.url()).origin).toBe(IDENTITY)
  })

  test('I-LGN-62 A: a registered redirect_uri is followed, with the state the relying party sent', async ({ page, readyUser, operator }) => {
    const user = await readyUser()
    const client = await rpClient(operator, { label: 'qa-redir-ok' })
    await page.goto(loginUrlFor(client))
    await new LoginForm(page).signIn(user)
    await expect(page).toHaveURL(new RegExp(`^${RP}/cb\\?`))
    expect(new URL(page.url()).searchParams.get('state')).toBe('s')
  })
})
