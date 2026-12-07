import { expect, type Page } from '@playwright/test'
import { readSeed } from '../seed'
import { CONSOLE, IDENTITY } from '../stack'
import { authenticatorFor, submitPassword, test as base } from '../test'
import { Operator, type CreatedUser, type ReadyUserOptions, type Tenant, type UserOptions } from './operator'

export { expect }
export { uniqueName, uniquePhone, type ApiUser, type CreatedUser, type Tenant } from './operator'

// The area lanes' test object (docs/qa/README.md "Harness"). Every fixture
// seeds through the management API and creates its own data, so specs run in
// any order and in parallel:
//
//   operator     worker-scoped seeding admin (acr=2), for API setup and checks
//   admin        a fresh super-admin with TOTP: a console sign-in reaches acr=2
//   lesserUser   a fresh user whose only role holds `user:read`
//   seedUser     makes a plain user (options: status, phone, metadata, roles)
//   otherTenant  a fresh second tenant with one user in it
//   knownBug     marks the case as failing on a filed ticket (summary ❌)

export interface QaFixtures {
  admin: CreatedUser
  lesserUser: CreatedUser
  seedUser: (opts?: UserOptions) => Promise<CreatedUser>
  readyUser: (opts?: ReadyUserOptions) => Promise<CreatedUser>
  otherTenant: { tenant: Tenant; user: { id: string; username: string; email: string } }
}

export const test = base.extend<QaFixtures, { operator: Operator }>({
  operator: [
    async ({}, use, workerInfo) => {
      const user = readSeed().qaOperators[workerInfo.parallelIndex]
      if (!user) throw new Error(`no QA operator for parallel slot ${workerInfo.parallelIndex}: raise QA_OPERATORS in global-setup.ts`)
      const operator = await Operator.create(user)
      await use(operator)
      await operator.dispose()
    },
    { scope: 'worker' },
  ],
  admin: async ({ operator }, use) => {
    await use(await operator.readyUser({ label: 'qa-admin', totp: true, roleIds: [await operator.superAdminRole()] }))
  },
  lesserUser: async ({ operator }, use) => {
    const role = await operator.role(['user:read'], 'qa-user-reader')
    await use(await operator.readyUser({ label: 'qa-reader', roleIds: [role.id] }))
  },
  seedUser: async ({ operator }, use) => {
    await use((opts) => operator.user(opts))
  },
  readyUser: async ({ operator }, use) => {
    await use((opts) => operator.readyUser(opts))
  },
  otherTenant: async ({ operator }, use) => {
    const tenant = await operator.tenant()
    await use({ tenant, user: await operator.userInTenant(tenant) })
  },
})

/**
 * Marks the running case as failing on a filed ticket: the test still runs,
 * passes the suite while the bug is there, and fails as soon as it is fixed so
 * the case and the ticket get updated (docs/qa/README.md "Known bugs").
 */
export function knownBug(ticket: string, summary: string): void {
  test.info().annotations.push({ type: 'ticket', description: `${ticket}: ${summary}` })
  test.fail(true, `${ticket}: ${summary}`)
}

/** Signs `user` in to the console through the hosted login, with TOTP when enrolled; lands on the dashboard. */
export async function signInToConsole(page: Page, user: CreatedUser): Promise<void> {
  await page.goto(`${CONSOLE}/`)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login\\?`))
  await submitPassword(page, user)
  if (user.totpSecret) {
    await page.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticatorFor(user).code())
    await page.getByRole('button', { name: 'Verify' }).click()
  }
  await expect(page).toHaveURL(`${CONSOLE}/dashboard`)
}

/**
 * The first toast whose text matches, for success and error notices. First,
 * so a duplicate toast does not trip strict mode before expectExactlyOneWrite
 * counts the duplicate write behind it.
 */
export function toast(page: Page, text: string | RegExp) {
  return page.locator('.Toastify__toast').filter({ hasText: text }).first()
}

/**
 * Calls the API from the page with the signed-in session's cookies and the CSRF
 * double-submit header the console sends, i.e. exactly what a crafted request
 * from that user's browser could do. For permission and isolation cases.
 */
export async function pageFetch(
  page: Page,
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE',
  url: string,
  body?: unknown,
): Promise<{ status: number; body: unknown }> {
  return page.evaluate(
    async ({ method, url, body }) => {
      const csrf = document.cookie.split('; ').find((c) => c.startsWith('__Host-csrf='))?.split('=')[1]
      const res = await fetch(url, {
        method,
        credentials: 'include',
        headers: { 'Content-Type': 'application/json', ...(csrf && { 'X-CSRF-Token': decodeURIComponent(csrf) }) },
        body: body === undefined ? undefined : JSON.stringify(body),
      })
      const text = await res.text()
      let parsed: unknown = text
      try {
        parsed = JSON.parse(text)
      } catch {
        // not JSON: keep the text
      }
      return { status: res.status, body: parsed }
    },
    { method, url, body },
  )
}
