import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { DOC, findPolicies, getPolicy, HEADER_KBD, openListingFor, PolicyForm, policyName, SERVER_ERROR, SERVER_ERROR_TEXT, seedPolicy, token } from './policies'

// Console › Policies › create (docs/qa/README.md, console/policies C-POL-01…19).

const CREATE = { method: 'POST', path: '/api/v1/policies' } as const

test.describe.configure({ timeout: 90_000 })

test.describe('create policy', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-POL-01 happy path: every field and two statements, saved as entered', async ({ page, operator }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    const name = policyName('qa-new')
    const tag = token(name)
    await form.fill({ name, version: tag, description: `Allows reads, denies deletes ${tag}` })
    await form.chooseStatus('Inactive')
    await form.fillStatements([
      { sid: 'AllowRead', effect: 'allow', resource: ['auth:*', 'auth:users'], action: ['user:read', 'role:read'] },
      { effect: 'deny', resource: ['auth:*'], action: ['user:delete'] },
    ])
    await form.create.click()

    await expect(toast(page, 'Policy created successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/policies(\?|$)/)
    const [saved] = await findPolicies(operator, name)
    const policy = await getPolicy(operator, saved.policy_id)
    expect(policy).toMatchObject({ name, version: tag, description: `Allows reads, denies deletes ${tag}`, status: 'inactive', is_system: false })
    expect(policy.document).toEqual({
      version: 'v1',
      statement: [
        { sid: 'AllowRead', effect: 'allow', resource: ['auth:*', 'auth:users'], action: ['user:read', 'role:read'] },
        { effect: 'deny', resource: ['auth:*'], action: ['user:delete'] },
      ],
    })
    await expect(await openListingFor(page, name)).toContainText(/inactive/i)
  })

  test('C-POL-02 required fields empty: name and version error inline, summary counts them, no request', async ({ page }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    await form.version.fill('')
    await form.fillStatements([{ effect: 'allow', resource: ['auth:*'], action: ['user:read'] }])
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Policy Name')).toHaveText('Policy name is required')
    await expect(form.error('Version')).toHaveText('Version is required')
    await expect(form.summary).toContainText('2 fields need attention')
    await expect(form.name).toHaveAttribute('aria-invalid', 'true')
    await expect(form.version).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-POL-03 an empty action or resource entry names its field: message and aria-invalid, no request', async ({ page }) => {
    knownBug('UIX-242', 'an empty resource or action entry is counted in the summary but shows no message and no invalid state')
    const form = new PolicyForm(page)
    await form.openCreate()
    await form.fill({ name: policyName(), description: '' })
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.summary).toContainText('2 fields need attention')
    await expect(form.message('Resource cannot be empty')).toBeVisible()
    await expect(form.message('Action cannot be empty')).toBeVisible()
    await expect(form.resources.first()).toHaveAttribute('aria-invalid', 'true')
    await expect(form.actions.first()).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-POL-04 invalid formats: name charset, statement id charset; no request', async ({ page }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    await form.fill({ name: 'Has Space!', version: '   ' })
    await form.fillStatements([{ sid: 'bad sid!', effect: 'allow', resource: ['auth:*'], action: ['user:read'] }])
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Policy Name')).toHaveText(/can only contain lowercase letters, numbers, underscores, colons, forward slashes, backslashes, and hyphens/)
    await expect(form.error('Version')).toHaveText('Version is required')
    await expect(form.message("Statement ID may contain only letters, digits, '_', '-' and '.'")).toBeVisible()
    await expect(form.summary).toContainText('3 fields need attention')
    // Uppercase is refused too: names are lowercase only.
    await form.name.fill('Upper-Case')
    await expect(form.error('Policy Name')).toBeVisible()
    for (const ok of ['a:b/c\\d_e-f', 'arn:aws:s3:::bucket/*'.replace('*', 'x').toLowerCase()]) {
      await form.name.fill(ok)
      await expect(form.error('Policy Name'), ok).toHaveCount(0)
    }
  })

  test('C-POL-05 boundaries: name 2/3/150/151, unicode, whitespace; version 20/21; description 500/501; sid 128/129', async ({ page }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    const nameCases: [string, RegExp | null][] = [
      ['ab', /at least 3 characters/],
      ['abc', null],
      ['a'.repeat(150), null],
      ['a'.repeat(151), /not exceed 150 characters/],
      ['pólicy', /can only contain/],
      ['   ', /can only contain/],
      [' padded ', /can only contain/],
    ]
    for (const [value, message] of nameCases) {
      await form.name.fill(value)
      await form.name.blur()
      await expect(form.error('Policy Name'), `name ${JSON.stringify(value)}`).toHaveText(message ? [message] : [])
    }
    for (const [value, message] of [['v'.repeat(20), null], ['v'.repeat(21), /not exceed 20 characters/], ['   ', /Version is required/]] as const) {
      await form.version.fill(value)
      await form.version.blur()
      await expect(form.error('Version'), `version ${JSON.stringify(value)}`).toHaveText(message ? [message] : [])
    }
    for (const [value, message] of [['d'.repeat(500), null], ['d'.repeat(501), /not exceed 500 characters/]] as const) {
      await form.description.fill(value)
      await form.description.blur()
      await expect(form.error('Description'), `description of ${value.length}`).toHaveText(message ? [message] : [])
    }
    for (const [value, shown] of [['s'.repeat(128), false], ['s'.repeat(129), true]] as const) {
      await form.sids.first().fill(value)
      await form.sids.first().blur()
      await expect(form.message('Statement ID must be at most 128 characters'), `sid of ${value.length}`).toHaveCount(shown ? 1 : 0)
    }
  })

  test('C-POL-06 boundaries saved by the server: 3 and 150 character names, 20 character version, 500 character description, 128 character sid', async ({ page, operator }) => {
    const form = new PolicyForm(page)
    const names = [`q${policyName('').slice(1, 3)}`, `qa-max-${policyName('x')}`.padEnd(150, 'z')]
    for (const [i, name] of names.entries()) {
      await form.openCreate()
      await form.fillValid(name, [{ sid: 's'.repeat(128), effect: 'allow', resource: ['auth:*'], action: ['user:read'] }], {
        version: i === 0 ? 'v' : 'v'.repeat(20),
        description: i === 0 ? '' : 'd'.repeat(500),
      })
      await form.create.click()
      await expect(toast(page, 'Policy created successfully')).toBeVisible()
      await expect(page).toHaveURL(/\/policies(\?|$)/)
      const [saved] = await findPolicies(operator, name)
      expect(saved, name).toBeTruthy()
    }
    const long = (await findPolicies(operator, names[1]))[0]
    expect(long.version).toHaveLength(20)
    expect((await getPolicy(operator, long.policy_id)).description).toHaveLength(500)
  })

  test('C-POL-07 duplicate name and version: refused on a field with a 409, nothing created', async ({ page, operator }) => {
    const existing = await seedPolicy(operator, { version: 'v1' })
    const form = new PolicyForm(page)
    await form.openCreate()
    await form.fillValid(existing.name, DOC.statement, { version: 'v1' })
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(toast(page, /already exists/)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Version').or(form.error('Policy Name'))).toContainText(/already exists/)
    await expect(page).toHaveURL(/\/policies\/create$/)
    expect(await findPolicies(operator, existing.name)).toHaveLength(1)
  })

  test('C-POL-08 the name is unique per tenant whatever the version: the same name with another version is refused on the Name field', async ({ page, operator }) => {
    knownBug('IAM-038', 'the name+version check never fires for a new version; the unique index answers a generic 409 that no field can show')
    const existing = await seedPolicy(operator, { version: 'v1' })
    const form = new PolicyForm(page)
    await form.openCreate()
    await form.fillValid(existing.name, DOC.statement, { version: 'v2' })
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(toast(page, /.+/)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Policy Name')).toContainText(/name.*already exists|already exists.*name/i)
    expect((await findPolicies(operator, existing.name)).map((p) => p.version)).toEqual(['v1'])
  })

  test('C-POL-09 double submit: one POST, one policy', async ({ page, operator }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    const name = policyName('qa-dbl')
    await form.fillValid(name)
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(toast(page, 'Policy created successfully')).toBeVisible())
    expect(await findPolicies(operator, name)).toHaveLength(1)
  })

  test('C-POL-10 server error: the message is shown, the form keeps its values and is re-enabled', async ({ page }) => {
    await page.route('**/api/v1/policies', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new PolicyForm(page)
    await form.openCreate()
    const name = policyName('qa-500')
    await form.fillValid(name, [{ effect: 'deny', resource: ['auth:*'], action: ['user:read'] }])
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Policy created successfully')).toHaveCount(0)
    await expect(page).toHaveURL(/\/policies\/create$/)
    await expect(form.name).toHaveValue(name)
    await expect(form.actions.first()).toHaveValue('user:read')
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'create form after a 500')
  })

  test('C-POL-11 a rule only the server enforces (an action with a space) is shown to the user and nothing is saved', async ({ page, operator }) => {
    knownBug('UIX-244', 'a nested document validation error is toasted as "Validation failed: Document [object Object]"')
    const form = new PolicyForm(page)
    await form.openCreate()
    const name = policyName('qa-space')
    await form.fillValid(name, [{ effect: 'allow', resource: ['auth:*'], action: ['user read'] }])
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(toast(page, /Validation failed/)).toBeVisible())
    expect(res.status()).toBe(400)
    await expect(toast(page, /without spaces/)).toBeVisible()
    await expect(page).toHaveURL(/\/policies\/create$/)
    await expect(form.actions.first()).toHaveValue('user read')
    await expect(form.create).toBeEnabled()
    expect(await findPolicies(operator, name)).toHaveLength(0)
  })

  test('C-POL-12 a malformed MRN resource is refused by the server with its reason; nothing is saved', async ({ page, operator }) => {
    knownBug('UIX-244', 'a nested document validation error is toasted as "Validation failed: Document [object Object]"')
    const form = new PolicyForm(page)
    await form.openCreate()
    const name = policyName('qa-mrn')
    await form.fillValid(name, [{ effect: 'allow', resource: ['mrn:storage:acme'], action: ['user:read'] }])
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(toast(page, /Validation failed/)).toBeVisible())
    expect(res.status()).toBe(400)
    await expect(toast(page, /not a valid MRN pattern/)).toBeVisible()
    expect(await findPolicies(operator, name)).toHaveLength(0)
  })

  test('C-POL-13 reload mid-form asks first and writes nothing; Cancel/Back with edits prompts, Keep editing keeps them', async ({ page, operator }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    const name = policyName('qa-reload')
    await form.fill({ name })
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.name).toHaveValue(name)
    await page.getByRole('button', { name: 'Back to Policies' }).click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/policies(\?|$)/)

    await form.openCreate()
    await form.fill({ name })
    const prompted = page.waitForEvent('dialog').then(async (d) => {
      expect(d.type()).toBe('beforeunload')
      await d.accept()
    })
    await page.reload()
    await prompted
    await expect(form.name).toHaveValue('')
    expect(await findPolicies(operator, name)).toHaveLength(0)
  })

  test('C-POL-14 browser Back after a create sends no second POST and shows an empty form', async ({ page, operator }) => {
    knownBug('UIX-239', 'Back after a successful create shows the create form still filled with the submitted policy')
    const form = new PolicyForm(page)
    await form.openCreate()
    const name = policyName('qa-back')
    await form.fillValid(name)
    await form.create.click()
    await expect(toast(page, 'Policy created successfully')).toBeVisible()
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(form.name).toHaveValue(''))
    expect(await findPolicies(operator, name)).toHaveLength(1)
  })

  test('C-POL-15 keyboard only: Tab through name, version, description, status and the statement, Enter submits', async ({ page, operator }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    const name = policyName('qa-kbd')
    await form.name.focus()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(form.version).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.description).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.status).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.addStatement).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.sids.first()).toBeFocused()
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab') // effect select, then Add Resource
    await expect(page.getByRole('button', { name: 'Add Resource' })).toBeFocused()
    await page.keyboard.press('Tab')
    await page.keyboard.type('auth:*')
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: 'Add Action' })).toBeFocused()
    await page.keyboard.press('Tab')
    await page.keyboard.type('user:read')
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Policy created successfully')).toBeVisible()
    expect(await findPolicies(operator, name)).toHaveLength(1)
  })

  test('C-POL-16 keyboard only: Add Statement and Add Resource work with Enter, and Effect changes with the arrow keys', async ({ page }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    await form.addStatement.focus()
    await page.keyboard.press('Enter')
    await expect(form.sids).toHaveCount(2)
    const add = page.getByRole('button', { name: 'Add Resource' }).first()
    await add.focus()
    await page.keyboard.press('Enter')
    await expect(form.resources).toHaveCount(3)
    const effect = form.effects.nth(1)
    await effect.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: 'Allow', exact: true })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('option', { name: 'Deny', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(effect).toHaveText('Deny')
    await expect(effect).toBeFocused()
  })

  test('C-POL-17 axe scan and raw-key check: the empty form, then with every error shown', async ({ page }) => {
    knownBug('UIX-241', 'the statement Effect select and the entry remove buttons have no accessible name')
    const form = new PolicyForm(page)
    await form.openCreate()
    await form.addStatement.click()
    await form.resources.first().fill('auth:*')
    await page.getByRole('button', { name: 'Add Resource' }).first().click()
    await expectAccessible(page, '/policies/create', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/policies/create')
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, '/policies/create with errors', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/policies/create with errors')
  })
})
