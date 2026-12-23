import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { FederationForm, federationBody, fixLinkedApiIdentifiers, getFederation, ISSUER, openDetails, openListingFor, rowAction, seedFederation, SERVER_ERROR, SERVER_ERROR_TEXT, typeConfirmName, WLI_API, findFederations } from './workload'

// Console › Workload identity › listing, details, edit, activate, deactivate and
// delete (docs/qa/README.md, console/workload-identity C-WLI-30…59).

test.describe.configure({ timeout: 120_000 })

const update = (id: string) => ({ method: 'PUT', path: `${WLI_API}/${id}` }) as const
const remove = (id: string) => ({ method: 'DELETE', path: `${WLI_API}/${id}` }) as const

test.describe('listing and details', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-WLI-30 the list shows federation, issuer host, subject pattern, scopes, status and age; search by name, the Status filter and a reload', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator, { allowed_scopes: ['user:read', 'user:update', 'user:delete'] })
    const off = await seedFederation(operator, { is_active: false })
    const row = await openListingFor(page, fed.name)
    await expect(row).toContainText('accounts.google.com')
    await expect(row).toContainText(fed.subject_pattern)
    await expect(row).toContainText('user:read')
    await expect(row).toContainText('+1') // a third scope collapses into a count
    await expect(row).toContainText('Active')
    await expect(row).toContainText(/now|seconds? ago/)
    await page.goto(`/workload-identity?search=${off.fed.name}&is_active=inactive`)
    await expect(page.getByRole('row').filter({ hasText: off.fed.name })).toContainText('Inactive')
    await page.goto(`/workload-identity?search=${off.fed.name}&is_active=active`)
    await expect(page.getByText('No results found')).toBeVisible()
    await page.reload()
    await expect(page.getByText('No results found')).toBeVisible()
    await expect(page).toHaveURL(/is_active=active/)
    const none = await operator.api<{ rows: unknown[]; total: number }>('GET', `${WLI_API}?page=1&limit=10&name=${off.fed.name}&is_active=true`)
    expect(none.total).toBe(0)
  })

  test('C-WLI-31 a scope-less federation says None; search is by name only, case-insensitive and by substring', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator)
    const row = await openListingFor(page, fed.name)
    await expect(row).toContainText('None')
    await page.goto(`/workload-identity?search=${fed.name.toUpperCase().slice(3)}`)
    await expect(page.getByRole('row').filter({ hasText: fed.name })).toHaveCount(1)
    await page.goto(`/workload-identity?search=${fed.subject_pattern}`)
    await expect(page.getByText('No results found')).toBeVisible()
  })

  test('C-WLI-32 the details page shows the header, the Trust tab and the Issued Token tab with what the API holds', async ({ page, operator }) => {
    const { fed, workload } = await seedFederation(operator, { allowed_scopes: ['user:read'], attribute_mapping: { repository: 'repo', 'github.actor': 'actor_login' } })
    await openDetails(page, fed)
    const main = page.getByRole('main').last()
    await expect(main).toContainText('Active')
    await expect(main).toContainText('accounts.google.com')
    await expect(main).toContainText('sub')
    await expect(main).toContainText(ISSUER)
    await expect(main).toContainText(workload.api.identifier)
    await expect(main).toContainText(fed.subject_pattern)
    await page.getByRole('tab', { name: 'Issued Token' }).click()
    await expect(page).toHaveURL(/tab=issued-token/)
    await expect(main).toContainText('user:read')
    await expect(main).toContainText('repository')
    await expect(main).toContainText('actor_login')
    await page.reload()
    await expect(page.getByRole('tab', { name: 'Issued Token' })).toHaveAttribute('aria-selected', 'true')
    await page.getByRole('button', { name: 'Back to Workload Identity' }).first().click()
    await expect(page).toHaveURL(/\/workload-identity/)
    await expectNoRawTranslationKeys(page, 'federation details')
  })

  test('C-WLI-33 an unknown or malformed id says "Federation not found" on details and on edit', async ({ page }) => {
    for (const path of ['/workload-identity/01a2a10e-496a-7198-9112-000000000000', '/workload-identity/not-a-uuid', '/workload-identity/01a2a10e-496a-7198-9112-000000000000/edit', '/workload-identity/not-a-uuid/edit']) {
      await page.goto(path)
      await expect(page.getByText('Federation not found').first()).toBeVisible()
      await expectNoRawTranslationKeys(page, path)
    }
  })

  test('C-WLI-34 paging: 10 rows a page; a page past the end is empty; the total matches the API', async ({ page, operator }) => {
    for (let i = 0; i < 11; i++) await seedFederation(operator, { name: `qa-wlipg-${i}-${Math.random().toString(16).slice(2, 8)}` })
    const total = (await operator.api<{ total: number }>('GET', `${WLI_API}?page=1&limit=1&name=qa-wlipg-`)).total
    expect(total).toBeGreaterThanOrEqual(11)
    await page.goto('/workload-identity?search=qa-wlipg-&page=1&limit=10')
    await expect(page.getByText(new RegExp(`1-10 of ${total} results`))).toBeVisible()
    await page.getByRole('button', { name: 'Go to next page' }).click()
    await expect(page).toHaveURL(/page=2/)
    await expect(page.getByText(new RegExp(`11-${Math.min(20, total)} of ${total} results`))).toBeVisible()
    const far = await operator.api<{ rows: unknown[] }>('GET', `${WLI_API}?page=500&limit=10`)
    expect(far.rows).toEqual([])
  })
})

