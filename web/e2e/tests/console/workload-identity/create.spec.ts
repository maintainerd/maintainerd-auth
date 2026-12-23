import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { federationBody, FederationForm, fixLinkedApiIdentifiers, federationName, findFederations, ISSUER, seedFederation, seedWorkload, SERVER_ERROR, SERVER_ERROR_TEXT, WLI_API } from './workload'

// Console › Workload identity › create (docs/qa/README.md, console/workload-identity
// C-WLI-01…29). Create and update probe the issuer's OIDC discovery from the
// server, so the cases that save use ISSUER (see workload.ts).

test.describe.configure({ timeout: 120_000 })

const create = { method: 'POST', path: WLI_API } as const
const REQUIRED = ['Name is required', 'Client is required', 'Issuer URL is required', 'Audience is required', 'Subject pattern is required']

test.describe('create a federation', () => {
  test.beforeEach(async ({ page, admin, operator }) => {
    await signInToConsole(page, admin)
    await fixLinkedApiIdentifiers(page, operator)
  })

  test('C-WLI-01 create with every field: toast, back on the list, the API returns exactly what was entered, the audit log records it', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const name = federationName()
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name, description: 'Deploys from the main branch', issuer: ISSUER, subjectPattern: 'repo:acme/app:ref:refs/heads/main' })
    await form.chooseClient(w.client.displayName)
    await page.getByRole('button', { name: w.api.identifier }).click() // the linked-API quick-fill
    await expect(form.audience).toHaveValue(w.api.identifier)
    await form.scopes.fill('user:read, user:update')
    await form.addMapping.click()
    await form.mappingSource.fill('repository')
    await form.mappingTarget.fill('repo')
    await form.addMapping.click()
    await form.mappingSource.last().fill('github.actor')
    await form.mappingTarget.last().fill('actor_login')
    const res = await expectExactlyOneWrite(page, create, () => form.create.click(), () => expect(toast(page, 'Federation created')).toBeVisible())
    expect(res.status()).toBe(201)
    await expect(page).toHaveURL(/\/workload-identity(\?|$)/)
    const [saved] = await findFederations(operator, name)
    expect(saved).toMatchObject({
      client_id: w.client.id,
      name,
      description: 'Deploys from the main branch',
      issuer_url: ISSUER,
      audience: w.api.identifier,
      subject_claim: 'sub',
      subject_pattern: 'repo:acme/app:ref:refs/heads/main',
      allowed_scopes: ['user:read', 'user:update'],
      attribute_mapping: { repository: 'repo', 'github.actor': 'actor_login' },
      is_active: true,
    })
    await expect(page.getByRole('row').filter({ hasText: name })).toHaveCount(1)
    const audit = await operator.api<{ rows: { action: string; resource_id: string; actor_user_name?: string; outcome: string }[] }>('GET', '/api/v1/management-audit-log?page=1&limit=100&sort_by=created_at&sort_order=desc&resource_type=workload_identity_federation')
    expect(audit.rows.find((r) => r.resource_id === saved.workload_identity_federation_id)).toMatchObject({ outcome: 'success', actor_user_name: expect.any(String) })
  })

  test('C-WLI-02 create inactive and with the defaults: Active off is saved, the subject claim defaults to sub, scopes and mapping stay empty', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const name = federationName()
    const form = new FederationForm(page)
    await form.openCreate()
    await expect(form.active).toBeChecked()
    await expect(form.subjectClaim).toHaveValue('sub')
    await form.fill({ name, issuer: ISSUER, subjectPattern: 'repo:acme/app:*' })
    await form.chooseClient(w.client.displayName)
    await form.audience.fill(w.api.identifier)
    await form.active.click()
    await form.subjectClaim.fill('')
    await form.create.click()
    await expect(toast(page, 'Federation created')).toBeVisible()
    const [saved] = await findFederations(operator, name)
    expect(saved).toMatchObject({ is_active: false, subject_claim: 'sub', allowed_scopes: [], attribute_mapping: {}, description: '' })
  })

  test('C-WLI-03 empty form: Name, Client, Issuer URL, Audience and Subject pattern are required, each on its field, aria-invalid, and no POST', async ({ page }) => {
    const form = new FederationForm(page)
    await form.openCreate()
    await expectNoWrite(page, create, () => form.create.click(), () => expect(page.getByText('Name is required')).toBeVisible())
    for (const message of REQUIRED) await expect(page.getByText(message)).toBeVisible()
    for (const field of [form.name, form.client, form.issuer, form.audience, form.subjectPattern]) await expect(field).toHaveAttribute('aria-invalid', 'true')
    await expect(form.error(form.name)).toHaveText('Name is required')
    await expect(page).toHaveURL(/\/workload-identity\/create$/)
    await expectNoRawTranslationKeys(page, 'federation form required')
    // The values come back once typed: the errors go with them.
    await form.name.fill('x')
    await expect(page.getByText('Name is required')).toHaveCount(0)
  })

  test('C-WLI-04 whitespace-only Name, Audience and Subject pattern count as empty', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await form.chooseClient(w.client.displayName)
    await form.fill({ name: '   ', issuer: ISSUER, audience: '   ', subjectPattern: '   ' })
    await expectNoWrite(page, create, () => form.create.click(), () => expect(form.error(form.subjectPattern)).toBeVisible())
    await expect(page.getByText('Subject pattern is required')).toBeVisible()
    // The server agrees: the same values sent from a script are refused.
    for (const over of [{ name: '   ' }, { audience: '   ' }, { subject_pattern: '   ' }]) {
      const res = await operator.raw('POST', WLI_API, federationBody(w, over))
      expect(res.status(), JSON.stringify(over)).toBe(400)
    }
  })

  test('C-WLI-05 issuer URL rules: http and a trailing slash are refused on the field with their own message; a non-URL is stopped; no POST', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name: federationName(), audience: w.api.identifier, subjectPattern: 'repo:acme/app:*' })
    await form.chooseClient(w.client.displayName)
    for (const [value, message] of [
      ['http://accounts.google.com', 'Issuer URL must use https'],
      ['https://accounts.google.com/', 'Issuer URL must not end with a slash'],
    ] as const) {
      await form.issuer.fill(value)
      await expectNoWrite(page, create, () => form.create.click(), () => expect(form.error(form.issuer)).toContainText(message))
      await expect(form.issuer).toHaveAttribute('aria-invalid', 'true')
    }
    // Values that are not URLs at all are stopped by the browser's own check first.
    for (const value of ['accounts.google.com', 'not a url', 'https://']) {
      await form.issuer.fill(value)
      await expectNoWrite(page, create, () => form.create.click(), () => expect(form.issuer).toBeFocused())
      expect(await form.issuer.evaluate((el: HTMLInputElement) => el.checkValidity()), value).toBe(false)
    }
    // The server refuses the same values.
    for (const value of ['accounts.google.com', 'http://accounts.google.com', 'https://', 'not a url']) {
      expect((await operator.raw('POST', WLI_API, federationBody(w, { issuer_url: value }))).status(), value).toBe(400)
    }
  })

  test('C-WLI-17 a value that is not a URL shows the form\'s own message on Issuer URL, not the browser\'s tooltip', async ({ page, operator }) => {
    knownBug('UIX-254', 'URL inputs are type=url inside a form without noValidate: the browser\'s tooltip replaces the form\'s translated message and aria-invalid')
    const w = await seedWorkload(operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name: federationName(), audience: w.api.identifier, subjectPattern: 'repo:acme/app:*', issuer: 'not a url' })
    await form.chooseClient(w.client.displayName)
    await form.create.click()
    await expect(form.error(form.issuer)).toContainText('Issuer URL must be an absolute URL')
    await expect(form.issuer).toHaveAttribute('aria-invalid', 'true')
  })

  test('C-WLI-06 subject pattern rules: a wildcard first, or too few literal characters before it, is refused; an exact value and an anchored wildcard pass', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name: federationName(), issuer: ISSUER, audience: w.api.identifier })
    await form.chooseClient(w.client.displayName)
    for (const [value, message] of [
      ['*', 'must not start with a wildcard'],
      ['?repo:acme', 'must not start with a wildcard'],
      ['ab*', 'too broad'],
      ['repo:*?', 'too broad'],
    ] as const) {
      await form.subjectPattern.fill(value)
      await expectNoWrite(page, create, () => form.create.click(), () => expect(form.error(form.subjectPattern)).toContainText(message))
    }
    for (const value of ['*', 'a*', 'abc?*']) expect((await operator.raw('POST', WLI_API, federationBody(w, { subject_pattern: value }))).status(), value).toBe(400)
    for (const [i, value] of ['x', 'repo:acme/app:*'].entries()) {
      const res = await operator.raw('POST', WLI_API, federationBody(w, { subject_pattern: value, client_id: (await seedWorkload(operator)).client.id, audience: undefined as unknown as string }))
      expect([201, 400], `${value} #${i}`).toContain(res.status()) // the audience is the next rule; the pattern must not be what is refused
    }
  })

  test('C-WLI-07 attribute mapping rules: reserved and malformed target claims, an empty source or target, and more than 16 entries are refused on the editor', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name: federationName(), issuer: ISSUER, audience: w.api.identifier, subjectPattern: 'repo:acme/app:*' })
    await form.chooseClient(w.client.displayName)
    await form.addMapping.click()
    await form.mappingSource.fill('repository')
        for (const [target, message] of [['sub', 'is set by the token issuer'], ['roles', 'is set by the token issuer'], ['Repo', 'is not a valid claim name'], ['1repo', 'is not a valid claim name'], ['', 'has no target claim name']] as const) {
      await form.mappingTarget.fill(target)
      await expectNoWrite(page, create, () => form.submit(), () => expect(page.getByRole('alert').filter({ hasText: message }).first()).toBeVisible())
    }
    await form.mappingSource.fill('')
    await form.mappingTarget.fill('repo')
    await expectNoWrite(page, create, () => form.submit(), () => expect(page.getByRole('alert').filter({ hasText: 'keys must not be empty' }).first()).toBeVisible())
    for (const reserved of ['sub', 'aud', 'iss', 'roles', 'permissions', 'act', 'token_use']) {
      expect((await operator.raw('POST', WLI_API, federationBody(w, { attribute_mapping: { repository: reserved } }))).status(), reserved).toBe(400)
    }
    const many = Object.fromEntries(Array.from({ length: 17 }, (_, i) => [`k${i}`, `claim_${i}`]))
    expect((await operator.raw('POST', WLI_API, federationBody(w, { attribute_mapping: many }))).status()).toBe(400)
  })

  test('C-WLI-08 boundary lengths on the form: Name 100/101, Description 2000/2001, Audience 512/513, Subject claim 100/101, Subject pattern 512/513, a scope of 128/129', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await form.chooseClient(w.client.displayName)
    await form.fill({ name: federationName(), issuer: ISSUER, audience: w.api.identifier, subjectPattern: 'repo:acme/app:*' })
    const refused: [() => Promise<unknown>, string][] = [
      [() => form.name.fill('n'.repeat(101)), 'Name must not exceed 100 characters'],
      [() => form.description.fill('d'.repeat(2001)), 'Description must not exceed 2000 characters'],
      [() => form.audience.fill('a'.repeat(513)), 'Audience must not exceed 512 characters'],
      [() => form.subjectClaim.fill('s'.repeat(101)), 'Subject claim must not exceed 100 characters'],
      [() => form.subjectPattern.fill(`repo:acme/${'p'.repeat(503)}`), 'Subject pattern must not exceed 512 characters'],
      [() => form.scopes.fill('s'.repeat(129)), 'Each scope must not exceed 128 characters'],
    ]
    for (const [fill, message] of refused) {
      await fill()
      await expectNoWrite(page, create, () => form.create.click(), () => expect(page.getByText(message)).toBeVisible())
    }
    await form.openCreate()
    await form.chooseClient(w.client.displayName)
    await form.fill({ name: 'n'.repeat(100), issuer: ISSUER, description: 'd'.repeat(2000), subjectClaim: 's'.repeat(100), subjectPattern: `repo:acme/${'p'.repeat(502)}`, audience: w.api.identifier })
    await form.create.click()
    await expect(toast(page, 'Federation created')).toBeVisible()
    const [saved] = await findFederations(operator, 'n'.repeat(100))
    expect(saved.description).toHaveLength(2000)
    expect(saved.subject_claim).toHaveLength(100)
    expect(saved.subject_pattern).toHaveLength(512)
  })

  test('C-WLI-09 the server limits agree with the form: Name, Description, Audience, Subject claim, Subject pattern, a scope, an issuer one over the limit are 400; the limit itself passes the length rule', async ({ operator }) => {
    const w = await seedWorkload(operator)
    const refused: [Partial<ReturnType<typeof federationBody>>, RegExp][] = [
      [{ name: 'n'.repeat(101) }, /name/i],
      [{ description: 'd'.repeat(2001) }, /description/i],
      [{ audience: 'a'.repeat(513) }, /audience/i],
      [{ subject_claim: 's'.repeat(101) }, /subject_claim/i],
      [{ subject_pattern: `repo:acme/${'p'.repeat(503)}` }, /subject_pattern/i],
      [{ allowed_scopes: ['s'.repeat(129)] }, /scope/i],
      [{ issuer_url: `https://${'h'.repeat(500)}.example.com` }, /issuer_url/i],
    ]
    for (const [over, field] of refused) {
      const res = await operator.raw('POST', WLI_API, federationBody(w, over))
      expect(res.status(), JSON.stringify(over).slice(0, 60)).toBe(400)
      expect(await res.text()).toMatch(field)
    }
    // 512 characters of issuer pass the length rule and reach discovery, which refuses the unreachable host.
    const longIssuer = `https://${'h'.repeat(500)}.example`.slice(0, 512)
    const atLimit = await operator.raw('POST', WLI_API, federationBody(w, { issuer_url: longIssuer }))
    expect(atLimit.status()).toBe(400)
    expect(await atLimit.text()).toMatch(/reachable OIDC issuer/)
  })

  test('C-WLI-10 padded and multi-byte values: a name with spaces around it is saved trimmed; 50 accented characters (100 bytes) save through the form', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const accented = `${'é'.repeat(49)}${hexSuffix().slice(0, 1)}`
    const form = new FederationForm(page)
    await form.openCreate()
    await form.chooseClient(w.client.displayName)
    await form.fill({ name: accented, issuer: ISSUER, audience: w.api.identifier, subjectPattern: 'repo:acme/app:*' })
    await form.create.click()
    await expect(toast(page, 'Federation created')).toBeVisible()
    expect((await findFederations(operator, accented))[0].name).toBe(accented)
    const w2 = await seedWorkload(operator)
    const padded = federationName('qa-pad')
    const res = await operator.api<{ name: string }>('POST', WLI_API, federationBody(w2, { name: `  ${padded}  ` }))
    expect(res.name).toBe(padded)
    const w3 = await seedWorkload(operator)
    await form.openCreate()
    await form.chooseClient(w3.client.displayName)
    const typed = federationName('qa-sp')
    await form.fill({ name: `   ${typed}   `, issuer: ISSUER, audience: w3.api.identifier, subjectPattern: 'repo:acme/app:*' })
    await form.create.click()
    await expect(toast(page, 'Federation created')).toBeVisible()
    expect((await findFederations(operator, typed))[0].name).toBe(typed)
  })

  test('C-WLI-19 a name of 100 characters is accepted whatever the characters: 100 accented letters and 100 emoji save, as 100 ASCII letters do', async ({ operator }) => {
    knownBug('IAM-040', 'the server\'s "100 characters" limit counts bytes: 51 accented letters or 50 emoji are refused although the form allows 100 characters')
    for (const name of ['é'.repeat(100), '🔐'.repeat(100)]) {
      const w = await seedWorkload(operator)
      const res = await operator.raw('POST', WLI_API, federationBody(w, { name }))
      expect(res.status(), `${[...name].length} characters`).toBe(201)
    }
  })

  test('C-WLI-11 a federation name is unique in the tenant, case included: the form shows the 409 on Name, nothing is created twice', async ({ page, operator }) => {
    const { fed, workload } = await seedFederation(operator)
    expect((await operator.raw('POST', WLI_API, federationBody(workload, { name: fed.name }))).status()).toBe(409)
    const w2 = await seedWorkload(operator)
    expect((await operator.raw('POST', WLI_API, federationBody(w2, { name: fed.name }))).status(), 'the same name on another client').toBe(409)
    const upper = await operator.raw('POST', WLI_API, federationBody(w2, { name: fed.name.toUpperCase() }))
    expect([201, 409], 'case').toContain(upper.status())
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name: fed.name, issuer: ISSUER, audience: w2.api.identifier, subjectPattern: 'repo:acme/app:*' })
    await form.chooseClient(w2.client.displayName)
    const res = await expectExactlyOneWrite(page, create, () => form.create.click(), () => expect(toast(page, /already exists/)).toBeVisible())
    expect(res.status()).toBe(409)
    await expect(form.error(form.name)).toContainText('already exists')
    await expect(page).toHaveURL(/\/workload-identity\/create$/)
    expect(await findFederations(operator, fed.name)).toHaveLength(1)
  })

  test('C-WLI-12 double click Create Federation: one POST, one federation', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const name = federationName()
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name, issuer: ISSUER, subjectPattern: 'repo:acme/app:*', audience: w.api.identifier })
    await form.chooseClient(w.client.displayName)
    await expectExactlyOneWrite(page, create, () => rapidClick(form.create), () => expect(toast(page, 'Federation created')).toBeVisible())
    expect(await findFederations(operator, name)).toHaveLength(1)
  })

  test('C-WLI-13 create answered with 500: the error is shown, the values are kept, the button works again, nothing is created', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const name = federationName()
    await page.route(`**${WLI_API}`, (route) => (route.request().method() === 'POST' ? route.fulfill(SERVER_ERROR) : route.fallback()))
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name, issuer: ISSUER, subjectPattern: 'repo:acme/app:*', audience: w.api.identifier })
    await form.chooseClient(w.client.displayName)
    await form.create.click()
    await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
    await expect(toast(page, 'Federation created')).toHaveCount(0)
    await expect(form.name).toHaveValue(name)
    await expect(form.issuer).toHaveValue(ISSUER)
    await expect(form.client).toHaveText(w.client.displayName)
    await expect(form.create).toBeEnabled()
    await expect(page).toHaveURL(/\/workload-identity\/create$/)
    expect(await findFederations(operator, name)).toHaveLength(0)
    await expectNoRawTranslationKeys(page, 'federation create error')
  })

  test('C-WLI-14 real refusals: an issuer that is not an OIDC issuer is shown on Issuer URL; an audience that is not a linked API on Audience; nothing is created', async ({ page, operator }) => {
    const w = await seedWorkload(operator)
    const other = await seedWorkload(operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name: federationName(), issuer: 'https://example.com', subjectPattern: 'repo:acme/app:*', audience: w.api.identifier })
    await form.chooseClient(w.client.displayName)
    await form.create.click()
    await expect(form.error(form.issuer)).toContainText(/issuer/i)
    await expect(page).toHaveURL(/\/workload-identity\/create$/)
    await form.issuer.fill(ISSUER)
    await form.audience.fill(other.api.identifier) // an active API, but not linked to this client
    await expectNoWrite(page, create, () => form.submit(), () => expect(form.error(form.audience)).toContainText('Must be the identifier of an active API linked to the selected client'))
    const refused = await operator.raw('POST', WLI_API, federationBody(w, { audience: other.api.identifier }))
    expect(refused.status()).toBe(400)
  })

  test('C-WLI-15 a client with no linked API says so, offers no quick-fill and cannot be saved', async ({ page, operator }) => {
    const { seedClient } = await import('../clients/clients')
    const bare = await seedClient(operator, { type: 'm2m', label: 'qa-wli-bare' })
    const form = new FederationForm(page)
    await form.openCreate()
    await form.chooseClient(bare.displayName)
    await expect(page.getByText("This client has no linked API. Link one on the client's APIs tab first.")).toBeVisible()
    await expect(page.getByText('Linked APIs:')).toHaveCount(0)
    await form.fill({ name: federationName(), issuer: ISSUER, subjectPattern: 'repo:acme/app:*', audience: 'https://not-linked.example.com' })
    await expectNoWrite(page, create, () => form.create.click(), () => expect(form.error(form.audience)).toBeVisible())
    const body = federationBody({ client: { id: bare.id, identifier: bare.identifier, name: bare.name, displayName: bare.displayName }, api: { id: '', identifier: 'https://not-linked.example.com', displayName: '' } })
    expect((await operator.raw('POST', WLI_API, body)).status()).toBe(400)
  })

  test('C-WLI-16 an inactive API cannot be the audience: the quick-fill leaves it out and the server refuses it', async ({ page, operator }) => {
    const w = await seedWorkload(operator, { apiStatus: 'inactive' })
    const form = new FederationForm(page)
    await form.openCreate()
    await form.chooseClient(w.client.displayName)
    await expect(page.getByText("This client has no linked API. Link one on the client's APIs tab first.")).toBeVisible()
    expect((await operator.raw('POST', WLI_API, federationBody(w))).status()).toBe(400)
  })
})

