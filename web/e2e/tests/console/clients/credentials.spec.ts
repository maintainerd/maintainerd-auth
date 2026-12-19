import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { clientCredentialsStatus, HEADER_KBD, openDetails, seedClient, SERVER_ERROR, SERVER_ERROR_TEXT } from './clients'

// Console › Clients › the Credentials tab: rotate the secret, shown once
// (docs/qa/README.md, console/clients C-CLI-80…).

test.describe.configure({ timeout: 90_000 })

const rotate = (id: string) => ({ method: 'POST', path: `/api/v1/clients/${id}/rotate-secret` }) as const
const SECRET = /^[A-Za-z0-9_-]{43,}$/

test.describe('client credentials', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-80 a confidential client\'s tab shows its ids and the hashed-secret note, and offers Rotate Secret', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await openDetails(page, client, 'credentials')
    const panel = page.getByRole('tabpanel', { name: 'Credentials' })
    await expect(panel).toContainText('Confidential client')
    await expect(panel).toContainText(client.identifier)
    await expect(panel).toContainText(client.id)
    await expect(panel).toContainText('The client secret is hashed at rest and cannot be viewed.')
    await expect(panel.getByRole('button', { name: 'Rotate Secret' })).toBeVisible()
    await expect(panel.getByText(SECRET)).toHaveCount(0)
  })

  test('C-CLI-81 a public client has no secret to rotate', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await openDetails(page, client, 'credentials')
    const panel = page.getByRole('tabpanel', { name: 'Credentials' })
    await expect(panel).toContainText('Public client')
    await expect(panel.getByRole('button', { name: 'Rotate Secret' })).toHaveCount(0)
    const res = await operator.raw('POST', `/api/v1/clients/${client.id}/rotate-secret`, { grace_period_hours: 24 })
    expect(res.status()).toBeGreaterThanOrEqual(400)
  })

  test('C-CLI-82 rotate: the dialog warns, the new secret is shown once, the old one works for the grace period, the new one now', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await openDetails(page, client, 'credentials')
    await page.getByRole('button', { name: 'Rotate Secret' }).click()
    const dialog = page.getByRole('dialog', { name: 'Rotate Client Secret' })
    await expect(dialog).toContainText('The current secret remains valid for 24 hours, then expires.')
    await expect(dialog).toContainText('The new secret is shown only once.')
    const res = await expectExactlyOneWrite(
      page,
      rotate(client.id),
      () => rapidClick(dialog.getByRole('button', { name: 'Rotate Secret' })),
      () => expect(toast(page, 'Client secret rotated successfully')).toBeVisible(),
    )
    expect(res.status()).toBe(200)
    const panel = page.getByRole('tabpanel', { name: 'Credentials' })
    await expect(panel).toContainText('New Client Secret')
    await expect(panel).toContainText('Previous secret expires')
    const fresh = (await panel.getByText(SECRET).textContent())!
    expect(fresh).not.toBe(client.secret)
    expect(await clientCredentialsStatus(client, fresh)).toBe(200)
    expect(await clientCredentialsStatus(client, client.secret!), 'the previous secret inside its grace period').toBe(200)
    // Shown once: gone after a reload, and not in the client record.
    await page.reload()
    await expect(page.getByRole('tabpanel', { name: 'Credentials' }).getByText(SECRET)).toHaveCount(0)
    expect(JSON.stringify(await operator.api('GET', `/api/v1/clients/${client.id}`))).not.toContain(fresh)
  })

  test('C-CLI-83 the new secret can be copied to the clipboard', async ({ page, context, operator }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    const client = await seedClient(operator, { type: 'm2m' })
    await openDetails(page, client, 'credentials')
    await page.getByRole('button', { name: 'Rotate Secret' }).click()
    await page.getByRole('dialog', { name: 'Rotate Client Secret' }).getByRole('button', { name: 'Rotate Secret' }).click()
    const panel = page.getByRole('tabpanel', { name: 'Credentials' })
    const fresh = (await panel.getByText(SECRET).textContent())!
    await panel.getByRole('button', { name: 'Copy', exact: true }).click()
    await expect(toast(page, 'Client secret copied to clipboard')).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(fresh)
  })

  test('C-CLI-84 the client id and the UUID can be copied', async ({ page, context, operator }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    const client = await seedClient(operator, { type: 'spa' })
    await openDetails(page, client, 'credentials')
    const panel = page.getByRole('tabpanel', { name: 'Credentials' })
    await panel.getByRole('button', { name: /copy client id/i }).click()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(client.identifier)
    await panel.getByRole('button', { name: 'Copy client UUID' }).click()
    await expect(toast(page, 'Client UUID copied to clipboard')).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(client.id)
  })

  test('C-CLI-85 rotating again retires the earlier secrets: only the newest and the one before it are accepted', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const secrets = [client.secret!]
    for (let i = 0; i < 2; i++) {
      await openDetails(page, client, 'credentials')
      await page.getByRole('button', { name: 'Rotate Secret' }).click()
      await page.getByRole('dialog', { name: 'Rotate Client Secret' }).getByRole('button', { name: 'Rotate Secret' }).click()
      await expect(toast(page, 'Client secret rotated successfully')).toBeVisible()
      secrets.push((await page.getByRole('tabpanel', { name: 'Credentials' }).getByText(SECRET).textContent())!)
    }
    expect(await clientCredentialsStatus(client, secrets[2])).toBe(200)
    expect(await clientCredentialsStatus(client, secrets[1])).toBe(200)
    expect(await clientCredentialsStatus(client, secrets[0]), 'a secret two rotations old').toBeGreaterThanOrEqual(400)
  })

  test('C-CLI-86 grace period limits: 0 revokes the old secret at once; negative and more than 168 hours are refused', async ({ operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    const url = `/api/v1/clients/${client.id}/rotate-secret`
    expect((await operator.raw('POST', url, { grace_period_hours: -1 })).status()).toBe(400)
    expect((await operator.raw('POST', url, { grace_period_hours: 169 })).status()).toBe(400)
    expect((await operator.raw('POST', url, { grace_period_hours: 168 })).status()).toBe(200)
    const res = await operator.raw('POST', url, { grace_period_hours: 0 })
    expect(res.status()).toBe(200)
    const fresh = (await res.json()).data.client_secret as string
    expect(await clientCredentialsStatus(client, fresh)).toBe(200)
    expect(await clientCredentialsStatus(client, client.secret!)).toBeGreaterThanOrEqual(400)
  })

  test('C-CLI-87 Cancel and Escape on the rotate dialog send nothing and keep the secret', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await openDetails(page, client, 'credentials')
    const dialog = page.getByRole('dialog', { name: 'Rotate Client Secret' })
    await page.getByRole('button', { name: 'Rotate Secret' }).click()
    await expectNoWrite(page, rotate(client.id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await page.getByRole('button', { name: 'Rotate Secret' }).click()
    await expectNoWrite(page, rotate(client.id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    expect(await clientCredentialsStatus(client, client.secret!)).toBe(200)
  })

  test('C-CLI-88 server error on rotate: shown, no secret displayed, the old secret still works', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await page.route(`**/api/v1/clients/${client.id}/rotate-secret`, (route) => route.fulfill(SERVER_ERROR))
    await openDetails(page, client, 'credentials')
    await page.getByRole('button', { name: 'Rotate Secret' }).click()
    await page.getByRole('dialog', { name: 'Rotate Client Secret' }).getByRole('button', { name: 'Rotate Secret' }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Client secret rotated successfully')).toHaveCount(0)
    await expect(page.getByRole('tabpanel', { name: 'Credentials' }).getByText(SECRET)).toHaveCount(0)
    expect(await clientCredentialsStatus(client, client.secret!)).toBe(200)
  })

  test('C-CLI-89 a system client\'s secret cannot be rotated', async ({ page, operator }) => {
    const system = (await operator.api<{ rows: { client_id: string; name: string; display_name: string }[] }>('GET', '/api/v1/clients?page=1&limit=20&name=auth-console')).rows.find((c) => c.name === 'auth-console')!
    await openDetails(page, { id: system.client_id, displayName: system.display_name }, 'credentials')
    await expect(page.getByRole('button', { name: 'Rotate Secret' })).toHaveCount(0)
    expect((await operator.raw('POST', `/api/v1/clients/${system.client_id}/rotate-secret`, { grace_period_hours: 0 })).status()).toBeGreaterThanOrEqual(400)
  })

  test('C-CLI-90 keyboard only: open the dialog, confirm with Enter', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await openDetails(page, client, 'credentials')
    await page.getByRole('button', { name: 'Rotate Secret' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Rotate Client Secret' })
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: 'Rotate Secret' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Client secret rotated successfully')).toBeVisible()
    await expect(page.getByRole('tabpanel', { name: 'Credentials' }).getByText(SECRET)).toBeVisible()
  })

  test('C-CLI-91 axe scan and raw-key check: the tab, the rotate dialog and the revealed secret', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await openDetails(page, client, 'credentials')
    await expect(page.getByRole('tabpanel', { name: 'Credentials' })).toContainText('Confidential client')
    await expectAccessible(page, 'credentials tab', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'credentials tab')
    await page.getByRole('button', { name: 'Rotate Secret' }).click()
    await expectAccessible(page, 'rotate dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'rotate dialog')
    await page.getByRole('dialog', { name: 'Rotate Client Secret' }).getByRole('button', { name: 'Rotate Secret' }).click()
    await expect(page.getByRole('tabpanel', { name: 'Credentials' }).getByText(SECRET)).toBeVisible()
    await expectAccessible(page, 'credentials tab with the new secret', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'credentials tab with the new secret')
  })
})
