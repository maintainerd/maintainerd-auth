import { createHash } from 'node:crypto'
import { test as base, expect, type Page } from '@playwright/test'
import { readSeed, type Seed, type SeedUser } from './seed'
import { clientIp } from './stack'
import { Authenticator } from './totp'

export { expect }

export const test = base.extend<{ seed: Seed }>({
  // Each test is its own client IP, as each user is in production; the
  // credential routes budget logins per IP (tests/e2e does the same).
  extraHTTPHeaders: async ({}, use, testInfo) => {
    const n = createHash('sha256').update(testInfo.testId).digest().readUInt32BE(0) & 0xffffff
    await use({ 'X-Forwarded-For': clientIp(n) })
  },
  seed: async ({}, use) => use(readSeed()),
  // A page may still be loading a list through a mocked route when its test ends:
  // that handler then fails on a disposed response, and must not fail the test.
  page: async ({ page }, use) => {
    await use(page)
    await page.unrouteAll({ behavior: 'ignoreErrors' })
  },
})

/** The user's authenticator app: a code for each prompt, never one reused. */
export function authenticatorFor(user: SeedUser): Authenticator {
  if (!user.totpSecret || user.totpLastStep === undefined) throw new Error(`${user.username} has no TOTP`)
  return new Authenticator(user.totpSecret, user.totpLastStep)
}

/** Fills and submits the hosted login's password form. */
export async function submitPassword(page: Page, user: SeedUser): Promise<void> {
  await page.getByLabel('Email or username').fill(user.username)
  await page.getByRole('textbox', { name: 'Password' }).fill(user.password)
  await page.getByRole('button', { name: 'Sign in' }).click()
}