test.describe('edit', () => {
  test.beforeEach(async ({ page, admin, operator }) => {
    await signInToConsole(page, admin)
    await fixLinkedApiIdentifiers(page, operator)
  })

  test('C-WLI-40 edit: the client is fixed; change name, description, pattern, scopes and mapping; toast; the API has it', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator, { attribute_mapping: { repository: 'repo' } })
    const form = new FederationForm(page)
    await form.openEdit(fed)
    await expect(form.client).toBeDisabled()
    await expect(page.getByText('The mapped client cannot be changed after creation.')).toBeVisible()
    const name = `${fed.name}-b`
    await form.fill({ name, description: 'Changed', subjectPattern: 'repo:acme/other:*' })
    await form.scopes.fill('user:read')
    await form.mappingTarget.fill('repository_name')
    await expectExactlyOneWrite(page, update(fed.workload_identity_federation_id), () => form.save.click(), () => expect(toast(page, 'Federation updated')).toBeVisible())
    await expect(page).toHaveURL(/\/workload-identity(\?|$)/)
    expect(await getFederation(operator, fed.workload_identity_federation_id)).toMatchObject({
      name,
      description: 'Changed',
      subject_pattern: 'repo:acme/other:*',
      allowed_scopes: ['user:read'],
      attribute_mapping: { repository: 'repository_name' },
      client_id: fed.client_id,
      issuer_url: ISSUER,
    })
  })

  test('C-WLI-41 edit: required fields cleared, a trailing-slash issuer, a bad pattern and a reserved mapping target are refused; no PUT', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator, { attribute_mapping: { repository: 'repo' } })
    const form = new FederationForm(page)
    await form.openEdit(fed)
    await form.fill({ name: '', issuer: 'https://accounts.google.com/', audience: '', subjectPattern: '*' })
    await expectNoWrite(page, update(fed.workload_identity_federation_id), () => form.save.click(), () => expect(page.getByText('Name is required')).toBeVisible())
    await expect(page.getByText('Issuer URL must not end with a slash')).toBeVisible()
    await expect(page.getByText('Audience is required')).toBeVisible()
    await expect(page.getByText(/must not start with a wildcard/)).toBeVisible()
    await form.fill({ name: fed.name, issuer: ISSUER, audience: fed.audience, subjectPattern: fed.subject_pattern })
    await form.mappingTarget.fill('roles')
    await expectNoWrite(page, update(fed.workload_identity_federation_id), () => form.submit(), () => expect(page.getByRole('alert').filter({ hasText: 'is set by the token issuer' }).first()).toBeVisible())
    expect((await getFederation(operator, fed.workload_identity_federation_id)).subject_pattern).toBe(fed.subject_pattern)
  })

  test('C-WLI-42 edit: another federation\'s name is a 409 shown on Name; the server limits are the create limits', async ({ page, operator }) => {
    const [a, b] = [await seedFederation(operator), await seedFederation(operator)]
    const form = new FederationForm(page)
    await form.openEdit(b.fed)
    await form.name.fill(a.fed.name)
    const res = await expectExactlyOneWrite(page, update(b.fed.workload_identity_federation_id), () => form.save.click(), () => expect(toast(page, /already exists/)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error(form.name)).toContainText('already exists')
    expect((await getFederation(operator, b.fed.workload_identity_federation_id)).name).toBe(b.fed.name)
    const body = { ...federationBody(b.workload, { name: b.fed.name }), client_id: undefined }
    for (const over of [{ name: 'n'.repeat(101) }, { description: 'd'.repeat(2001) }, { audience: '' }, { subject_pattern: '*' }]) {
      expect((await operator.raw('PUT', `${WLI_API}/${b.fed.workload_identity_federation_id}`, { ...body, ...over })).status(), JSON.stringify(over).slice(0, 40)).toBe(400)
    }
  })

  test('C-WLI-43 edit: double click Save Changes sends one PUT; a 500 keeps the values and re-enables the button', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator)
    const form = new FederationForm(page)
    await form.openEdit(fed)
    await form.description.fill('double')
    await expectExactlyOneWrite(page, update(fed.workload_identity_federation_id), () => rapidClick(form.save), () => expect(toast(page, 'Federation updated')).toBeVisible())
    await page.route(`**${WLI_API}/${fed.workload_identity_federation_id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    await form.openEdit(fed)
    await form.description.fill('after the error')
    await form.save.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Federation updated').first()).toHaveCount(0)
    await expect(form.description).toHaveValue('after the error')
    await expect(form.save).toBeEnabled()
    expect((await getFederation(operator, fed.workload_identity_federation_id)).description).toBe('double')
  })

  test('C-WLI-44 edit: Cancel and Back on a dirty form ask first; reload asks first; after Save a reload shows the saved value', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator)
    const form = new FederationForm(page)
    await form.openEdit(fed)
    await form.cancel.click() // pristine: leaves
    await expect(page).toHaveURL(/\/workload-identity(\?|$)/)
    await form.openEdit(fed)
    await form.description.fill('half way')
    await form.cancel.click()
    const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    await expect(form.description).toHaveValue('half way')
    const prompted = page.waitForEvent('dialog').then(async (d) => {
      expect(d.type()).toBe('beforeunload')
      await d.accept()
    })
    await page.reload()
    await prompted
    await expect(form.description).toHaveValue(fed.description)
    await form.description.fill('saved')
    await form.save.click()
    await expect(toast(page, 'Federation updated')).toBeVisible()
    await form.openEdit({ ...fed, name: fed.name })
    await expect(form.description).toHaveValue('saved')
  })

  test('C-WLI-45 a mapping row edited in the editor and removed is saved as removed; an unsaved row prompts', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator, { attribute_mapping: { repository: 'repo', actor: 'who' } })
    const form = new FederationForm(page)
    await form.openEdit(fed)
    await form.removeMapping.first().click()
    await form.cancel.click()
    await page.getByRole('dialog', { name: 'Discard changes?' }).getByRole('button', { name: 'Keep editing' }).click()
    await form.save.click()
    await expect(toast(page, 'Federation updated')).toBeVisible()
    expect(Object.keys((await getFederation(operator, fed.workload_identity_federation_id)).attribute_mapping)).toHaveLength(1)
  })
})

test.describe('activate, deactivate and delete', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-WLI-50 deactivate says what stops; Activate confirms too; both are toasted and saved, every other field kept', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator, { allowed_scopes: ['user:read'], attribute_mapping: { repository: 'repo' } })
    await rowAction(page, fed.name, 'Deactivate Federation')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Federation' })
    await expect(dialog).toContainText('immediately stop being able to exchange their tokens')
    await dialog.getByRole('button', { name: 'Deactivate', exact: true }).click()
    await expect(toast(page, 'Federation deactivated')).toBeVisible()
    await expect(page.getByRole('row').filter({ hasText: fed.name })).toContainText('Inactive')
    const off = await getFederation(operator, fed.workload_identity_federation_id)
    expect(off).toMatchObject({ is_active: false, name: fed.name, allowed_scopes: ['user:read'], attribute_mapping: { repository: 'repo' }, subject_pattern: fed.subject_pattern, audience: fed.audience, issuer_url: ISSUER, description: fed.description })
    await rowAction(page, fed.name, 'Activate Federation')
    const activate = page.getByRole('dialog', { name: 'Activate Federation' })
    await expect(activate).toContainText('will be able to exchange their tokens')
    await activate.getByRole('button', { name: 'Activate', exact: true }).click()
    await expect(toast(page, 'Federation activated')).toBeVisible()
    expect((await getFederation(operator, fed.workload_identity_federation_id)).is_active).toBe(true)
  })

  test('C-WLI-51 the details page offers Edit and the menu; Cancel and Escape on the confirm send nothing', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator)
    await rowAction(page, fed.name, 'Deactivate Federation')
    const dialog = page.getByRole('dialog', { name: 'Deactivate Federation' })
    await expectNoWrite(page, update(fed.workload_identity_federation_id), () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    await rowAction(page, fed.name, 'Deactivate Federation')
    await expectNoWrite(page, update(fed.workload_identity_federation_id), () => page.keyboard.press('Escape'), () => expect(dialog).toBeHidden())
    await openDetails(page, fed)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem').first()).toBeVisible()
    await page.keyboard.press('Escape')
    expect((await getFederation(operator, fed.workload_identity_federation_id)).is_active).toBe(true)
  })

  test('C-WLI-52 delete types the name to confirm; toast, gone from the list and the API', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator)
    await rowAction(page, fed.name, 'Delete Federation')
    const dialog = page.getByRole('dialog', { name: 'Delete Federation' })
    const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
    await expect(dialog).toContainText('This action cannot be undone.')
    await expect(confirm).toBeDisabled()
    await dialog.getByRole('textbox').fill(`${fed.name}x`)
    await expect(confirm).toBeDisabled()
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(fed.workload_identity_federation_id), () => confirm.click(), () => expect(toast(page, 'Federation deleted successfully')).toBeVisible())
    await expect(page.getByRole('row').filter({ hasText: fed.name })).toHaveCount(0)
    expect((await operator.raw('GET', `${WLI_API}/${fed.workload_identity_federation_id}`)).status()).toBe(404)
    expect((await operator.raw('DELETE', `${WLI_API}/${fed.workload_identity_federation_id}`)).status()).toBe(404)
    // The client and the API it was linked to are untouched.
    const client = await operator.api<{ client_id: string }>('GET', `/api/v1/clients/${fed.client_id}`)
    expect(client.client_id).toBe(fed.client_id)
  })

  test('C-WLI-53 double click on the Deactivate, Activate and Delete confirms: one PUT, one PUT, one DELETE', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator)
    const id = fed.workload_identity_federation_id
    await rowAction(page, fed.name, 'Deactivate Federation')
    const deactivate = page.getByRole('dialog', { name: 'Deactivate Federation' }).getByRole('button', { name: 'Deactivate', exact: true })
    await expectExactlyOneWrite(page, update(id), () => rapidClick(deactivate), () => expect(toast(page, 'Federation deactivated')).toBeVisible())
    await rowAction(page, fed.name, 'Activate Federation')
    const activate = page.getByRole('dialog', { name: 'Activate Federation' }).getByRole('button', { name: 'Activate', exact: true })
    await expectExactlyOneWrite(page, update(id), () => rapidClick(activate), () => expect(toast(page, 'Federation activated')).toBeVisible())
    await rowAction(page, fed.name, 'Delete Federation')
    const dialog = page.getByRole('dialog', { name: 'Delete Federation' })
    await typeConfirmName(dialog)
    await expectExactlyOneWrite(page, remove(id), () => rapidClick(dialog.getByRole('button', { name: 'Delete', exact: true })), () => expect(toast(page, 'Federation deleted successfully')).toBeVisible())
  })

  test('C-WLI-54 status and delete answered with 500, and a delete of a federation already deleted (404): shown, nothing claims success, the row stays', async ({ page, operator }) => {
    const { fed } = await seedFederation(operator)
    const id = fed.workload_identity_federation_id
    await page.route(`**${WLI_API}/${id}`, (route) => (route.request().method() === 'GET' ? route.fallback() : route.fulfill(SERVER_ERROR)))
    await rowAction(page, fed.name, 'Deactivate Federation')
    await page.getByRole('dialog', { name: 'Deactivate Federation' }).getByRole('button', { name: 'Deactivate', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Federation deactivated')).toHaveCount(0)
    await expect(page.getByRole('row').filter({ hasText: fed.name })).toContainText('Active')
    await rowAction(page, fed.name, 'Delete Federation')
    const dialog = page.getByRole('dialog', { name: 'Delete Federation' })
    await typeConfirmName(dialog)
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(toast(page, SERVER_ERROR_TEXT).last()).toBeVisible()
    await expect(toast(page, 'Federation deleted successfully')).toHaveCount(0)
    await page.unroute(`**${WLI_API}/${id}`)
    await openListingFor(page, fed.name)
    await operator.api('DELETE', `${WLI_API}/${id}`) // gone elsewhere while the list is open
    await page.getByRole('row').filter({ hasText: fed.name }).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Delete Federation' }).click()
    const again = page.getByRole('dialog', { name: 'Delete Federation' })
    await typeConfirmName(again)
    const answered = page.waitForResponse((r) => r.request().method() === 'DELETE' && r.url().includes(id))
    await again.getByRole('button', { name: 'Delete', exact: true }).click()
    expect((await answered).status()).toBe(404)
    await expect(toast(page, 'Federation deleted successfully')).toHaveCount(0)
  })

  test('C-WLI-55 a deactivated federation can be edited and stays deactivated', async ({ operator }) => {
    const { fed } = await seedFederation(operator, { is_active: false })
    const res = await operator.raw('PUT', `${WLI_API}/${fed.workload_identity_federation_id}`, {
      name: fed.name, description: 'still off', issuer_url: ISSUER, audience: fed.audience, subject_claim: 'sub', subject_pattern: fed.subject_pattern, allowed_scopes: [], attribute_mapping: {}, is_active: false,
    })
    expect(res.status()).toBe(200)
    expect(await getFederation(operator, fed.workload_identity_federation_id)).toMatchObject({ is_active: false, description: 'still off' })
  })

  test('C-WLI-56 deleting the client takes its federations with it, or is refused: a trust rule never outlives its client', async ({ operator }) => {
    knownBug('IAM-043', 'deleting a client soft-deletes it, so the FK cascade never fires and its workload identity federations stay listed and active')
    const { fed } = await seedFederation(operator)
    const gone = await operator.raw('DELETE', `/api/v1/clients/${fed.client_id}`)
    const fedGone = gone.ok() ? (await operator.raw('GET', `${WLI_API}/${fed.workload_identity_federation_id}`)).status() === 404 : false
    expect(fedGone || !gone.ok(), 'the client delete either took the federation with it or was refused').toBe(true)
    expect((await findFederations(operator, fed.name)).length === 0 || !gone.ok()).toBe(true)
  })
})
