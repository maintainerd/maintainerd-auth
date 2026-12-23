import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { EMAIL, headerAction, idOf, openDetails, rowAction, SERVER_ERROR, SERVER_ERROR_TEXT, SMS, getTemplate, withTemplate, type Kind } from './templates'

// Console › Email and SMS templates › activate and deactivate
// (docs/qa/README.md, console/templates C-TPL-60…).

test.describe.configure({ timeout: 180_000 })

const patch = (kind: Kind, id: string) => ({ method: 'PATCH', path: `${kind.api}/${id}/status` }) as const
const base = (kind: Kind) => (kind.key === 'email' ? 60 : 80)
const idFor = (kind: Kind, n: number) => `C-TPL-${base(kind) + n}`
const noun = (kind: Kind) => (kind.key === 'email' ? 'email' : 'SMS')

for (const kind of [EMAIL, SMS]) {
  test.describe(`${kind.label} status`, () => {
    test.beforeEach(async ({ page, admin }) => {
      await signInToConsole(page, admin)
    })

    test(`${idFor(kind, 1)} A row menu: Deactivate explains the effect, confirms, saves; then the header Activate restores it`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        await rowAction(page, kind, original.name, 'Deactivate Template')
        const dialog = page.getByRole('dialog', { name: `Deactivate ${kind.label}` })
        await expect(dialog).toContainText(`It will no longer be used for ${noun(kind)} delivery.`)
        await dialog.getByRole('button', { name: /^Deactivate( Template)?$/ }).click()
        await expect(toast(page, kind.deactivated)).toBeVisible()
        await expect(dialog).toBeHidden()
        expect((await getTemplate(operator, kind, original.name)).status).toBe('inactive')
        await expect(page.getByRole('row').filter({ hasText: original.name })).toContainText('Inactive')

        await openDetails(page, kind, original.name, idOf(kind, original))
        await headerAction(page, 'Activate Template')
        const confirm = page.getByRole('dialog', { name: `Activate ${kind.label}` })
        await expect(confirm).toContainText(`It will be used for ${noun(kind)} delivery.`)
        await confirm.getByRole('button', { name: /^Activate( Template)?$/ }).click()
        await expect(toast(page, kind.activated)).toBeVisible()
        expect((await getTemplate(operator, kind, original.name)).status).toBe('active')
      })
    })

    test(`${idFor(kind, 2)} A the row menu offers only the valid transition for each status`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        await page.goto(`/branding?tab=${kind.tab}&search=${encodeURIComponent(original.name)}`)
        const row = page.getByRole('row').filter({ hasText: original.name })
        await row.getByRole('button', { name: 'Open menu' }).click()
        await expect(page.getByRole('menuitem', { name: 'Deactivate Template', exact: true })).toBeVisible()
        await expect(page.getByRole('menuitem', { name: 'Activate Template', exact: true })).toHaveCount(0)
        await page.keyboard.press('Escape')
        await operator.api('PATCH', `${kind.api}/${idOf(kind, original)}/status`, { status: 'inactive' })
        await page.reload()
        await row.getByRole('button', { name: 'Open menu' }).click()
        await expect(page.getByRole('menuitem', { name: 'Activate Template', exact: true })).toBeVisible()
        await expect(page.getByRole('menuitem', { name: 'Deactivate Template', exact: true })).toHaveCount(0)
      })
    })

    test(`${idFor(kind, 3)} F double click the Deactivate confirm sends exactly one PATCH`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        await rowAction(page, kind, original.name, 'Deactivate Template')
        const dialog = page.getByRole('dialog', { name: `Deactivate ${kind.label}` })
        await expectExactlyOneWrite(page, patch(kind, idOf(kind, original)), () => rapidClick(dialog.getByRole('button', { name: /^Deactivate( Template)?$/ })), () => expect(toast(page, kind.deactivated)).toBeVisible())
      })
    })

    test(`${idFor(kind, 4)} J Cancel and Escape on the confirm dialog send nothing`, async ({ page, operator }) => {
      const original = await getTemplate(operator, kind, kind.reader)
      await rowAction(page, kind, original.name, 'Deactivate Template')
      const dialog = page.getByRole('dialog', { name: `Deactivate ${kind.label}` })
      await expectNoWrite(page, patch(kind, idOf(kind, original)), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
      await rowAction(page, kind, original.name, 'Deactivate Template')
      await expectNoWrite(page, patch(kind, idOf(kind, original)), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
      expect((await getTemplate(operator, kind, original.name)).status).toBe(original.status)
    })

    test(`${idFor(kind, 5)} G a 500 on the status change: the error is shown, no success toast, the badge is unchanged`, async ({ page, operator }) => {
      const original = await getTemplate(operator, kind, kind.reader)
      await page.route(`**${kind.api}/${idOf(kind, original)}/status`, (route) => (route.request().method() === 'PATCH' ? route.fulfill(SERVER_ERROR) : route.fallback()))
      await rowAction(page, kind, original.name, 'Deactivate Template')
      await page.getByRole('dialog', { name: `Deactivate ${kind.label}` }).getByRole('button', { name: /^Deactivate( Template)?$/ }).click()
      await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
      await expect(toast(page, kind.deactivated)).toHaveCount(0)
      await expect(page.getByRole('row').filter({ hasText: original.name })).toContainText('Active')
      await expectNoRawTranslationKeys(page, `${kind.key} template status after a 500`)
    })

    test(`${idFor(kind, 6)} K keyboard only: row menu, Deactivate Template, Enter on the confirm`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        await page.goto(`/branding?tab=${kind.tab}&search=${encodeURIComponent(original.name)}`)
        const row = page.getByRole('row').filter({ hasText: original.name })
        await row.getByRole('button', { name: 'Open menu' }).focus()
        await page.keyboard.press('Enter')
        await page.getByRole('menuitem', { name: 'Deactivate Template', exact: true }).focus()
        await page.keyboard.press('Enter')
        const dialog = page.getByRole('dialog', { name: `Deactivate ${kind.label}` })
        await expect(dialog).toBeVisible()
        await dialog.getByRole('button', { name: /^Deactivate( Template)?$/ }).focus()
        await page.keyboard.press('Enter')
        await expect(toast(page, kind.deactivated)).toBeVisible()
        expect((await getTemplate(operator, kind, original.name)).status).toBe('inactive')
      })
    })

    test(`${idFor(kind, 7)} K and L axe and raw-key scan of the confirm dialog and the toast`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        await rowAction(page, kind, original.name, 'Deactivate Template')
        const dialog = page.getByRole('dialog', { name: `Deactivate ${kind.label}` })
        await expectAccessible(page, 'deactivate dialog', { include: '[role="dialog"]' })
        await expectNoRawTranslationKeys(page, 'deactivate dialog')
        await dialog.getByRole('button', { name: /^Deactivate( Template)?$/ }).click()
        await expect(toast(page, kind.deactivated)).toBeVisible()
        await expectNoRawTranslationKeys(page, 'status toast')
      })
    })

    test(`${idFor(kind, 8)} H the status API refuses an unknown status`, async ({ operator }) => {
      const original = await getTemplate(operator, kind, kind.reader)
      for (const status of ['bogus', '', 'ACTIVE ']) {
        expect((await operator.raw('PATCH', `${kind.api}/${idOf(kind, original)}/status`, { status })).status(), JSON.stringify(status)).toBe(400)
      }
      expect((await getTemplate(operator, kind, original.name)).status).toBe(original.status)
    })
  })
}
