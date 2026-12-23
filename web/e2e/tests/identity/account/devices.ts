import { expect, type Browser, type BrowserContext, type Page } from '@playwright/test'
import type { CreatedUser } from '../../../lib/qa/fixtures'
import { clientIp, IDENTITY } from '../../../lib/stack'
import { submitPassword } from '../../../lib/test'
import { Authenticator } from '../../../lib/totp'

// Helpers of the account lane's part 2 (trusted devices, linked identities,
// preferences, data and privacy). An area's helpers live in its folder.

// One authenticator per user for the whole test: a second sign-in must not
// type the step the first one spent (a replay is refused).
const authenticators = new Map<string, Authenticator>()
export function nextCode(user: CreatedUser): Promise<string> {
  let auth = authenticators.get(user.username)
  if (!auth) {
    auth = new Authenticator(user.totpSecret!, user.totpLastStep!)
    authenticators.set(user.username, auth)
  }
  return auth.code()
}

/** A browser of its own (a new device: no cookies shared), acting from its own client IP. */
export async function newDevice(browser: Browser, userAgent?: string): Promise<{ context: BrowserContext; page: Page }> {
  const context = await browser.newContext({
    ignoreHTTPSErrors: true,
    baseURL: IDENTITY,
    userAgent,
    extraHTTPHeaders: { 'X-Forwarded-For': clientIp() },
  })
  return { context, page: await context.newPage() }
}

/**
 * Signs `user` (TOTP enrolled) in and, when asked, ticks "Trust this device" on
 * the second-factor step. Returns whether the second factor was asked at all.
 */
export async function signInWithTotp(page: Page, user: CreatedUser, opts: { trust?: boolean } = {}): Promise<{ askedForCode: boolean }> {
  await page.goto(`${IDENTITY}/login`)
  await submitPassword(page, user)
  const code = page.getByRole('textbox', { name: 'Authenticator app code' })
  let state = 'waiting'
  await expect
    .poll(async () => {
      state = (await code.isVisible()) ? 'code' : page.url() === `${IDENTITY}/account/profile` ? 'in' : 'waiting'
      return state
    })
    .not.toBe('waiting')
  const asked = state === 'code'
  if (asked) {
    await code.fill(await nextCode(user))
    if (opts.trust) await page.getByRole('checkbox', { name: /Trust this device/ }).check()
    await page.getByRole('button', { name: 'Verify' }).click()
    await expect(page).toHaveURL(`${IDENTITY}/account/profile`)
  }
  return { askedForCode: asked }
}

export interface ApiDevice {
  uuid: string
  current?: boolean
  user_agent?: string
  trusted_until?: string
}

/** The signed-in page's own trusted devices, as the API lists them. */
export async function listDevices(page: Page): Promise<ApiDevice[]> {
  const res = await page.evaluate(async () => {
    const r = await fetch('/api/v1/me/devices', { credentials: 'include' })
    return { status: r.status, body: await r.json() }
  })
  expect(res.status).toBe(200)
  return res.body.data as ApiDevice[]
}