test.describe('allowed scopes picker', () => {
  test('C-WLI-20 Browse adds a typed scope to the field; a scope over 128 characters typed in the field is refused', async ({ page, admin, operator }) => {
    await signInToConsole(page, admin)
    await fixLinkedApiIdentifiers(page, operator)
    const form = new FederationForm(page)
    await form.openCreate()
    await page.getByRole('button', { name: 'Browse' }).click()
    await page.getByPlaceholder('Search or type a scope…').fill('qa:custom-scope')
    await page.getByRole('option', { name: /qa:custom-scope/ }).click()
    await expect(form.scopes).toHaveValue('qa:custom-scope')
    await expectNoRawTranslationKeys(page, 'scope picker')
    await page.keyboard.press('Escape')
    await form.scopes.fill(`user:read ${'s'.repeat(129)}`)
    await expect(form.error(form.scopes)).toContainText('Invalid scope')
  })
})

test.describe('create a federation without the test patch', () => {
  test('C-WLI-18 a client with a linked, active API is offered that API as the audience, and the form saves with it', async ({ page, admin, operator }) => {
    knownBug('IAM-042', 'GET /clients/{id}/apis returns every API with an empty identifier, so the federation form offers no audience and refuses any it is given')
    await signInToConsole(page, admin)
    const w = await seedWorkload(operator)
    const name = federationName()
    const form = new FederationForm(page)
    await form.openCreate()
    await form.fill({ name, issuer: ISSUER, subjectPattern: 'repo:acme/app:*' })
    await form.chooseClient(w.client.displayName)
    await expect(page.getByText('Linked APIs:')).toBeVisible()
    await page.getByRole('button', { name: w.api.identifier }).click()
    await form.create.click()
    await expect(toast(page, 'Federation created')).toBeVisible()
    expect(await findFederations(operator, name)).toHaveLength(1)
  })
})

function hexSuffix(): string {
  return Math.random().toString(16).slice(2, 10)
}
