import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { slug } from '../../../lib/qa/authSeed'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { CREATE, flowRoleNames, FlowForm, getFlow, HEADER_KBD, roleHolder, seedClient, seedFlow, SERVER_ERROR, SERVER_ERROR_TEXT, update } from './flows'

// Console › Registration flows › create and edit form
// (docs/qa/README.md, console/registration-flows C-REG-01…).

test.describe.configure({ timeout: 120_000 })

/** A valid flow name of `n` characters that no other test uses. */
const nameOf = (n: number) => `${slug('qf', 12)}-`.padEnd(n, 'x').slice(0, n)

test.describe('create registration flow', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-REG-01 happy path: every field and a role, saved as entered, the details page opens', async ({ page, operator }) => {
    // Only a holder of the role can hand it out: sign in as one.
    const { role, user } = await roleHolder(operator)
    await page.context().clearCookies()
    await signInToConsole(page, user)
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    const name = slug('qa-full', 40)
    await form.name.fill(name)
    await form.chooseStatus('Inactive')
    await form.description.fill('Created by the QA suite')
    await form.chooseClient(client.name)
    await form.verification.click()
    await form.field('Email').check()
    await form.field('Phone').check()
    await form.role(role.name).check()
    await form.create.click()
    await expect(toast(page, 'Registration flow created successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/registration-flows\/[0-9a-f-]{36}$/)
    const id = page.url().split('/').pop()!
    const saved = await getFlow(operator, id)
    expect(saved).toMatchObject({ name, description: 'Created by the QA suite', status: 'inactive', client_id: client.id, verification_required: true, is_system: false })
    expect([...(saved.required_fields ?? [])].sort()).toEqual(['email', 'phone'])
    expect(await flowRoleNames(operator, id)).toEqual([role.name])
    const main = page.getByRole('main').last()
    await expect(main).toContainText('Inactive')
    await expect(main).toContainText('Required')
    await expect(main).toContainText('Email')
    await expect(main).toContainText('Phone')
  })

  test('C-REG-02 happy path with defaults: only name and client; Active, no roles, username and password only', async ({ page, operator }) => {
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    await expect(form.status).toHaveText('Active')
    const name = slug('qa-min', 40)
    await form.name.fill(name)
    await form.chooseClient(client.name)
    await form.create.click()
    await expect(toast(page, 'Registration flow created successfully')).toBeVisible()
    await expect(page).toHaveURL(/\/registration-flows\/[0-9a-f-]{36}$/)
    const saved = await getFlow(operator, page.url().split('/').pop()!)
    expect(saved).toMatchObject({ name, status: 'active', client_id: client.id, verification_required: false })
    expect(saved.required_fields ?? []).toEqual([])
    await expect(page.getByRole('main').last()).toContainText('Username and password only')
  })

  test('C-REG-03 required fields empty: Name and Client each show their error, the summary counts two, no request', async ({ page }) => {
    const form = new FlowForm(page)
    await form.openCreate()
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Name')).toHaveText(/required/i)
    await expect(form.error('Client')).toHaveText(/required|select/i)
    await expect(form.summary).toContainText(/2 fields need attention/)
    await expect(form.name).toHaveAttribute('aria-invalid', 'true')
    await expect(form.client).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-REG-04 the name field turns what is typed into a slug: spaces become hyphens, capitals are lower-cased, other characters drop', async ({ page }) => {
    const form = new FlowForm(page)
    await form.openCreate()
    const cases: [string, string][] = [
      ['Partner Signup', 'partner-signup'],
      ['a_b-c', 'a_b-c'],
      ['read:users', 'readusers'],
      ['has!symbol', 'hassymbol'],
    ]
    for (const [typed, kept] of cases) {
      await form.name.fill('')
      await form.name.pressSequentially(typed)
      await expect(form.name, typed).toHaveValue(kept)
    }
  })

  test('C-REG-05 invalid name patterns: a leading, trailing or doubled separator is refused on the field, no request', async ({ page, operator }) => {
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    await form.chooseClient(client.name)
    for (const bad of ['-ab', 'ab-', 'a--b', 'a-_b', '_ab']) {
      await form.name.fill('')
      await form.name.pressSequentially(bad)
      await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Name'), bad).toContainText(/lowercase letters, numbers, hyphens and underscores/i))
    }
  })

  test('C-REG-06 boundaries: name 1/2/100/101 characters; description 500/501; whitespace-only name', async ({ page }) => {
    const form = new FlowForm(page)
    await form.openCreate()
    const cases: [string, string | null][] = [
      ['a', 'at least 2'],
      ['ab', null],
      ['a'.repeat(100), null],
      ['a'.repeat(101), '100'],
    ]
    for (const [value, message] of cases) {
      await form.name.fill(value)
      await form.name.blur()
      await expect(form.error('Name'), `name of ${value.length}`).toHaveText(message ? [new RegExp(message)] : [])
    }
    // Blanks are turned into hyphens as they are typed; a name of blanks is a name of separators.
    await form.name.fill('')
    await form.name.pressSequentially('   ')
    await form.name.blur()
    await expect(form.error('Name')).toBeVisible()
    await form.description.fill('d'.repeat(500))
    await form.description.blur()
    await expect(form.error('Description')).toHaveCount(0)
    await form.description.fill('d'.repeat(501))
    await form.description.blur()
    await expect(form.error('Description')).toContainText('500')
  })

  test('C-REG-07 boundaries saved by the server: a 2 and a 100 character name, a 500 character description', async ({ page, operator }) => {
    const client = await seedClient(operator)
    // A 100 character name through the form.
    const form = new FlowForm(page)
    const long = nameOf(100)
    await form.openCreate()
    await form.name.fill(long)
    await form.chooseClient(client.name)
    await form.description.fill('d'.repeat(500))
    await form.create.click()
    await expect(toast(page, 'Registration flow created successfully')).toBeVisible()
    const saved = await getFlow(operator, page.url().split('/').pop()!)
    expect(saved.name).toBe(long)
    expect(saved.description).toHaveLength(500)
    // A 2 character name (a short name is taken by chance, so the request walks through candidates).
    let created: { name: string; id: string } | undefined
    for (let i = 0; i < 40 && !created; i++) {
      const name = `q${'0123456789abcdefghijklmnopqrstuvwxyz'[Math.floor(Math.random() * 36)]}`
      const res = await operator.raw('POST', '/api/v1/registration_flows', { name, status: 'active', client_id: client.id, description: 'd'.repeat(500) })
      expect([201, 409], `a 2 character name answered ${res.status()}`).toContain(res.status())
      if (res.status() === 201) created = { name, id: ((await res.json()) as { data: { registration_flow_id: string } }).data.registration_flow_id }
    }
    expect(created, 'a free 2 character name').toBeTruthy()
    const short = await getFlow(operator, created!.id)
    expect(short.name).toHaveLength(2)
    expect(short.description).toHaveLength(500)
    await operator.api('DELETE', `/api/v1/registration_flows/${created!.id}`)
  })

  test('C-REG-22 a description of 500 multi-byte characters is accepted, as the form accepts it', async ({ page, operator }) => {
    knownBug('IAM-040', 'server length limits count bytes: 500 Cyrillic characters pass the form and are refused with a 400')
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    await form.name.fill(slug('qa-utf', 40))
    await form.chooseClient(client.name)
    await form.description.fill('д'.repeat(500))
    await expect(form.error('Description')).toHaveCount(0)
    await form.create.click()
    await expect(toast(page, 'Registration flow created successfully')).toBeVisible()
    expect([...((await getFlow(operator, page.url().split('/').pop()!)).description ?? '')]).toHaveLength(500)
  })

  test('C-REG-23 the server enforces the same rules (crafted requests): name, description, status, client, fields, roles', async ({ operator }) => {
    const client = await seedClient(operator)
    const ok = { name: nameOf(12), description: '', status: 'active', client_id: client.id }
    const bad: Record<string, unknown>[] = [
      { ...ok, name: 'a'.repeat(101) },
      { ...ok, name: 'Has-Capitals' },
      { ...ok, name: 'has space' },
      { ...ok, name: '-lead' },
      { ...ok, name: 'dou--ble' },
      { ...ok, name: 'józef' },
      { ...ok, name: '' },
      { ...ok, description: 'd'.repeat(501) },
      { ...ok, status: 'draft' },
      { ...ok, client_id: 'not-a-uuid' },
      { ...ok, client_id: '' },
      { ...ok, required_fields: ['ssn'] },
      { ...ok, required_fields: ['email', 'email'] },
      { ...ok, role_ids: ['not-a-uuid'] },
      { ...ok, role_ids: Array.from({ length: 51 }, () => '11111111-2222-4333-8444-555555555555') },
    ]
    for (const body of bad) {
      expect((await operator.raw('POST', '/api/v1/registration_flows', body)).status(), JSON.stringify(body).slice(0, 90)).toBe(400)
    }
  })

  test('C-REG-09 a one character name: the form asks for two, the server accepts one (the limits differ)', async ({ operator }) => {
    // Client: min 2 (registrationFlowSchema); server: Length(1, 100). Recorded, not a defect: the form is the stricter side.
    const client = await seedClient(operator)
    const res = await operator.raw('POST', '/api/v1/registration_flows', { name: 'x', status: 'active', client_id: client.id })
    expect([201, 409]).toContain(res.status())
  })

  test('C-REG-10 duplicate name: refused on the Name field with a 409, nothing created', async ({ page, operator }) => {
    const existing = await seedFlow(operator)
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    await form.name.fill(existing.name)
    await form.chooseClient(client.name)
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(form.error('Name')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error('Name')).toContainText(/already|exist|taken/i)
    await expect(page).toHaveURL(/\/registration-flows\/create$/)
    const found = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/registration_flows?page=1&limit=10&name=${existing.name}`)
    expect(found.rows.filter((r) => r.name === existing.name)).toHaveLength(1)
  })

  test('C-REG-11 the name is unique per tenant: another flow\'s name cannot be taken, a system flow\'s name either', async ({ operator }) => {
    const client = await seedClient(operator)
    const res = await operator.raw('POST', '/api/v1/registration_flows', { name: 'system-onboarding-owner', status: 'active', client_id: client.id })
    expect(res.status()).toBe(409)
  })

  test('C-REG-12 double submit: one POST, one flow', async ({ page, operator }) => {
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    const name = slug('qa-dbl', 40)
    await form.name.fill(name)
    await form.chooseClient(client.name)
    await expectExactlyOneWrite(page, CREATE, () => rapidClick(form.create), () => expect(toast(page, 'Registration flow created successfully')).toBeVisible())
    const found = await operator.api<{ rows: { name: string }[] }>('GET', `/api/v1/registration_flows?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
  })

  test('C-REG-13 server error: the message is shown, the form keeps its values, the button is usable again', async ({ page, operator }) => {
    await page.route('**/api/v1/registration_flows', (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    const name = slug('qa-500', 40)
    await form.name.fill(name)
    await form.chooseClient(client.name)
    await form.description.fill('kept')
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /created successfully/)).toHaveCount(0)
    await expect(page).toHaveURL(/\/registration-flows\/create$/)
    await expect(form.name).toHaveValue(name)
    await expect(form.description).toHaveValue('kept')
    await expect(form.create).toBeEnabled()
    await expectNoRawTranslationKeys(page, 'flow form after a 500')
  })

  test('C-REG-14 a role the server refuses (a system role) is shown to the user, the form keeps its values', async ({ page, operator }) => {
    // The form lists system roles, but "system roles cannot be assigned to a registration flow" (403).
    knownBug('UIX-299', 'the flow form offers system roles as flow roles; the server refuses every one of them with a 403')
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    await form.name.fill(slug('qa-sysrole', 40))
    await form.chooseClient(client.name)
    await expect(form.role('super-admin'), 'a system role is not offered').toHaveCount(0)
    await expect(form.role('registered'), 'a system role is not offered').toHaveCount(0)
  })

  test('C-REG-15 a real 4xx (system role chosen, if it is offered) is shown on the form and nothing is created', async ({ page, operator }) => {
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    const name = slug('qa-403', 40)
    await form.name.fill(name)
    await form.chooseClient(client.name)
    if ((await form.role('registered').count()) === 0) return // the form no longer offers system roles (C-REG-14)
    await form.role('registered').check()
    const res = await expectExactlyOneWrite(page, CREATE, () => form.create.click(), () => expect(toast(page, /system roles/)).toBeVisible())
    expect(res.status()).toBe(403)
    await expect(form.name).toHaveValue(name)
    await expect(toast(page, /created successfully/)).toHaveCount(0)
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/registration_flows?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(0)
  })

  test('C-REG-16 refresh mid-form: the browser asks first, nothing is created', async ({ page, operator }) => {
    const form = new FlowForm(page)
    await form.openCreate()
    const name = slug('qa-reload', 40)
    await form.name.fill(name)
    const prompted = page.waitForEvent('dialog').then(async (dialog) => {
      expect(dialog.type()).toBe('beforeunload')
      await dialog.accept()
    })
    await page.reload()
    await prompted
    await expect(form.name).toHaveValue('')
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/registration_flows?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(0)
  })

  test('C-REG-17 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST', async ({ page, operator }) => {
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    const name = slug('qa-back', 40)
    await form.name.fill(name)
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.name).toHaveValue(name)
    await page.getByRole('button', { name: 'Back to Registration Flows' }).click()
    await dialog.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/\/registration-flows(\?|$)/)

    await form.openCreate()
    await form.name.fill(name)
    await form.chooseClient(client.name)
    await form.create.click()
    await expect(toast(page, 'Registration flow created successfully')).toBeVisible()
    await expectNoWrite(page, CREATE, () => page.goBack(), () => expect(page).toHaveURL(/\/registration-flows\/create$/))
    const found = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/registration_flows?page=1&limit=10&name=${name}`)
    expect(found.rows).toHaveLength(1)
  })

  test('C-REG-18 keyboard only: name, status, description, switch and checkboxes reachable in order; Enter on Create submits', async ({ page, operator }) => {
    const client = await seedClient(operator)
    const form = new FlowForm(page)
    await form.openCreate()
    const name = slug('qa-kbd', 40)
    await form.chooseClient(client.name)
    await form.name.focus()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await expect(form.status).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.description).toBeFocused()
    await page.keyboard.type('by keyboard')
    await page.keyboard.press('Tab')
    await expect(form.client).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(form.verification).toBeFocused()
    await page.keyboard.press('Space')
    await expect(form.verification).toBeChecked()
    await page.keyboard.press('Tab')
    await expect(form.field('Email')).toBeFocused()
    await page.keyboard.press('Space')
    await expect(form.field('Email')).toBeChecked()
    await form.create.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Registration flow created successfully')).toBeVisible()
    const saved = await getFlow(operator, page.url().split('/').pop()!)
    expect(saved).toMatchObject({ name, description: 'by keyboard', verification_required: true })
    expect(saved.required_fields).toEqual(['email'])
  })

  test('C-REG-19 keyboard only: the status select opens and closes with the keys and keeps focus', async ({ page }) => {
    knownBug('UIX-300', 'choosing an option in the Status select of the registration flow form with the keyboard drops focus to the page body (UIX-221 fixed the user form only)')
    const form = new FlowForm(page)
    await form.openCreate()
    await form.status.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('option', { name: 'Inactive', exact: true })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('listbox')).toBeHidden()
    await expect(form.status).toHaveText('Inactive')
    await expect(form.status).toBeFocused()
  })

  test('C-REG-20 axe scan and raw-key check: the empty form, with errors, with the client list open', async ({ page }) => {
    const form = new FlowForm(page)
    await form.openCreate()
    await expectAccessible(page, '/registration-flows/create', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/registration-flows/create')
    await form.create.click()
    await expect(form.summary).toBeVisible()
    await expectAccessible(page, '/registration-flows/create with errors', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/registration-flows/create with errors')
    await form.client.click()
    await expect(page.getByRole('listbox')).toBeVisible()
    await expectAccessible(page, 'client list', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'client list')
  })
})

test.describe('client select', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-REG-21 the picked client stays visible in the Client select, also when the unfiltered list does not contain it', async ({ page, operator }) => {
    const client = await seedClient(operator)
    // A tenant with more clients than one page: the unfiltered list never holds this one.
    await page.route('**/api/v1/clients?*', async (route) => {
      const url = new URL(route.request().url())
      const searched = [...url.searchParams.values()].some((v) => v.includes(client.name))
      if (route.request().method() !== 'GET' || searched) return route.fallback()
      // The same list the page asked for, without this client (the runner cannot resolve *.localhost, so it asks the API itself).
      const real = (await (await operator.raw('GET', `${url.pathname}${url.search}`)).json()) as { data?: { rows?: { client_id: string }[] } }
      if (real.data?.rows) real.data.rows = real.data.rows.filter((c) => c.client_id !== client.id)
      return route.fulfill({ status: 200, json: real })
    })
    const form = new FlowForm(page)
    await form.openCreate()
    await form.chooseClient(client.name)
    await expect(form.client).toHaveText(client.name)
  })
})

test.describe('edit registration flow', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-REG-30 happy path: change the description, status, verification and required fields, saved', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await expect(form.name).toHaveValue(flow.name)
    await expect(form.client).toBeDisabled()
    await form.description.fill('Edited by the QA suite')
    await form.chooseStatus('Inactive')
    await form.verification.click()
    await form.field('Full name').check()
    await form.update.click()
    await expect(toast(page, 'Registration flow updated successfully')).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`/registration-flows/${flow.id}$`))
    const saved = await getFlow(operator, flow.id)
    expect(saved).toMatchObject({ name: flow.name, description: 'Edited by the QA suite', status: 'inactive', verification_required: true, client_id: flow.client.id })
    expect(saved.required_fields).toEqual(['fullname'])
  })

  test('C-REG-31 saving without changes keeps the stored behaviour: verification, required fields and roles are not wiped', async ({ page, operator }) => {
    const flow = await seedFlow(operator, { verification: true, requiredFields: ['email', 'phone'] })
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await expect(form.verification).toBeChecked()
    await expect(form.field('Email')).toBeChecked()
    await expect(form.field('Phone')).toBeChecked()
    await form.description.fill('only the description changes')
    await form.update.click()
    await expect(toast(page, 'Registration flow updated successfully')).toBeVisible()
    const saved = await getFlow(operator, flow.id)
    expect(saved.verification_required).toBe(true)
    expect([...(saved.required_fields ?? [])].sort()).toEqual(['email', 'phone'])
  })

  test('C-REG-32 rename: the new name is saved and the rename warning is shown first', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const next = slug('qa-renamed', 40)
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await form.name.fill(next)
    await expect(page.getByText(/Renaming this flow changes its registration link/)).toBeVisible()
    await form.update.click()
    await expect(toast(page, 'Registration flow updated successfully')).toBeVisible()
    expect((await getFlow(operator, flow.id)).name).toBe(next)
  })

  test('C-REG-33 required and boundary rules on edit: empty name, 101 characters, 501-character description; no PUT', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await form.name.fill('')
    await form.description.fill('d'.repeat(501))
    await expectNoWrite(page, update(flow.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
    await expect(form.error('Name')).toContainText(/required/i)
    await expect(form.error('Description')).toContainText('500')
    await form.name.fill('a'.repeat(101))
    await expect(form.error('Name')).toContainText('100')
    expect((await getFlow(operator, flow.id)).name).toBe(flow.name)
  })

  test('C-REG-34 renaming onto another flow\'s name: 409 on the Name field, the flow unchanged', async ({ page, operator }) => {
    const [flow, other] = [await seedFlow(operator), await seedFlow(operator)]
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await form.name.fill(other.name)
    const res = await expectExactlyOneWrite(page, update(flow.id), () => form.update.click(), () => expect(form.error('Name')).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(page).toHaveURL(new RegExp(`/registration-flows/${flow.id}/edit$`))
    expect((await getFlow(operator, flow.id)).name).toBe(flow.name)
  })

  test('C-REG-35 saving a flow under its own name is not a duplicate', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await form.description.fill('same name, new text')
    await form.update.click()
    await expect(toast(page, 'Registration flow updated successfully')).toBeVisible()
  })

  test('C-REG-36 double click Update Registration Flow: one PUT', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await form.description.fill('once')
    await expectExactlyOneWrite(page, update(flow.id), () => rapidClick(form.update), () => expect(toast(page, 'Registration flow updated successfully')).toBeVisible())
  })

  test('C-REG-37 server error on update: shown, the edit stays in the form', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    await page.route(`**/api/v1/registration_flows/${flow.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await form.description.fill('not saved')
    await form.update.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, /updated successfully/)).toHaveCount(0)
    await expect(form.description).toHaveValue('not saved')
    await expect(form.update).toBeEnabled()
  })

  test('C-REG-38 an unknown flow id shows "Registration flow not found" on the page and on the edit form', async ({ page }) => {
    const form = new FlowForm(page)
    for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
      await page.goto(`/registration-flows/${id}/edit`)
      await expect(page.getByRole('heading', { name: 'Registration flow not found' })).toBeVisible()
      await expect(form.update).toHaveCount(0)
      await expectNoRawTranslationKeys(page, `/registration-flows/${id}/edit`)
      await page.goto(`/registration-flows/${id}`)
      await expect(page.getByRole('heading', { name: 'Registration flow not found' })).toBeVisible()
    }
  })

  test('C-REG-39 back with an unsaved edit asks first; saving, then reloading shows the saved value', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await form.description.fill('draft')
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.description).toHaveValue('draft')
    await form.update.click()
    await expect(toast(page, 'Registration flow updated successfully')).toBeVisible()
    await form.openEdit(flow.id)
    await expect(form.description).toHaveValue('draft')
    await form.cancel.click()
    await expect(page).not.toHaveURL(/\/edit$/)
  })

  test('C-REG-40 a system flow: the name is fixed, the form warns and Update is disabled', async ({ page, operator }) => {
    const system = (await operator.api<{ rows: { registration_flow_id: string; name: string }[] }>('GET', '/api/v1/registration_flows?page=1&limit=20&name=system-onboarding-owner')).rows[0]
    const form = new FlowForm(page)
    await page.goto(`/registration-flows/${system.registration_flow_id}/edit`)
    await expect(form.name).toHaveValue(system.name)
    await expect(form.name).toBeDisabled()
    await expect(form.update).toBeDisabled()
    await expect(page.getByText(/This is a system registration flow/)).toBeVisible()
  })

  test('C-REG-41 keyboard only: Tab to Description, replace, Enter on Update', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await form.description.focus()
    await page.keyboard.press('ControlOrMeta+A')
    await page.keyboard.type('typed by keyboard')
    await form.update.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Registration flow updated successfully')).toBeVisible()
    expect((await getFlow(operator, flow.id)).description).toBe('typed by keyboard')
  })

  test('C-REG-42 axe scan and raw-key check: the edit form and the discard dialog', async ({ page, operator }) => {
    const flow = await seedFlow(operator)
    const form = new FlowForm(page)
    await form.openEdit(flow.id)
    await expectAccessible(page, '/registration-flows/:id/edit', HEADER_KBD)
    await expectNoRawTranslationKeys(page, '/registration-flows/:id/edit')
    await form.description.fill('dirty')
    await form.cancel.click()
    await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
    await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
    await expectNoRawTranslationKeys(page, 'discard dialog')
  })
})
