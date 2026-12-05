import { request, type APIRequestContext } from '@playwright/test'

// Browser origins of the stack scripts/stack.sh boots (TLS edge in front of the
// all-in-one binary). Chromium resolves *.localhost itself; Node may not, so
// API calls from the runner go to the same ports on plain localhost.
export const CONSOLE = 'https://console.e2e.localhost:4000'
export const IDENTITY = 'https://identity.e2e.localhost:4001'
export const CONSOLE_API = 'https://localhost:4000'
export const IDENTITY_API = 'https://localhost:4001'
// Per-run value shared by playwright.config.ts (which passes it to the binary)
// and the setup calls below. Not a secret: the stack is throwaway.
export const SETUP_TOKEN = process.env.SETUP_BOOTSTRAP_TOKEN ?? 'playwright-e2e-setup-token'

// An admin-created user's initial password, and the one it changes to.
export const PASSWORD = 'E2e-Strong-Passw0rd!-x9'
export const NEXT_PASSWORD = 'E2e-Changed-Passw0rd!-k4'

interface Envelope<T> {
  success: boolean
  data: T
  error?: unknown
}

let ipSeq = 0
/** A distinct client IP for X-Forwarded-For: each caller gets its own per-IP login budget. */
export function clientIp(n = ++ipSeq): string {
  return `10.${(n >> 16) & 255}.${(n >> 8) & 255}.${n & 255}`
}

/** An API client acting from its own client IP. */
export async function api(baseURL: string): Promise<APIRequestContext> {
  return request.newContext({ baseURL, ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': clientIp() } })
}

/** Sends a request and returns `data`, failing loudly with the body otherwise. */
export async function call<T>(
  ctx: APIRequestContext,
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE',
  url: string,
  opts: { token?: string; body?: unknown; headers?: Record<string, string> } = {},
): Promise<T> {
  const headers: Record<string, string> = { ...opts.headers }
  if (opts.token) headers.Authorization = `Bearer ${opts.token}`
  const res = await ctx.fetch(url, { method, headers, data: opts.body })
  const text = await res.text()
  if (!res.ok()) throw new Error(`${method} ${url} -> ${res.status()}: ${text}`)
  return text ? (JSON.parse(text) as Envelope<T>).data : (undefined as T)
}

interface LoginResult {
  access_token?: string
  mfa_required?: boolean
  mfa_challenge_token?: string
  require_password_change?: boolean
  password_change_params?: Record<string, string>
}

/** POST /login with body delivery (no cookies), as tests/e2e's admin() does. */
export function login(ctx: APIRequestContext, clientId: string, username: string, password: string) {
  return call<LoginResult>(ctx, 'POST', `/api/v1/login?client_id=${encodeURIComponent(clientId)}`, {
    body: { username, password },
  })
}
