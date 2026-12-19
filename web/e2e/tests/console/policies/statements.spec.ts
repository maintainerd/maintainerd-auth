import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
import { expectNoWrite } from '../../../lib/qa/writes'
import { DOC, findPolicies, getPolicy, PolicyForm, policyName, seedPolicy, type PolicyDoc } from './policies'

// Console › Policies › the document editor and the server's document rules
// (docs/qa/README.md, console/policies C-POL-20…29). The console builds the
// document from the form, so the rules the form cannot produce (invalid JSON
// shape, unknown effect, malformed MRNs …) are driven through the API with the
// payloads a crafted client would send.

const CREATE = { method: 'POST', path: '/api/v1/policies' } as const

test.describe.configure({ timeout: 90_000 })

const stmt = (over: Record<string, unknown> = {}) => ({ effect: 'allow', action: ['user:read'], resource: ['auth:*'], ...over })
const doc = (...statement: Record<string, unknown>[]) => ({ version: 'v1', statement })

test.describe('policy statement editor', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-POL-20 add and remove statements, resources and actions: Remove only offered while more than one remains', async ({ page }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    await expect(form.removeStatement).toHaveCount(0)
    await form.addStatement.click()
    await expect(form.sids).toHaveCount(2)
    await expect(form.removeStatement).toHaveCount(2)
    await form.removeStatement.first().click()
    await expect(form.sids).toHaveCount(1)
    await expect(form.removeStatement).toHaveCount(0)

    // Entries: a second resource and action each offer a remove button next to them.
    await page.getByRole('button', { name: 'Add Resource' }).click()
    await page.getByRole('button', { name: 'Add Action' }).click()
    await expect(form.resources).toHaveCount(2)
    await expect(form.actions).toHaveCount(2)
    await form.resources.nth(1).fill('auth:users')
    await form.resources.nth(1).locator('xpath=following-sibling::button').click()
    await form.actions.nth(1).locator('xpath=following-sibling::button').click()
    await expect(form.resources).toHaveCount(1)
    await expect(form.actions).toHaveCount(1)
    await expect(form.resources.locator('xpath=following-sibling::button')).toHaveCount(0)
  })

  test('C-POL-21 the effect select offers Allow and Deny, and Deny is what is saved', async ({ page, operator }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    await form.effects.first().click()
    await expect(page.getByRole('option')).toHaveText(['Allow', 'Deny'])
    await page.keyboard.press('Escape')
    const name = policyName('qa-deny')
    await form.fillValid(name, [{ effect: 'deny', resource: ['auth:*'], action: ['user:delete'] }])
    await form.create.click()
    await expect(toast(page, 'Policy created successfully')).toBeVisible()
    const [saved] = await findPolicies(operator, name)
    expect((await getPolicy(operator, saved.policy_id)).document.statement[0].effect).toBe('deny')
  })

  test('C-POL-22 the statement id is optional: left blank it is omitted from the saved document, not saved as ""', async ({ page, operator }) => {
    const form = new PolicyForm(page)
    await form.openCreate()
    const name = policyName('qa-nosid')
    await form.fillValid(name)
    await form.create.click()
    await expect(toast(page, 'Policy created successfully')).toBeVisible()
    const [saved] = await findPolicies(operator, name)
    expect((await getPolicy(operator, saved.policy_id)).document.statement[0]).not.toHaveProperty('sid')
  })

  test('C-POL-23 a statement with several resources and actions renders every entry in the editor after a reload of the edit form', async ({ page, operator }) => {
    const created = await seedPolicy(operator, {
      document: doc(stmt({ sid: 'Multi', action: ['user:read', 'role:read', 'client:read'], resource: ['auth:*', 'auth:users'] }), stmt({ effect: 'deny', action: ['user:delete'] })) as unknown as PolicyDoc,
    })
    const form = new PolicyForm(page)
    await form.openEdit(created.id)
    await expect(form.sids).toHaveCount(2)
    await expect(form.sids.first()).toHaveValue('Multi')
    await expect(form.resources).toHaveCount(3)
    await expect(form.actions).toHaveCount(4)
    await expect(form.effects.nth(1)).toHaveText('Deny')
  })
})

