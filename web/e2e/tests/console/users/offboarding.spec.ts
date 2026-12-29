import type { Page } from '@playwright/test'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { api, IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { signInToIdentity } from '../../identity/account/account'
import { createClient, issueTokens, post, token } from '../../identity/protocol/protocol'
import { headerAction, openDetails, typeConfirmName } from './users'

// Console › Users › somebody leaves the company (docs/qa/README.md C-USR-39 and
// C-USR-49, OAU-052): closing the account in the console closes every token the
// person has in an app, also one of a device, which has no browser session.

const DEVICE = 'urn:ietf:params:oauth:grant-type:device_code'
const EXCHANGE = 'urn:ietf:params:oauth:grant-type:token-exchange'
const ACCESS_TOKEN = 'urn:ietf:params:oauth:token-type:access_token'

test.describe('somebody leaves the company', () => {
  test.describe.configure({ timeout: 90_000 })

  const closings: [string, string, (page: Page) => Promise<void>][] = [
    [
      'C-USR-39',
      'suspend',
      async (page) => {
        await headerAction(page, 'Suspend User')
        await page.getByRole('dialog', { name: 'Suspend User' }).getByRole('button', { name: 'Suspend' }).click()
        await expect(toast(page, 'User status updated to Suspended')).toBeVisible()
      },
    ],
    [
      'C-USR-49',
      'delete',
      async (page) => {
        await headerAction(page, 'Delete User')
        const dialog = page.getByRole('dialog', { name: 'Delete User' })
        await typeConfirmName(dialog)
        await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
        await expect(toast(page, 'User deleted successfully')).toBeVisible()
      },
    ],
  ]

  for (const [id, action, close] of closings) {
    test(`${id} ${action}: tokens of the browser and of a device stop, and cannot be renewed or traded`, async ({ page, browser, admin, operator, readyUser }) => {
      const ctx = await api(IDENTITY_API)
      const client = await createClient(operator, { grants: ['authorization_code', 'refresh_token', DEVICE, EXCHANGE] })
      const user = await readyUser({ label: 'qa-leaver' })
      const inBrowser = (await issueTokens(ctx, user, client, 'openid offline_access')).tokens.body

      // The person approves a device in their own browser.
      const theirs = await browser.newContext({ ignoreHTTPSErrors: true })
      const phone = await theirs.newPage()
      await signInToIdentity(phone, user)
      const device = (await post(ctx, '/api/v1/oauth/device_authorization', { scope: 'openid offline_access' }, { basic: client })).body
      await phone.goto(`${IDENTITY}/device`)
      await phone.getByRole('textbox', { name: 'User code' }).fill(device.user_code)
      await phone.getByRole('button', { name: 'Continue' }).click()
      await phone.getByRole('button', { name: 'Approve' }).click()
      await expect(phone.getByRole('heading', { name: 'Device approved' })).toBeVisible()
      const onDevice = (await token(ctx, { grant_type: DEVICE, device_code: device.device_code }, { basic: client })).body
      expect(onDevice.access_token, JSON.stringify(onDevice)).toBeTruthy()

      const active = async (value: string) => (await post(ctx, '/api/v1/oauth/introspect', { token: value }, { basic: client })).body.active
      const all = { browser: inBrowser, device: onDevice }
      for (const [name, tokens] of Object.entries(all)) expect(await active(tokens.access_token), `${name}, before`).toBe(true)

      await signInToConsole(page, admin)
      await openDetails(page, user)
      await close(page)

      for (const [name, tokens] of Object.entries(all)) {
        expect(await active(tokens.access_token), `${name}, after`).toBe(false)
        const renewed = await token(ctx, { grant_type: 'refresh_token', refresh_token: tokens.refresh_token }, { basic: client })
        expect(renewed.body.error, `renew ${name}`).toBe('invalid_grant')
        const traded = await token(ctx, { grant_type: EXCHANGE, subject_token: tokens.access_token, subject_token_type: ACCESS_TOKEN }, { basic: client })
        expect(traded.body.error, `trade ${name}`).toBe('invalid_grant')
      }
      await phone.goto(`${IDENTITY}/account/profile`)
      await expect(phone.getByLabel('Email or username')).toBeVisible()
      await theirs.close()
      await ctx.dispose()
    })
  }
})
