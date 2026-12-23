import { randomInt } from 'node:crypto'
import { expect, request, type APIRequestContext, type Locator, type Page } from '@playwright/test'
import type { CreatedUser } from '../../../lib/qa/fixtures'
import { readSeed } from '../../../lib/seed'
import { clientIp, IDENTITY_API } from '../../../lib/stack'

// Helpers of the identity Sessions lane (docs/qa/README.md, I-SES): extra
// sign-ins made through the API (body delivery), each from its own client IP so
// the page's rows can be told apart by the address they show.

export interface ApiSignIn {
  ctx: APIRequestContext
  ip: string
  token: string
  refreshToken?: string
  sid: string
}

export interface SessionRow {
  session_id: string
  ip_address?: string
  user_agent?: string
}

/** Signs `user` in through POST /login from a fresh client IP: one more session. */
export async function apiSignIn(user: CreatedUser): Promise<ApiSignIn> {
  const ip = clientIp(randomInt(1, 0xffffff))
  const ctx = await request.newContext({ baseURL: IDENTITY_API, ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': ip } })
  const res = await ctx.post(`/api/v1/login?client_id=${readSeed().identityClientId}`, { data: { username: user.username, password: user.password } })
  expect(res.ok(), await res.text()).toBe(true)
  const { data } = (await res.json()) as { data: { access_token: string; refresh_token?: string } }
  const sid = (JSON.parse(Buffer.from(data.access_token.split('.')[1], 'base64url').toString()) as { sid: string }).sid
  return { ctx, ip, token: data.access_token, refreshToken: data.refresh_token, sid }
}

/** The status of an authenticated call made with `signIn`'s bearer token. */
export async function statusOf(signIn: ApiSignIn, method: 'GET' | 'DELETE', path: string, token = signIn.token): Promise<number> {
  return (await signIn.ctx.fetch(path, { method, headers: { Authorization: `Bearer ${token}` } })).status()
}

export async function sessionsOf(signIn: ApiSignIn): Promise<SessionRow[]> {
  const res = await signIn.ctx.get('/api/v1/account/sessions', { headers: { Authorization: `Bearer ${signIn.token}` } })
  expect(res.status()).toBe(200)
  return ((await res.json()) as { data: SessionRow[] }).data
}

/** Spends a refresh token the way the SPA does; returns the HTTP status. */
export async function refreshStatus(signIn: ApiSignIn): Promise<number> {
  const res = await signIn.ctx.post('/api/v1/refresh-token', {
    data: { refresh_token: signIn.refreshToken },
    headers: { 'X-Session-ID': signIn.sid },
  })
  return res.status()
}

/** The row of the sign-in that came from `ip`. */
export function rowFor(page: Page, ip: string): Locator {
  // The rows are plain cards: the nearest ancestor of the address that holds a button is the row.
  return page.getByText(ip, { exact: true }).locator('xpath=ancestor::div[.//button][1]')
}

export async function openSessions(page: Page): Promise<void> {
  await page.goto('/account/sessions')
  await expect(page.getByRole('button', { name: 'Sign out everywhere' })).toBeVisible()
}