test.describe('server document validation (API)', () => {
  const EMPTY = 'IAM-037'
  const rejected: { key: string; document: unknown; message: RegExp; bug?: string }[] = [
    { key: 'unknown effect', document: doc(stmt({ effect: 'maybe' })), message: /effect must be 'allow' or 'deny'/ },
    { key: 'missing effect', document: doc(stmt({ effect: '' })), message: /effect is required/ },
    { key: 'empty actions', document: doc(stmt({ action: [] })), message: /at least one action/ },
    { key: 'empty action string', document: doc(stmt({ action: [''] })), message: /non-empty name without spaces/, bug: EMPTY },
    { key: 'empty resource string', document: doc(stmt({ resource: [''] })), message: /resource/, bug: EMPTY },
    { key: 'action with a space', document: doc(stmt({ action: ['user read'] })), message: /without spaces/ },
    { key: 'empty resources', document: doc(stmt({ resource: [] })), message: /at least one resource/ },
    { key: 'malformed MRN (too few parts)', document: doc(stmt({ resource: ['mrn:storage:acme'] })), message: /not a valid MRN pattern/ },
    { key: 'malformed MRN (empty segment name)', document: doc(stmt({ resource: ['mrn:::'] })), message: /not a valid MRN pattern/ },
    { key: 'wrong document version', document: { version: 'v2', statement: [stmt()] }, message: /version must be "v1"/ },
    { key: 'missing document version', document: { statement: [stmt()] }, message: /version/ },
    { key: 'no statements', document: doc(), message: /at least one 'statement'/ },
    { key: 'unknown key (condition)', document: doc(stmt({ condition: { ip: '1.1.1.1' } })), message: /unknown field "condition"/ },
    { key: 'unknown top-level key', document: { version: 'v1', statement: [stmt()], principal: '*' }, message: /unknown field "principal"/ },
    { key: 'JSON that is not an object', document: 'not a document', message: /valid JSON/ },
    { key: 'JSON array', document: [stmt()], message: /valid JSON/ },
    { key: 'statement id with a space', document: doc(stmt({ sid: 'bad sid' })), message: /sid may contain only/ },
    { key: 'statement id of 129 characters', document: doc(stmt({ sid: 's'.repeat(129) })), message: /sid must be at most 128/ },
    { key: '101 statements', document: doc(...Array.from({ length: 101 }, () => stmt())), message: /between 1 and 100 statements/ },
    { key: '101 actions', document: doc(stmt({ action: Array.from({ length: 101 }, (_, i) => `a:b${i}`) })), message: /between 1 and 100 actions/ },
    { key: 'a document over 64 KiB', document: doc(stmt({ resource: Array.from({ length: 100 }, (_, i) => `legacy-${i}-${'x'.repeat(700)}`) })), message: /at most 65536 bytes/ },
  ]

  for (const [i, c] of rejected.entries()) {
    test(`C-POL-24.${String(i + 1).padStart(2, '0')} create refuses ${c.key} with a 400 and its reason; nothing is saved`, async ({ operator }) => {
      if (c.bug) knownBug(c.bug, 'the server stores a statement whose action or resource is an empty string')
      const name = policyName('qa-bad')
      const res = await operator.raw('POST', '/api/v1/policies', { name, version: 'v1', status: 'active', document: c.document })
      expect(res.status()).toBe(400)
      expect(JSON.stringify(await res.json()).replace(/\\"/g, '"')).toMatch(c.message)
      expect(await findPolicies(operator, name)).toHaveLength(0)
    })
  }

  test('C-POL-25 the same rules apply to an update: a bad document is refused and the policy and its history stay as they were', async ({ operator }) => {
    const created = await seedPolicy(operator)
    for (const c of rejected.filter((r) => !r.bug).slice(0, 8)) {
      const res = await operator.raw('PUT', `/api/v1/policies/${created.id}`, { name: created.name, version: 'v1', status: 'active', document: c.document })
      expect(res.status(), c.key).toBe(400)
      expect(JSON.stringify(await res.json()).replace(/\\"/g, '"'), c.key).toMatch(c.message)
    }
    expect((await getPolicy(operator, created.id)).document).toEqual(DOC)
    const history = await operator.api<{ rows: unknown[] }>('GET', `/api/v1/policies/${created.id}/history`)
    expect(history.rows).toHaveLength(0)
  })

  test('C-POL-26 100 statements, 100 actions and a 128 character statement id are accepted', async ({ operator }) => {
    const name = policyName('qa-max')
    const document = doc(...Array.from({ length: 99 }, () => stmt()), stmt({ sid: 's'.repeat(128), action: Array.from({ length: 100 }, (_, i) => `a:b${i}`) }))
    const res = await operator.raw('POST', '/api/v1/policies', { name, version: 'v1', status: 'active', document })
    expect(res.status()).toBe(201)
    const [saved] = await findPolicies(operator, name)
    expect((await getPolicy(operator, saved.policy_id)).document.statement).toHaveLength(100)
  })

  test('C-POL-27 name, version, status and description rules hold on the API: each failing field is named in one 400', async ({ operator }) => {
    const res = await operator.raw('POST', '/api/v1/policies', { name: 'Bad Name', version: '', status: 'maybe', description: 'd'.repeat(501), document: DOC })
    expect(res.status()).toBe(400)
    const details = ((await res.json()) as { details: Record<string, string> }).details
    expect(Object.keys(details).sort()).toEqual(['description', 'name', 'status', 'version'])
    const ver = await operator.raw('POST', '/api/v1/policies', { name: policyName(), version: 'v'.repeat(21), status: 'active', document: DOC })
    expect(ver.status()).toBe(400)
  })

  test('C-POL-27.1 a whitespace-only version is refused with a 400 on create and update, not a 500', async ({ operator }) => {
    knownBug('IAM-039', 'a whitespace-only version passes validation and fails the table check: the API answers 500')
    const created = await seedPolicy(operator)
    const post = await operator.raw('POST', '/api/v1/policies', { name: policyName(), version: '   ', status: 'active', document: DOC })
    const put = await operator.raw('PUT', `/api/v1/policies/${created.id}`, { name: created.name, version: '   ', status: 'active', document: DOC })
    expect([post.status(), put.status()]).toEqual([400, 400])
  })

  test('C-POL-28 multi-byte text counts as characters: a 500 character description of é is accepted', async ({ operator }) => {
    knownBug('IAM-040', 'the server counts bytes, so a description within 500 characters but over 500 bytes is refused')
    const res = await operator.raw('POST', '/api/v1/policies', { name: policyName('qa-utf'), version: 'v1', status: 'active', description: 'é'.repeat(500), document: DOC })
    expect(res.status()).toBe(201)
  })

  test('C-POL-29 the editor sends no request for a statement it can see is invalid, and the API is the only place a malformed MRN is caught', async ({ page, admin, operator }) => {
    await signInToConsole(page, admin)
    const form = new PolicyForm(page)
    await form.openCreate()
    await form.fillValid(policyName('qa-novalid'), [{ effect: 'allow', resource: ['auth:*'], action: [''] }])
    await expectNoWrite(page, CREATE, () => form.create.click(), () => expect(form.summary).toBeVisible())
    expect(await operator.raw('GET', '/api/v1/policies?page=1&limit=1').then((r) => r.status())).toBe(200)
  })
})
