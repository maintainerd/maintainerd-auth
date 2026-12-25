import { expect, test } from '@playwright/test'
import { api, CONSOLE, CONSOLE_API, IDENTITY, SETUP_TOKEN } from '../../lib/stack'
import { AdminStep, TenantStep } from '../console/setup/setup'

const ADMIN = { email: 'first.admin@e2e.test', password: 'First-Run-Pass-9!x' }

test('C-SET-92 first run on an empty instance: the wizard creates the tenant and the admin, who signs in to the dashboard; setup then refuses', async ({ page }) => {
  // Any page of a fresh instance leads to the wizard.
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Create your tenant' })).toBeVisible()
  const tenant = new TenantStep(page)
  await tenant.fill({ token: SETUP_TOKEN, name: 'first-run', displayName: 'First Run' })
  await tenant.submit.click()

  await expect(page.getByRole('heading', { name: 'Create admin account' })).toBeVisible()
  const admin = new AdminStep(page)
  await admin.fill({ email: ADMIN.email, password: ADMIN.password, confirm: ADMIN.password })
  await admin.submit.click()

  // The console's sign-in page, the hosted login, then the console as the new admin.
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL((url) => url.origin === IDENTITY)
  await page.getByRole('textbox', { name: /email|username/i }).fill(ADMIN.email)
  await page.getByLabel(/^Password/).fill(ADMIN.password)
  await page.getByRole('button', { name: /^(Sign in|Continue|Log in)/ }).click()

  // A new account completes its profile once.
  await page.getByRole('textbox', { name: /^First Name/ }).fill('Ada')
  await page.getByRole('textbox', { name: /^Last Name/ }).fill('Admin')
  await page.getByRole('combobox', { name: /^Gender/ }).click()
  await page.getByRole('option', { name: 'Female', exact: true }).click()
  await page.getByRole('button', { name: 'Create Profile' }).click()
  await expect(page).toHaveURL(`${CONSOLE}/dashboard`)
  await expect(page.getByRole('main').getByRole('heading').first()).toBeVisible()

  // Setup is closed: the pages lead away and the API refuses.
  await page.goto('/setup/tenant')
  await expect(page).not.toHaveURL(/\/setup/)
  const server = await api(CONSOLE_API)
  const headers = { 'X-Setup-Token': SETUP_TOKEN }
  const again = await server.post('/api/v1/setup/create_tenant', { headers, data: { name: 'second', display_name: 'Second' } })
  expect(again.ok(), await again.text()).toBe(false)
  const intruder = await server.post('/api/v1/setup/create_admin', { headers, data: { username: 'intruder', email: 'intruder@e2e.test', password: ADMIN.password } })
  expect(intruder.ok(), await intruder.text()).toBe(false)
  await server.dispose()
})
