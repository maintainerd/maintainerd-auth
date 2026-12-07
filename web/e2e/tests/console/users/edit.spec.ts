import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast, uniqueName, uniquePhone } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { KNOWN_FORM_A11Y, openDetails, UserForm } from './users'

// Console › Users › edit (docs/qa/README.md, console/users C-USR-20…29).

const update = (id: string) => ({ method: 'PUT', path: `/api/v1/users/${id}` }) as const

test.describe('edit user', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-USR-20 happy path: from the details page, saved, back on the details page', async ({ page, operator, seedUser }) => {
    const user = await seedUser({ metadata: { department: 'qa' } })
    await openDetails(page, user)
    await page.getByRole('button', { name: 'Edit', exact: true }).click()
    const form = new UserForm(page)
    await expect(form.username).toHaveValue(user.username)
    await expect(page.getByRole('textbox', { name: 'Metadata key' })).toHaveValue('department')
    const email = `${uniqueName('qa-edited')}@e2e.test`
    await form.fill({ email })
    await form.chooseStatus('Inactive')
    await form.addMetadata('team', 'blue')
    await form.update.click()

    await expect(toast(page, 'User updated successfully')).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`/users/${user.id}$`))
    await expect(page.getByText(email)).toBeVisible()
    expect(await operator.getUser(user.id)).toMatchObject({ email, status: 'inactive', metadata: { department: 'qa', team: 'blue' } })
  })

  test('C-USR-21 edit has no password field; required fields emptied: errors, no request', async ({ page, seedUser }) => {
    const user = await seedUser()
    const form = new UserForm(page)
    await form.openEdit(user.id)
    await expect(form.password).toHaveCount(0)
    await form.fill({ username: '', email: '' })
    await expectNoWrite(page, update(user.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Username')).toHaveText('Username is required')
    await expect(form.error('Email')).toHaveText('Email is required')
  })

  test('C-USR-22 invalid formats and boundaries: 51-character username, bad email', async ({ page, seedUser }) => {
    const user = await seedUser()
    const form = new UserForm(page)
    await form.openEdit(user.id)
    await form.fill({ username: 'u'.repeat(51), email: 'two@@signs.test' })
    await expectNoWrite(page, update(user.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Username')).toHaveText('Username must not exceed 50 characters')
    await expect(form.error('Email')).toHaveText('Invalid email address')
  })

  test('C-USR-23 renaming onto another user\'s username or email is refused on the field', async ({ page, operator, seedUser }) => {
    const [taken, user] = [await seedUser(), await seedUser()]
    const form = new UserForm(page)
    await form.openEdit(user.id)
    await form.fill({ username: taken.username })
    const res = await expectExactlyOneWrite(page, update(user.id), () => form.update.click(), () => expect(form.error('Username')).toBeVisible())
    expect(res.status()).toBe(409)
    await form.fill({ username: user.username, email: taken.email })
    // Enter, not a click: the first refusal's toast can sit over the button.
    await form.email.press('Enter')
    await expect(form.error('Email')).toBeVisible()
    expect(await operator.getUser(user.id)).toMatchObject({ username: user.username, email: user.email })
  })

  test('C-USR-24 double submit: one PUT', async ({ page, seedUser }) => {
    const user = await seedUser()
    const form = new UserForm(page)
    await form.openEdit(user.id)
    await form.chooseStatus('Suspended')
    await expectExactlyOneWrite(page, update(user.id), () => rapidClick(form.update), () => expect(toast(page, 'User updated successfully')).toBeVisible())
  })

  test('C-USR-25 server error: shown, the edit is kept', async ({ page, seedUser }) => {
    const user = await seedUser()
    await page.route(`**/api/v1/users/${user.id}`, (route) =>
      route.request().method() === 'PUT' ? route.fulfill({ status: 500, json: { success: false, error: 'Internal server error' } }) : route.fallback(),
    )
    const form = new UserForm(page)
    await form.openEdit(user.id)
    const email = `${uniqueName('qa-kept')}@e2e.test`
    await form.fill({ email })
    await form.update.click()
    await expect(toast(page, /Internal server error|went wrong|try again/i)).toBeVisible()
    await expect(form.email).toHaveValue(email)
    await expect(page).toHaveURL(/\/edit$/)
  })

  test('C-USR-26 an unknown or malformed id shows "User not found", not a crash', async ({ page }) => {
    await page.goto('/users/00000000-0000-7000-8000-000000000000/edit')
    await expect(page.getByRole('heading', { name: 'User not found' })).toBeVisible()
    await page.goto('/users/not-a-uuid')
    await expect(page.getByRole('heading', { name: 'User not found' })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'user not found')
  })

  test('C-USR-27 back with unsaved edits asks first; refresh after saving shows the saved values', async ({ page, seedUser }) => {
    const user = await seedUser()
    const form = new UserForm(page)
    await form.openEdit(user.id)
    const email = `${uniqueName('qa-unsaved')}@e2e.test`
    await form.fill({ email })
    await page.getByRole('button', { name: 'Back to Users' }).click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.email).toHaveValue(email)
    await form.update.click()
    await expect(toast(page, 'User updated successfully')).toBeVisible()
    await page.goto(`/users/${user.id}/edit`)
    await page.reload()
    await expect(form.email).toHaveValue(email)
    // Nothing unsaved now: Cancel leaves without a prompt.
    await form.cancel.click()
    await expect(dialog).toHaveCount(0)
    await expect(page).toHaveURL(/\/users(\?|$)/)
  })

  test('C-USR-28 keyboard only: change a field and save with Enter', async ({ page, operator, seedUser }) => {
    const user = await seedUser()
    const form = new UserForm(page)
    await form.openEdit(user.id)
    const email = `${uniqueName('qa-kbd-edit')}@e2e.test`
    await form.username.focus()
    await page.keyboard.press('Tab')
    await expect(form.email).toBeFocused()
    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.type(email)
    await page.keyboard.press('Enter')
    await expect(toast(page, 'User updated successfully')).toBeVisible()
    expect((await operator.getUser(user.id)).email).toBe(email)
  })

  test('C-USR-29 axe scan and raw-key check: edit form and the discard dialog', async ({ page, seedUser }) => {
    const user = await seedUser({ metadata: { department: 'qa' } })
    const form = new UserForm(page)
    await form.openEdit(user.id)
    await expectAccessible(page, '/users/:id/edit', KNOWN_FORM_A11Y)
    await expectNoRawTranslationKeys(page, '/users/:id/edit')
    await form.fill({ email: 'changed@e2e.test' })
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })

  test('C-USR-80 clearing the phone on edit removes it', async ({ page, operator, seedUser }) => {
    knownBug('UIX-222', 'an emptied phone field still holds the dial code ("+1"), fails validation, and the phone cannot be removed')
    const user = await seedUser({ phone: uniquePhone().e164 })
    const form = new UserForm(page)
    await form.openEdit(user.id)
    await expect(form.phone).not.toHaveValue('')
    await form.phone.fill('')
    await form.update.click()
    await expect(toast(page, 'User updated successfully')).toBeVisible()
    expect((await operator.getUser(user.id)).phone ?? '').toBe('')
  })
})
