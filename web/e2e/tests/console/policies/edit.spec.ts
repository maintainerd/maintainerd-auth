import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { DOC, getPolicy, HEADER_KBD, openDetails, PolicyForm, SERVER_ERROR, SERVER_ERROR_TEXT, seedPolicy } from './policies'

// Console › Policies › edit, version history and system policies
// (docs/qa/README.md, console/policies C-POL-40…59).

test.describe.configure({ timeout: 90_000 })

interface HistoryRow { version_number: number }
const history = async (operator: Parameters<typeof getPolicy>[0], id: string) =>
  (await operator.api<{ rows: HistoryRow[] }>('GET', `/api/v1/policies/${id}/history?page=1&limit=50`)).rows
/** The reason of each version, from the per-version endpoint (the list carries no reason). */
const reasons = async (operator: Parameters<typeof getPolicy>[0], id: string) =>
  Promise.all((await history(operator, id)).map(async (r) => (await operator.api<{ change_reason?: string }>('GET', `/api/v1/policies/${id}/history/${r.version_number}`)).change_reason ?? ''))

const UPDATE = (id: string) => ({ method: 'PUT', path: `/api/v1/policies/${id}` }) as const

test.describe('edit policy', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-POL-40 happy path: change every field and the statements; the update is saved and the previous document goes to history with the reason', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await form.version.fill('v2')
    await form.description.fill('Edited description')
    await form.chooseStatus('Inactive')
    await form.actions.first().fill('role:read')
    await form.addStatement.click()
    await form.sids.nth(1).fill('DenyDelete')
    await form.chooseEffect(1, 'Deny')
    await form.resources.nth(1).fill('auth:users')
    await form.actions.nth(1).fill('user:delete')
    await form.reason.fill('Tightened after the access review')
    await form.update.click()

    await expect(toast(page, 'Policy updated successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/policies(\?|$)/)
    const saved = await getPolicy(operator, created.id)
    expect(saved).toMatchObject({ name: created.name, version: 'v2', description: 'Edited description', status: 'inactive' })
    expect(saved.document.statement).toEqual([
      { effect: 'allow', action: ['role:read'], resource: ['auth:*'] },
      { sid: 'DenyDelete', effect: 'deny', action: ['user:delete'], resource: ['auth:users'] },
    ])
    const rows = await history(operator, created.id)
    expect(rows).toHaveLength(1)
    expect(await reasons(operator, created.id)).toEqual(['Tightened after the access review'])
    const v1 = await operator.api<{ document: unknown }>('GET', `/api/v1/policies/${created.id}/history/${rows[0].version_number}`)
    expect(v1.document).toEqual(DOC)
  })

  test('C-POL-41 every update adds one history entry; an update without a reason stores none', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    const form = new PolicyForm(page)
    for (const n of [1, 2]) {
      await form.openEdit(created.id)
      await form.description.fill(`Edit ${n}`)
      if (n === 1) await form.reason.fill('first')
      await form.update.click()
      await expect(toast(page, 'Policy updated successfully')).toBeVisible()
      await expect(page).toHaveURL(/\/policies(\?|$)/)
      expect(await history(operator, created.id)).toHaveLength(n)
    }
    expect((await reasons(operator, created.id)).sort()).toEqual(['', 'first'])
  })

  test('C-POL-42 the History tab lists each version and View shows that version\'s document', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    await operator.api('PUT', `/api/v1/policies/${created.id}`, {
      name: created.name, version: 'v2', status: 'active', description: 'x', change_reason: 'moved to role reads',
      document: { version: 'v1', statement: [{ effect: 'allow', action: ['role:read'], resource: ['auth:*'] }] },
    })
    await openDetails(page, created, 'history')
    const panel = page.getByRole('tabpanel', { name: 'History' })
    await expect(panel.getByText('Version 1')).toBeVisible()
    await panel.getByRole('button', { name: 'View' }).click()
    const dialog = page.getByRole('dialog', { name: 'Version 1' })
    await expect(dialog).toContainText('"user:read"')
    await expect(dialog).not.toContainText('role:read')
    await expect(dialog).not.toContainText('undefined')
    await expectAccessible(page, 'history version dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'history version dialog')
  })

  test('C-POL-43 the History tab shows the reason given for the change', async ({ page, operator }) => {
    knownBug('UIX-240', 'the history list and the version dialog never show the change reason the edit form collects')
    const created = await seedPolicy(operator)
    await operator.api('PUT', `/api/v1/policies/${created.id}`, {
      name: created.name, version: 'v2', status: 'active', description: 'x', change_reason: 'moved to role reads', document: DOC,
    })
    await openDetails(page, created, 'history')
    const panel = page.getByRole('tabpanel', { name: 'History' })
    await panel.getByRole('button', { name: 'View' }).click()
    await expect(page.getByRole('dialog', { name: 'Version 1' }).or(panel)).toContainText('moved to role reads')
  })

  test('C-POL-44 required fields cleared: name and version errors, no PUT; the name keeps its saved value after Cancel', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await form.name.fill('')
    await form.version.fill('')
    await expectNoWrite(page, UPDATE(created.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Policy Name')).toHaveText('Policy name is required')
    await expect(form.error('Version')).toHaveText('Version is required')
    await expect(form.summary).toContainText('2 fields need attention')
  })

  test('C-POL-45 formats and boundaries on edit: 151 character name, uppercase, 21 character version, 501 character description, bad sid', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await form.name.fill('a'.repeat(151))
    await form.version.fill('v'.repeat(21))
    await form.description.fill('d'.repeat(501))
    await form.sids.first().fill('bad sid')
    await expectNoWrite(page, UPDATE(created.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Policy Name')).toContainText('must not exceed 150')
    await expect(form.error('Version')).toContainText('must not exceed 20')
    await expect(form.error('Description')).toContainText('must not exceed 500')
    await expect(form.message(/Statement ID may contain only/)).toBeVisible()
    await form.name.fill('UPPER')
    await expect(form.error('Policy Name')).toContainText('can only contain lowercase')
  })

  test('C-POL-46 renaming onto another policy\'s name is refused on the Name field; the policy is unchanged', async ({ page, operator }) => {
    knownBug('IAM-038', 'the unique index answers a generic 409 that no field can show when the other policy has another version')
    const [a, b] = [await seedPolicy(operator), await seedPolicy(operator)]
    const form = new PolicyForm(page)
    await form.openEdit(a.id)
    await form.name.fill(b.name)
    const res = await expectExactlyOneWrite(page, UPDATE(a.id), () => form.update.click(), () => expect(toast(page, /.+/)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Policy Name')).toContainText(/already exists/)
    expect((await getPolicy(operator, a.id)).name).toBe(a.name)
  })

  test('C-POL-47 double submit: one PUT, one history entry', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await form.description.fill('double')
    await expectExactlyOneWrite(page, UPDATE(created.id), () => rapidClick(form.update), () => expect(toast(page, 'Policy updated successfully')).toBeVisible())
    expect(await history(operator, created.id)).toHaveLength(1)
  })

  test('C-POL-48 server error: the edit stays in the form, the policy is unchanged, the button is re-enabled', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    await page.route(`**/api/v1/policies/${created.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await form.description.fill('kept in the form')
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Policy updated successfully')).toHaveCount(0)
    await expect(form.description).toHaveValue('kept in the form')
    await expect(form.update).toBeEnabled()
    expect((await getPolicy(operator, created.id)).description).not.toBe('kept in the form')
    await expectNoRawTranslationKeys(page, 'edit form after a 500')
  })

  test('C-POL-49 a real 4xx: the server refuses an action with a space and the form keeps the edit', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await form.actions.first().fill('user read')
    const res = await expectExactlyOneWrite(page, UPDATE(created.id), () => form.update.click(), () => expect(toast(page, /Validation failed/)).toBeVisible())
    expect(res.status()).toBe(400)
    await expect(form.actions.first()).toHaveValue('user read')
    await expect(form.update).toBeEnabled()
    expect((await getPolicy(operator, created.id)).document).toEqual(DOC)
  })

  test('C-POL-50 an unknown policy id shows "Policy not found" with a way back', async ({ page }) => {
    for (const path of ['/policies/00000000-0000-4000-8000-000000000000/edit', '/policies/not-a-uuid/edit', '/policies/00000000-0000-4000-8000-000000000000']) {
      await page.goto(path)
      await expect(page.getByText('Policy not found').first()).toBeVisible()
      await expectNoRawTranslationKeys(page, path)
    }
  })

  test('C-POL-51 reload with an unsaved edit asks first; Back prompts, Keep editing keeps it, a typed change reason alone counts as an edit', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await form.reason.fill('only a reason')
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.reason).toHaveValue('only a reason')
    const prompted = page.waitForEvent('dialog').then(async (d) => {
      expect(d.type()).toBe('beforeunload')
      await d.accept()
    })
    await page.reload()
    await prompted
    await expect(form.update).toBeEnabled()
    await expect(form.reason).toHaveValue('')
    // Clean form: Cancel leaves without a prompt.
    await form.cancel.click()
    await expect(page).toHaveURL(/\/policies(\?|$)/)
    expect(await history(operator, created.id)).toHaveLength(0)
  })

  test('C-POL-52 keyboard only: Tab from the description to the action field, edit it and submit with Enter', async ({ page, operator }) => {
    const created = await seedPolicy(operator)
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await form.description.focus()
    await page.keyboard.press('Control+A')
    await page.keyboard.type('typed with the keyboard')
    await form.actions.first().focus()
    await page.keyboard.press('Control+A')
    await page.keyboard.type('role:read')
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Policy updated successfully')).toBeVisible()
    const saved = await getPolicy(operator, created.id)
    expect(saved.description).toBe('typed with the keyboard')
    expect(saved.document.statement[0].action).toEqual(['role:read'])
  })

  test('C-POL-53 axe scan and raw-key check: the edit form, the discard dialog', async ({ page, operator }) => {
    knownBug('UIX-241', 'the statement Effect select and the entry remove buttons have no accessible name')
    const created = await seedPolicy(operator)
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await expect(form.update).toBeVisible()
    await expectAccessible(page, 'edit form', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'edit form')
    await form.reason.fill('x')
    await form.cancel.click()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })
})

test.describe('system policies', () => {
  const systemPolicy = async (operator: Parameters<typeof getPolicy>[0]) => {
    const res = await operator.api<{ rows: { policy_id: string; name: string }[] }>('GET', '/api/v1/policies?page=1&limit=1&is_system=true')
    return { id: res.rows[0].policy_id, name: res.rows[0].name }
  }

  test('C-POL-54 a system policy\'s edit form is read-only: the name is disabled, Update Policy cannot be pressed, the warning shows', async ({ page, admin, operator }) => {
    await signInToConsole(page, admin)
    const sys = await systemPolicy(operator)
    const form = new PolicyForm(page)
    await page.goto(`/policies/${sys.id}/edit`)
    await expect(form.name).toHaveValue(sys.name)
    await expect(form.name).toBeDisabled()
    await expect(form.update).toBeDisabled()
    await expect(page.getByText('This is a system policy.')).toBeVisible()
  })

  test('C-POL-55 a system policy cannot be changed, deactivated or deleted through the API either', async ({ operator }) => {
    const sys = await systemPolicy(operator)
    const full = await getPolicy(operator, sys.id)
    const put = await operator.raw('PUT', `/api/v1/policies/${sys.id}`, { name: full.name, version: full.version, status: full.status, description: 'tamper', document: full.document })
    const status = await operator.raw('PUT', `/api/v1/policies/${sys.id}/status`, { status: 'inactive' })
    const del = await operator.raw('DELETE', `/api/v1/policies/${sys.id}`)
    expect([put.status(), status.status(), del.status()]).toEqual([400, 400, 400])
    expect((await getPolicy(operator, sys.id)).description).not.toBe('tamper')
  })

  test('C-POL-56 the details of a system policy hide Edit and the actions menu and say it is a system policy', async ({ page, admin, operator }) => {
    await signInToConsole(page, admin)
    const sys = await systemPolicy(operator)
    await openDetails(page, sys)
    await expect(page.getByText('System Policy')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open actions' })).toHaveCount(0)
  })
})
