import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite } from '../../../lib/qa/writes'
import { IDENTITY } from '../../../lib/stack'
import { signInToIdentity } from '../account/account'
import { CIBA_GRANT, createClient, pollCiba, startCiba, pageForm } from './consent'

// Identity › Consent and grants › CIBA approval at /ciba?auth_req_id= (poll
// mode; docs/qa/README.md I-CON; inventory §29).

const APPROVE = { method: 'POST', path: '/api/v1/oauth/ciba/approve' } as const
const DECIDE = { method: 'POST', path: /^\/api\/v1\/oauth\/ciba\/(approve|deny)$/ } as const
// The hosted login's copyright footer fails contrast on every LoginLayout screen: UIX-245.
const LOGIN_FOOTER = { exclude: ['.text-muted-foreground\\/70'] }

test.describe('CIBA approval', () => {
  test.describe.configure({ timeout: 60_000 })

  test('I-CON-41 the user approves the request they were sent and the client polls for tokens', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-ciba' })
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    const request = await startCiba(client.clientId, user.email, 'Code 7391')
    expect((await pollCiba(client.clientId, request.authReqId)).body.error).toBe('authorization_pending')

    await signInToIdentity(page, user)
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await expect(page.getByRole('heading', { name: `Confirm sign in to ${client.displayName}` })).toBeVisible()
    await page.getByRole('button', { name: 'Approve' }).click()
    await expect(page.getByRole('heading', { name: 'Request approved' })).toBeVisible()
    await expect
      .poll(async () => (await pollCiba(client.clientId, request.authReqId)).body.access_token !== undefined, { timeout: 30_000, intervals: [5_500] })
      .toBe(true)
  })

  test('I-CON-42 Deny: the client is told access_denied and the page says Request denied', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-ciba' })
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    const request = await startCiba(client.clientId, user.email)
    await signInToIdentity(page, user)
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await page.getByRole('button', { name: 'Deny' }).click()
    await expect(page.getByRole('heading', { name: 'Request denied' })).toBeVisible()
    const polled = await pollCiba(client.clientId, request.authReqId)
    expect(polled.status).toBe(400)
    expect(polled.body.error).toBe('access_denied')
  })

  test('I-CON-43 a missing, unknown or already decided request shows why and offers no decision', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-ciba' })
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    await signInToIdentity(page, user)
    await page.goto('/ciba')
    await expect(page.getByRole('alert')).toHaveText('Authentication request is missing.')
    await expect(page.getByRole('button', { name: 'Approve' })).toBeDisabled()

    await page.goto('/ciba?auth_req_id=does-not-exist')
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Approve' })).toBeDisabled()

    const request = await startCiba(client.clientId, user.email)
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await page.getByRole('button', { name: 'Approve' }).click()
    await expect(page.getByRole('heading', { name: 'Request approved' })).toBeVisible()
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Approve' })).toBeDisabled()
    for (const path of ['/api/v1/oauth/ciba/approve', '/api/v1/oauth/ciba/deny']) {
      const again = await pageForm(page, path, { auth_req_id: request.authReqId })
      expect(again.status, path).toBeGreaterThanOrEqual(400)
      expect(again.status, path).toBeLessThan(500)
    }
  })

  test('I-CON-44 the binding message shown is the server\'s record, never the URL\'s', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-ciba' })
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    const request = await startCiba(client.clientId, user.email, 'Code 7391')
    await signInToIdentity(page, user)
    await page.goto(`/ciba?auth_req_id=${request.authReqId}&binding_message=${encodeURIComponent('Pay the attacker')}`)
    await expect(page.getByText('Code 7391')).toBeVisible()
    await expect(page.getByText('Pay the attacker')).toHaveCount(0)
  })

  test('I-CON-15 F double click Approve sends exactly one approval', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-ciba' })
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    const request = await startCiba(client.clientId, user.email)
    await signInToIdentity(page, user)
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await expect(page.getByRole('button', { name: 'Approve' })).toBeEnabled()
    const response = await expectExactlyOneWrite(page, APPROVE, () => page.getByRole('button', { name: 'Approve' }).dblclick(), () =>
      expect(page.getByRole('heading', { name: 'Request approved' })).toBeVisible(),
    )
    expect(response.ok()).toBe(true)
  })

  test('I-CON-19 G a 500 on approve shows the reason, keeps the page decidable and claims no success', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-ciba' })
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    const request = await startCiba(client.clientId, user.email)
    await signInToIdentity(page, user)
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await expect(page.getByRole('button', { name: 'Approve' })).toBeEnabled()
    await page.route('**/api/v1/oauth/ciba/approve', (route) =>
      route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Approval store unavailable' }) }),
    )
    await page.getByRole('button', { name: 'Approve' }).click()
    await expect(page.getByRole('alert')).toHaveText('Approval store unavailable')
    await expect(page.getByRole('heading', { name: 'Request approved' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Approve' })).toBeEnabled()
    expect((await pollCiba(client.clientId, request.authReqId)).body.error).toBe('authorization_pending')
  })

  test('I-CON-20 I only the user the request was sent to can see or decide it', async ({ page, browser, operator, readyUser }) => {
    const [alice, bob] = [await readyUser({ label: 'qa-ciba-a' }), await readyUser({ label: 'qa-ciba-b' })]
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    const request = await startCiba(client.clientId, alice.email, 'Code 1234')

    const bobContext = await browser.newContext({ ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': '10.201.7.11' } })
    try {
      const bobPage = await bobContext.newPage()
      await signInToIdentity(bobPage, bob)
      await bobPage.goto(`/ciba?auth_req_id=${request.authReqId}`)
      await expect(bobPage.getByRole('alert')).toBeVisible()
      await expect(bobPage.getByText('Code 1234')).toHaveCount(0)
      await expect(bobPage.getByRole('button', { name: 'Approve' })).toBeDisabled()
      for (const path of ['/api/v1/oauth/ciba/approve', '/api/v1/oauth/ciba/deny']) {
        const res = await pageForm(bobPage, path, { auth_req_id: request.authReqId })
        expect(res.status, path).toBe(400)
        // The same answer as an unknown request: no oracle for other people's request ids.
        expect(JSON.stringify(res.body)).toContain('auth_req_id not found')
      }
    } finally {
      await bobContext.close()
    }
    // Still pending for Alice.
    expect((await pollCiba(client.clientId, request.authReqId)).body.error).toBe('authorization_pending')
    await signInToIdentity(page, alice)
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await expect(page.getByText('Code 1234')).toBeVisible()
  })

  test('I-CON-21 J reload keeps the pending request and decides nothing', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-ciba' })
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    const request = await startCiba(client.clientId, user.email, 'Code 5555')
    await signInToIdentity(page, user)
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await expect(page.getByText('Code 5555')).toBeVisible()
    await expectNoWrite(page, DECIDE, () => page.reload(), () => expect(page.getByText('Code 5555')).toBeVisible())
    await expect(page.getByRole('button', { name: 'Approve' })).toBeEnabled()
    expect((await pollCiba(client.clientId, request.authReqId)).body.error).toBe('authorization_pending')
  })

  test('I-CON-24 K keyboard only: Tab to Approve and press Enter; axe on the request, error and result', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-ciba' })
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    const request = await startCiba(client.clientId, user.email, 'Code 8080')
    await signInToIdentity(page, user)
    await page.goto('/ciba')
    await expect(page.getByRole('alert')).toBeVisible()
    await expectAccessible(page, 'ciba: missing request', LOGIN_FOOTER)

    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    const approve = page.getByRole('button', { name: 'Approve' })
    await expect(approve).toBeEnabled()
    await expectAccessible(page, 'ciba: request', LOGIN_FOOTER)
    for (let i = 0; i < 12 && !(await approve.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(approve).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: 'Request approved' })).toBeVisible()
    await expectAccessible(page, 'ciba: approved', LOGIN_FOOTER)
  })

  test('I-CON-40 L no raw translation key on the CIBA request, error and result states', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-ciba' })
    const client = await createClient(operator, { grantTypes: [CIBA_GRANT] })
    const request = await startCiba(client.clientId, user.email, 'Code 9090')
    await signInToIdentity(page, user)
    await page.goto('/ciba')
    await expect(page.getByRole('alert')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'ciba: missing')
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await expect(page.getByText('Code 9090')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'ciba: request')
    await page.getByRole('button', { name: 'Deny' }).click()
    await expect(page.getByRole('heading', { name: 'Request denied' })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'ciba: denied')
    await page.goto(`/ciba?auth_req_id=${request.authReqId}`)
    await expect(page.getByRole('alert')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'ciba: no longer pending')
  })

  test('I-CON-47 a signed-out visit to /ciba asks for a sign-in first', async ({ page }) => {
    await page.goto('/ciba?auth_req_id=abc')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
  })
})
