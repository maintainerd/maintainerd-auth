import { expect, test } from '../../lib/test'

// UIX-019 / UIX-011: a tenant an operator suspended cannot be signed in to.
// Regular tenants live on their own subdomain (shared.FrontendURL), which
// Chromium resolves to loopback for *.localhost.
test('a suspended tenant cannot be signed in to from the console', async ({ page, seed }) => {
  await page.goto(`https://${seed.suspendedTenant}.console.e2e.localhost:4000/`)
  await page.getByRole('button', { name: 'Sign in' }).click()

  await expect(page).toHaveURL(new RegExp(`${seed.suspendedTenant}\\.identity.e2e.localhost:4001/tenant-unavailable`))
  const alert = page.getByRole('alert')
  await expect(alert.getByRole('heading', { name: 'Sign-in is unavailable' })).toBeVisible()
  await expect(alert).toContainText('Suspended Co')
  await expect(page.getByLabel('Email or username')).toHaveCount(0)
})

test('the hosted login of a suspended tenant refuses to show the form', async ({ page, seed }) => {
  await page.goto(`https://${seed.suspendedTenant}.identity.e2e.localhost:4001/login`)

  await expect(page).toHaveURL(/\/tenant-unavailable/)
  await expect(page.getByRole('heading', { name: 'Sign-in is unavailable' })).toBeVisible()
  await expect(page.getByLabel('Email or username')).toHaveCount(0)
})
