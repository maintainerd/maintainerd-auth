import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { listDevices, newDevice, signInWithTotp } from './devices'

// Identity › Account › trusted devices (docs/qa/README.md, I-ACC-60…71).
// Devices are created the way a person creates them: the "Trust this device"
// box on the second-factor step of the sign-in.

const PHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1'
const DEVICE = /\/api\/v1\/me\/devices\/[0-9a-f-]+$/

test.describe('trusted devices', () => {
  // Seeding, one or two TOTP sign-ins and the page: more than the 30 s default.
  test.describe.configure({ timeout: 90_000 })

  test('I-ACC-60 A: the list shows each trusted device, this one badged; the API matches', async ({ page, browser, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev', totp: true })
    await signInWithTotp(page, user, { trust: true })
    const other = await newDevice(browser, PHONE)
    await signInWithTotp(other.page, user, { trust: true })

    await page.goto('/account/devices')
    const rows = page.getByRole('listitem').filter({ hasText: /Trusted / })
    await expect(rows).toHaveCount(2)
    await expect(rows.filter({ hasText: 'This device' })).toHaveCount(1)
    await expect(rows.first()).toContainText(/Last used/)
    await expect(rows.first()).toContainText(/Expires/)
    const api = await listDevices(page)
    expect(api).toHaveLength(2)
    expect(api.filter((d) => d.current)).toHaveLength(1)
    await other.context.close()
  })

  test('I-ACC-61 A: the empty state when nothing is trusted', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev0', totp: true })
    await signInWithTotp(page, user)
    await page.goto('/account/devices')
    await expect(page.getByText('No trusted devices')).toBeVisible()
    expect(await listDevices(page)).toEqual([])
  })

  test('I-ACC-62 A: revoking a device asks first, removes it, and the next sign-in asks for the second factor', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-devr', totp: true })
    await signInWithTotp(page, user, { trust: true })
    await page.goto('/account/devices')
    await page.getByRole('button', { name: 'Revoke' }).click()
    // Cancel keeps it.
    await expectNoWrite(page, { method: 'DELETE', path: DEVICE }, () => page.getByRole('button', { name: 'Cancel' }).click(), () => expect(page.getByRole('button', { name: 'Revoke' })).toBeVisible())
    expect(await listDevices(page)).toHaveLength(1)

    await page.getByRole('button', { name: 'Revoke' }).click()
    await page.getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(toast(page, 'Device trust revoked')).toBeVisible()
    await expect(page.getByText('No trusted devices')).toBeVisible()
    expect(await listDevices(page)).toEqual([])

    // The trust is gone: a new sign-in in the same browser is asked for the code.
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    expect((await signInWithTotp(page, user)).askedForCode).toBe(true)
  })

  test('I-ACC-63 A: a trusted device skips the second factor until it is revoked', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-devs', totp: true })
    await signInWithTotp(page, user, { trust: true })
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    expect((await signInWithTotp(page, user)).askedForCode).toBe(false)
  })

  test('I-ACC-65 F: a double click on "Confirm revoke" sends one DELETE', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-devf', totp: true })
    await signInWithTotp(page, user, { trust: true })
    await page.goto('/account/devices')
    await page.getByRole('button', { name: 'Revoke' }).click()
    await expectExactlyOneWrite(
      page,
      { method: 'DELETE', path: DEVICE },
      () => rapidClick(page.getByRole('button', { name: 'Confirm revoke' })),
      () => expect(page.getByText('No trusted devices')).toBeVisible(),
    )
    expect(await listDevices(page)).toEqual([])
  })

  test('I-ACC-66 G: a 500 on revoke shows the message, keeps the device and claims no success', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-devg', totp: true })
    await signInWithTotp(page, user, { trust: true })
    await page.goto('/account/devices')
    await page.route(DEVICE, (route) => route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Internal error' }) }))
    await page.getByRole('button', { name: 'Revoke' }).click()
    await page.getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(toast(page, /Could not revoke device|Internal error/)).toBeVisible()
    await expect(toast(page, 'Device trust revoked')).toHaveCount(0)
    await expect(page.getByText('This device')).toBeVisible()
    expect(await listDevices(page)).toHaveLength(1)
    await expectNoRawTranslationKeys(page, 'devices after a failed revoke')
  })

  test('I-ACC-67 G: a real 404 (the device is already gone) is reported, not claimed as success', async ({ page, browser, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev4', totp: true })
    await signInWithTotp(page, user, { trust: true })
    const other = await newDevice(browser, PHONE)
    await signInWithTotp(other.page, user, { trust: true })
    await page.goto('/account/devices')
    await expect(page.getByRole('listitem').filter({ hasText: 'Trusted ' })).toHaveCount(2)
    const mine = (await listDevices(page)).find((d) => !d.current)!
    // The other session revokes it first; this page still lists it.
    expect((await pageFetch(other.page, 'DELETE', `/api/v1/me/devices/${mine.uuid}`)).status).toBe(200)
    await page.getByRole('listitem').filter({ hasNotText: 'This device' }).filter({ hasText: 'Trusted ' }).getByRole('button', { name: 'Revoke' }).click()
    await page.getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(toast(page, /not found|Could not revoke device/i)).toBeVisible()
    await expect(toast(page, 'Device trust revoked')).toHaveCount(0)
    await other.context.close()
  })

  test('I-ACC-68 H: signed out, the page sends to sign-in and the API answers 401', async ({ page, request }) => {
    await page.goto('/account/devices')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
    const res = await request.get(`${IDENTITY_API}/api/v1/me/devices`)
    expect(res.status()).toBe(401)
    // A write is refused by the CSRF check before authentication is looked at.
    expect([401, 403]).toContain((await request.delete(`${IDENTITY_API}/api/v1/me/devices/00000000-0000-0000-0000-000000000000`)).status())
  })

  test('I-ACC-69 I: another user cannot revoke or see this user\'s device', async ({ page, browser, readyUser }) => {
    const owner = await readyUser({ label: 'qa-devo', totp: true })
    await signInWithTotp(page, owner, { trust: true })
    const device = (await listDevices(page))[0]

    const intruder = await readyUser({ label: 'qa-devi', totp: true })
    const other = await newDevice(browser)
    await signInWithTotp(other.page, intruder)
    expect(await listDevices(other.page)).toEqual([])
    const res = await pageFetch(other.page, 'DELETE', `/api/v1/me/devices/${device.uuid}`)
    expect(res.status).toBe(404)
    expect(await listDevices(page)).toHaveLength(1)
    await other.context.close()
  })

  test('I-ACC-70 J: a reload keeps the list; Back after a revoke writes nothing', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-devj', totp: true })
    await signInWithTotp(page, user, { trust: true })
    await page.goto('/account/devices')
    await expect(page.getByText('This device')).toBeVisible()
    await page.getByRole('button', { name: 'Revoke' }).click()
    // Mid-confirmation reload: the confirmation is gone, nothing was written.
    await expectNoWrite(page, { method: 'DELETE', path: DEVICE }, () => page.reload(), () => expect(page.getByText('This device')).toBeVisible())
    await expect(page.getByRole('button', { name: 'Confirm revoke' })).toBeHidden()
    await page.getByRole('button', { name: 'Revoke' }).click()
    await page.getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(page.getByText('No trusted devices')).toBeVisible()
    await expectNoWrite(page, { method: 'DELETE', path: DEVICE }, () => page.goBack(), () => expect(page).not.toHaveURL(/\/account\/devices$/))
  })

  test('I-ACC-71 K: revoke from the keyboard; axe on the list and on the confirmation', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-devk', totp: true })
    await signInWithTotp(page, user, { trust: true })
    await page.goto('/account/devices')
    await expect(page.getByText('This device')).toBeVisible()
    // The "This device" badge fails contrast (UIX-316, case I-ACC-73); the rest of the list is scanned.
    await expectAccessible(page, 'trusted devices list', { exclude: ['span.rounded-full'] })
    const revoke = page.getByRole('button', { name: 'Revoke' })
    await revoke.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('button', { name: 'Confirm revoke' })).toBeVisible()
    await expectAccessible(page, 'trusted devices confirmation', { exclude: ['span.rounded-full'] })
    await page.getByRole('button', { name: 'Confirm revoke' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Device trust revoked')).toBeVisible()
    await expectAccessible(page, 'trusted devices empty')
  })

  test('I-ACC-72 L: no raw translation key on the list, the confirmation, the toast or the empty state', async ({ page, readyUser }) => {
    const user = await readyUser({ label: 'qa-devl', totp: true })
    await signInWithTotp(page, user, { trust: true })
    await page.goto('/account/devices')
    await expect(page.getByText('This device')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'trusted devices list')
    await page.getByRole('button', { name: 'Revoke' }).click()
    await expectNoRawTranslationKeys(page, 'trusted devices confirmation')
    await page.getByRole('button', { name: 'Confirm revoke' }).click()
    await expect(toast(page, 'Device trust revoked')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'trusted devices toast')
    await expect(page.getByText('No trusted devices')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'trusted devices empty')
  })

  test('I-ACC-73 K: the "This device" badge meets the contrast minimum', async ({ page, readyUser }) => {
    knownBug('UIX-316', 'the "This device" badge (text-primary on bg-primary/10) fails the AA contrast minimum')
    const user = await readyUser({ label: 'qa-devc', totp: true })
    await signInWithTotp(page, user, { trust: true })
    await page.goto('/account/devices')
    await expect(page.getByText('This device')).toBeVisible()
    await expectAccessible(page, 'trusted devices list with the badge')
  })
})
