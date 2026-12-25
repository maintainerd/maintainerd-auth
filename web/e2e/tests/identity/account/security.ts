import { randomBytes } from 'node:crypto'
import { expect, type Page } from '@playwright/test'
import { readSeed } from '../../../lib/seed'
import { api, IDENTITY_API, login } from '../../../lib/stack'

// Page helpers for the identity security pages (/account/security…) and the
// phone page, owned by the account QA lane.

/** The inline error under the field whose textbox is named `field`. */
export function fieldError(page: Page, field: string) {
  return page.getByRole('group').filter({ has: page.getByRole('textbox', { name: field, exact: true }) }).getByRole('alert')
}

export async function openSecurity(page: Page, sub: 'email' | 'username' | 'password'): Promise<void> {
  await page.goto(`/account/security/${sub}`)
  await expect(page.getByRole('button', { name: 'Cancel' })).toBeVisible()
}

/** A password every policy rule accepts: `chars` random characters (base64url, so letters, digits, - and _). */
export function strongPassword(chars = 20): string {
  return randomBytes(Math.ceil((chars * 3) / 4)).toString('base64url').slice(0, chars)
}

/** Resolves when `username`/`password` sign in at the hosted login's API; rejects otherwise. */
export async function canSignIn(username: string, password: string): Promise<boolean> {
  const ctx = await api(IDENTITY_API)
  try {
    await login(ctx, readSeed().identityClientId, username, password)
    return true
  } catch {
    return false
  } finally {
    await ctx.dispose()
  }
}

/** The tenant's published password policy. */
export async function passwordPolicy(): Promise<{ min_length: number; max_length: number }> {
  const ctx = await api(IDENTITY_API)
  try {
    const res = await ctx.get('/api/v1/tenant?domain=identity.e2e.localhost')
    return (await res.json()).data.password_config
  } finally {
    await ctx.dispose()
  }
}
