import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectNoWrite } from '../../../lib/qa/writes'
import { seedOtherTenantApi } from '../apis/apis'
import { FederationForm, federationBody, fixLinkedApiIdentifiers, getFederation, HEADER_KBD, ISSUER, NO_ACCESS, openDetails, openListingFor, seedFederation, seedWorkload, SERVER_ERROR, WLI_API } from './workload'

// Console › Workload identity › permission denied for a lesser role, isolation,
// server errors on load and leaving a form half-way (docs/qa/README.md,
// console/workload-identity C-WLI-60…69).

test.describe.configure({ timeout: 120_000 })

const READ = ['workload-identity-federation:read']
const body = (w: Awaited<ReturnType<typeof seedWorkload>>) => federationBody(w)

test.describe('permission denied for a lesser role', () => {
  test('C-WLI-60 a workload-identity-federation:read admin sees the list and details but not New Federation; create and edit are refused', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(READ, 'qa-wli-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const { fed } = await seedFederation(operator)
    await signInToConsole(page, lesser)
    await openListingFor(page, fed.name)
    await expect(page.getByRole('button', { name: 'New Federation' })).toHaveCount(0)
    await openDetails(page, fed)
    await page.goto('/workload-identity/create')
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    await page.goto(`/workload-identity/${fed.workload_identity_federation_id}/edit`)
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'federation access denied')
  })

  test('C-WLI-61 the same admin is offered View Details only in the row menu, and no Edit, status or menu on the details header', async ({ page, operator, readyUser }) => {
    knownBug('UIX-263', 'the workload identity row menu and details header offer Edit, Activate/Deactivate and Delete to an admin who may only read')
    const reader = await operator.role(READ, 'qa-wli-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const { fed } = await seedFederation(operator)
    await signInToConsole(page, lesser)
    const row = await openListingFor(page, fed.name)
    await row.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['View Details'])
    await page.keyboard.press('Escape')
    await openDetails(page, fed)
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Open menu' })).toHaveCount(0)
  })

  test('C-WLI-62 the same admin\'s browser sends create, update, delete: every write is 403 and nothing changes; reads still work', async ({ page, operator, readyUser }) => {
    const reader = await operator.role(READ, 'qa-wli-reader')
    const lesser = await readyUser({ roleIds: [reader.id] })
    const { fed, workload } = await seedFederation(operator)
    await signInToConsole(page, lesser)
    const id = fed.workload_identity_federation_id
    const put = { ...body(workload), client_id: undefined, name: fed.name, description: 'tamper' }
    const attempts = [
      await pageFetch(page, 'POST', WLI_API, body(workload)),
      await pageFetch(page, 'PUT', `${WLI_API}/${id}`, put),
      await pageFetch(page, 'DELETE', `${WLI_API}/${id}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([403, 403, 403])
    expect(await getFederation(operator, id)).toMatchObject({ description: fed.description, is_active: true })
    expect((await pageFetch(page, 'GET', WLI_API)).status).toBe(200)
    expect((await pageFetch(page, 'GET', `${WLI_API}/${id}`)).status).toBe(200)
  })

  test('C-WLI-63 an admin with no federation permission gets "You don\'t have access" and 403 on every read', async ({ page, operator, lesserUser }) => {
    const { fed } = await seedFederation(operator)
    await signInToConsole(page, lesserUser)
    await page.goto('/workload-identity')
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    await page.goto(`/workload-identity/${fed.workload_identity_federation_id}`)
    await expect(page.getByRole('heading', { name: NO_ACCESS })).toBeVisible()
    expect([(await pageFetch(page, 'GET', WLI_API)).status, (await pageFetch(page, 'GET', `${WLI_API}/${fed.workload_identity_federation_id}`)).status]).toEqual([403, 403])
    await expectNoRawTranslationKeys(page, 'federation list access denied')
    await expectAccessible(page, 'federation access denied', HEADER_KBD)
  })

  test('C-WLI-64 an admin who may write but has no step-up (password only) is refused create, update and delete', async ({ page, operator, readyUser }) => {
    const writer = await operator.role(['workload-identity-federation:read', 'workload-identity-federation:create', 'workload-identity-federation:update', 'workload-identity-federation:delete'], 'qa-wli-writer')
    const lesser = await readyUser({ roleIds: [writer.id] }) // acr=1
    const { fed, workload } = await seedFederation(operator)
    await signInToConsole(page, lesser)
    const id = fed.workload_identity_federation_id
    const writes = [
      await pageFetch(page, 'POST', WLI_API, body(workload)),
      await pageFetch(page, 'PUT', `${WLI_API}/${id}`, { ...body(workload), client_id: undefined, name: fed.name, description: 'tamper' }),
      await pageFetch(page, 'DELETE', `${WLI_API}/${id}`),
    ]
    expect(writes.map((w) => w.status)).toEqual([403, 403, 403])
    expect(JSON.stringify(writes[0].body)).toMatch(/step.?up/i)
    expect(await getFederation(operator, id)).toMatchObject({ description: fed.description })
  })

  test('C-WLI-65 an admin who may create federations cannot mint scopes they do not hold: a federation allowing a scope outside the admin\'s own permissions is refused', async ({ page, operator, readyUser }) => {
    knownBug('IAM-044', 'a federation can be created for any scope of the client: an admin holding only workload-identity-federation:create can grant scopes they do not hold')
    const writer = await operator.role(['workload-identity-federation:read', 'workload-identity-federation:create'], 'qa-wli-esc')
    const lesser = await readyUser({ roleIds: [writer.id], totp: true }) // acr=2: step-up is satisfied, so only the scope rule can refuse
    const w = await seedWorkload(operator)
    await signInToConsole(page, lesser)
    const res = await pageFetch(page, 'POST', WLI_API, federationBody(w, { allowed_scopes: ['user:read', 'user:delete'] }))
    expect(res.status, JSON.stringify(res.body)).toBeGreaterThanOrEqual(400)
    expect((await operator.api<{ rows: unknown[] }>('GET', `${WLI_API}?page=1&limit=5&name=${encodeURIComponent((federationBody(w).name))}`)).rows).toHaveLength(0)
  })
})

test.describe('isolation', () => {
  test('C-WLI-66 another tenant\'s client and API cannot back a federation here; ids that are not this tenant\'s are 404 on read, update and delete', async ({ page, admin, operator, otherTenant }) => {
    const { foreignClient } = await import('../clients/clients')
    const foreign = await foreignClient(operator, otherTenant.tenant.id)
    const foreignApi = await seedOtherTenantApi(operator, otherTenant.tenant)
    const foreignAudience = foreignApi.identifier || 'https://foreign.example.com'
    const mine = await seedWorkload(operator)
    await signInToConsole(page, admin)
    const stranger = '01a2a10e-c94b-734c-afc6-6878e11a7b45'
    const attempts = [
      await pageFetch(page, 'POST', WLI_API, federationBody(mine, { client_id: foreign.id })),
      await pageFetch(page, 'POST', WLI_API, federationBody(mine, { audience: foreignAudience })),
      await pageFetch(page, 'GET', `${WLI_API}/${stranger}`),
      await pageFetch(page, 'PUT', `${WLI_API}/${stranger}`, { ...federationBody(mine), client_id: undefined }),
      await pageFetch(page, 'DELETE', `${WLI_API}/${stranger}`),
    ]
    expect(attempts.map((a) => a.status)).toEqual([404, 400, 404, 404, 404])
    // The foreign client is not offered in the form's client list either.
    await fixLinkedApiIdentifiers(page, operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await form.client.click()
    await expect(page.getByRole('option', { name: mine.client.displayName, exact: true })).toBeVisible()
    await expect(page.getByRole('option', { name: /Foreign tenant client/ })).toHaveCount(0)
  })

  test('C-WLI-67 a federation name another tenant would use is free here: names are unique per tenant (the same name on this tenant\'s own client is not)', async ({ operator }) => {
    // The second tenant has no administrator reachable from the public API
    // (see events/access.spec.ts C-EVT-26), so a federation of its own cannot
    // be seeded: the per-tenant scope of the name is shown on the one side the
    // harness can reach, a name used by this tenant's other client.
    const [a, b] = [await seedFederation(operator), await seedWorkload(operator)]
    expect((await operator.raw('POST', WLI_API, federationBody(b, { name: a.fed.name }))).status()).toBe(409)
  })
})

test.describe('server errors on load and leaving the form', () => {
  test('C-WLI-68 the list and a federation answered with 500: an error is shown, not a blank page and not "no federations"', async ({ page, admin, operator }) => {
    const { fed } = await seedFederation(operator)
    await signInToConsole(page, admin)
    await page.route(`**${WLI_API}?*`, (route) => route.fulfill(SERVER_ERROR))
    await page.goto('/workload-identity')
    await expect(page.getByRole('tab', { name: 'Workload Identity' })).toBeVisible()
    await expect(page.getByText('No workload identity federations yet')).toHaveCount(0)
    await expect(page.getByText(/Internal server error|went wrong|Failed|try again/i).first()).toBeVisible()
    await expectNoRawTranslationKeys(page, 'federation list error')
    await page.route(`**${WLI_API}/${fed.workload_identity_federation_id}`, (route) => route.fulfill(SERVER_ERROR))
    await page.goto(`/workload-identity/${fed.workload_identity_federation_id}`)
    await expect(page.getByText("Couldn't load this page")).toBeVisible()
    await expectNoRawTranslationKeys(page, 'federation details error')
  })

  test('C-WLI-69 a dirty create form: Cancel and Back ask first, a reload asks first and shows an empty form', async ({ page, admin, operator }) => {
    await signInToConsole(page, admin)
    await fixLinkedApiIdentifiers(page, operator)
    const w = await seedWorkload(operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await form.cancel.click() // pristine: leaves
    await expect(page).toHaveURL(/\/workload-identity(\?|$)/)
    await form.openCreate()
    await form.name.fill('half-way')
    await expectNoWrite(page, { method: 'POST', path: WLI_API }, async () => {
      await form.cancel.click()
      const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
      await dialog.getByRole('button', { name: 'Keep editing' }).click()
      await expect(form.name).toHaveValue('half-way')
      await page.getByRole('button', { name: 'Back to Workload Identity' }).click()
      await dialog.getByRole('button', { name: 'Discard changes' }).click()
    }, () => expect(page).toHaveURL(/\/workload-identity(\?|$)/))
    await form.openCreate()
    const name = `qa-wlij-${Math.random().toString(16).slice(2, 8)}`
    await form.fill({ name, issuer: ISSUER, audience: w.api.identifier, subjectPattern: 'repo:acme/app:*' })
    const prompted = page.waitForEvent('dialog').then(async (d) => {
      expect(d.type()).toBe('beforeunload')
      await d.accept()
    })
    await page.reload()
    await prompted
    await expect(form.name).toHaveValue('')
  })

  test('C-WLI-75 after a create, the browser Back shows an empty form and sends nothing', async ({ page, admin, operator }) => {
    knownBug('UIX-264', 'the workload identity form keeps the submitted values when the browser goes Back to it (the UIX-239 class)')
    await signInToConsole(page, admin)
    await fixLinkedApiIdentifiers(page, operator)
    const w = await seedWorkload(operator)
    const form = new FederationForm(page)
    await form.openCreate()
    const name = `qa-wlib-${Math.random().toString(16).slice(2, 8)}`
    await form.fill({ name, issuer: ISSUER, audience: w.api.identifier, subjectPattern: 'repo:acme/app:*' })
    await form.chooseClient(w.client.displayName)
    await form.create.click()
    await expect(toast(page, 'Federation created')).toBeVisible()
    await expectNoWrite(page, { method: 'POST', path: WLI_API }, () => page.goBack(), () => expect(page).toHaveURL(/\/workload-identity\/create/))
    await expect(form.name).toHaveValue('')
    await expect(form.issuer).toHaveValue('')
  })
})

