import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite } from '../../../lib/qa/writes'
import { IDENTITY } from '../../../lib/stack'
import { signInToIdentity } from '../account/account'
import { createClient, DEVICE_GRANT, pollDevice, startDevice, pageForm } from './consent'

// Identity › Consent and grants › device authorization (RFC 8628 user-code
// entry at /device; docs/qa/README.md I-CON; inventory §29).

const APPROVE = { method: 'POST', path: '/api/v1/oauth/device' } as const
const INVALID = 'This code is not valid or has expired. Check the code on your device.'
// The hosted login's copyright footer fails contrast on every LoginLayout screen: UIX-245.
const LOGIN_FOOTER = { exclude: ['.text-muted-foreground\\/70'] }

test.describe('device authorization', () => {
  test.describe.configure({ timeout: 60_000 })

  test('I-CON-02 B an empty or whitespace-only code asks for the code and sends no lookup', async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-dev' }))
    await page.goto('/device')
    const box = page.getByRole('textbox', { name: 'User code' })
    await expect(box).toBeVisible()
    const lookups: string[] = []
    page.on('request', (r) => {
      if (new URL(r.url()).pathname === '/api/v1/oauth/device/lookup') lookups.push(r.url())
    })
    const alert = page.getByRole('alert')
    for (const value of ['', '   ']) {
      await box.fill(value)
      await page.getByRole('button', { name: 'Continue' }).click()
      await expect(alert).toContainText('Enter the code shown on your device.')
      await expect(page.getByRole('button', { name: 'Continue' })).toBeEnabled()
    }
    expect(lookups, 'no lookup may leave the browser').toEqual([])
  })

  test('I-CON-03 C a code the server does not know is refused with the reason; typing is upper-cased; spaces around a real code are trimmed', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, user)
    await page.goto('/device')
    const box = page.getByRole('textbox', { name: 'User code' })
    await box.fill('nope-nope')
    await expect(box).toHaveValue('NOPE-NOPE')
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(page.getByRole('alert')).toBeVisible()

    await box.fill(`  ${device.userCode.toLowerCase()}  `)
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(page.getByRole('heading', { name: `Authorize ${client.displayName}` })).toBeVisible()
    await expect(page.getByText(device.userCode, { exact: true })).toBeVisible()
  })

  test('I-CON-04 D code lengths and characters: 1, 100 and 300 characters, unicode and markup are refused cleanly, never a 5xx', async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-dev' }))
    await page.goto('/device')
    const box = page.getByRole('textbox', { name: 'User code' })
    const statuses: number[] = []
    page.on('response', (r) => {
      if (new URL(r.url()).pathname === '/api/v1/oauth/device/lookup') statuses.push(r.status())
    })
    const values = ['A', 'ABCD-EFGH'.repeat(11).slice(0, 100), 'Z'.repeat(300), 'ÅÄÖ-日本語', '<b>x</b>', "A'--"]
    for (const [i, value] of values.entries()) {
      await box.fill(value)
      await page.getByRole('button', { name: 'Continue' }).click()
      await expect.poll(() => statuses.length, { message: `lookup of ${JSON.stringify(value)}` }).toBe(i + 1)
      await expect(page.getByRole('alert')).toBeVisible()
    }
    expect(statuses.filter((s) => s >= 500)).toEqual([])
  })

  test('I-CON-34 a user code reviewed and approved lets the device poll for tokens', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId, 'openid profile email')
    await signInToIdentity(page, user)
    await page.goto('/device')
    await page.getByRole('textbox', { name: 'User code' }).fill(device.userCode)
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(page.getByRole('heading', { name: `Authorize ${client.displayName}` })).toBeVisible()
    await expect(page.getByText(`${client.displayName} will be able to:`)).toBeVisible()
    await expect(page.getByRole('list', { name: 'Requested access' }).getByRole('listitem')).toHaveCount(3)
    // Reviewing is not approving.
    expect((await pollDevice(client.clientId, device.deviceCode)).body.error).toBe('authorization_pending')

    await page.getByRole('button', { name: 'Approve' }).click()
    await expect(page.getByRole('heading', { name: 'Device approved' })).toBeVisible()
    // The previous poll was seconds ago: wait out the interval through the server's own slow_down answer.
    await expect
      .poll(async () => (await pollDevice(client.clientId, device.deviceCode)).body.access_token !== undefined, { timeout: 30_000, intervals: [5_500] })
      .toBe(true)
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login-success`))
  })

  test('I-CON-35 Deny: the device is told access_denied with HTTP 400 and the page says Device denied', async ({ page, operator, readyUser }) => {
    knownBug('OAU-044', 'a denied device_code poll answers 403, RFC 8628 §3.5 and RFC 6749 §5.2 say 400')
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, user)
    await page.goto(`/device?user_code=${device.userCode}`)
    await expect(page.getByRole('heading', { name: `Authorize ${client.displayName}` })).toBeVisible()
    await page.getByRole('button', { name: 'Deny' }).click()
    await expect(page.getByRole('heading', { name: 'Device denied' })).toBeVisible()
    const polled = await pollDevice(client.clientId, device.deviceCode)
    expect(polled.body.error).toBe('access_denied')
    // RFC 8628 §3.5 / RFC 6749 §5.2: a token error answers 400.
    expect(polled.status).toBe(400)
  })

  test('I-CON-36 polling: authorization_pending first, slow_down when the device polls inside its interval', async ({ operator }) => {
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    const first = await pollDevice(client.clientId, device.deviceCode)
    expect(first.status).toBe(400)
    expect(first.body.error).toBe('authorization_pending')
    const second = await pollDevice(client.clientId, device.deviceCode)
    expect(second.status).toBe(400)
    expect(second.body.error).toBe('slow_down')
    // Another client's device code is not this client's.
    const other = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const foreign = await pollDevice(other.clientId, device.deviceCode)
    expect(foreign.status).toBe(400)
    expect(foreign.body.error).toBe('invalid_grant')
    const unknown = await pollDevice(client.clientId, 'not-a-device-code')
    expect(unknown.body.error).toBe('invalid_grant')
  })

  test('I-CON-37 "Use a different code" goes back to the entry form', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, user)
    await page.goto(`/device?user_code=${device.userCode}`)
    await page.getByRole('button', { name: 'Use a different code' }).click()
    await expect(page.getByRole('textbox', { name: 'User code' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Approve' })).toHaveCount(0)
    // Nothing was decided.
    expect((await pollDevice(client.clientId, device.deviceCode)).body.error).toBe('authorization_pending')
  })

  test('I-CON-38 a code that was approved cannot be approved or denied again', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, user)
    await page.goto(`/device?user_code=${device.userCode}`)
    await page.getByRole('button', { name: 'Approve' }).click()
    await expect(page.getByRole('heading', { name: 'Device approved' })).toBeVisible()
    for (const path of ['/api/v1/oauth/device', '/api/v1/oauth/device/deny']) {
      const again = await pageForm(page, path, { user_code: device.userCode })
      expect(again.status, path).toBeGreaterThanOrEqual(400)
      expect(again.status, path).toBeLessThan(500)
    }
    await page.goto(`/device?user_code=${device.userCode}`)
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Approve' })).toHaveCount(0)
  })

  test('I-CON-14 F double click Approve sends exactly one approval', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, user)
    await page.goto(`/device?user_code=${device.userCode}`)
    await expect(page.getByRole('button', { name: 'Approve' })).toBeEnabled()
    const response = await expectExactlyOneWrite(page, APPROVE, () => page.getByRole('button', { name: 'Approve' }).dblclick(), () =>
      expect(page.getByRole('heading', { name: 'Device approved' })).toBeVisible(),
    )
    expect(response.ok()).toBe(true)
  })

  test('I-CON-18 G a 500 on approve or lookup shows the reason, keeps the code and claims no success', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, user)
    await page.route('**/api/v1/oauth/device/lookup*', (route) =>
      route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Device registry unavailable' }) }),
    )
    await page.goto('/device')
    await page.getByRole('textbox', { name: 'User code' }).fill(device.userCode)
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(page.getByRole('alert')).toHaveText('Device registry unavailable')
    await expect(page.getByRole('textbox', { name: 'User code' })).toHaveValue(device.userCode)
    await page.unroute('**/api/v1/oauth/device/lookup*')

    await page.route('**/api/v1/oauth/device', (route) =>
      route.request().method() === 'POST'
        ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Approval store unavailable' }) })
        : route.fallback(),
    )
    await page.getByRole('button', { name: 'Continue' }).click()
    await page.getByRole('button', { name: 'Approve' }).click()
    await expect(page.getByRole('alert')).toHaveText('Approval store unavailable')
    await expect(page.getByRole('heading', { name: 'Device approved' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Approve' })).toBeEnabled()
    expect((await pollDevice(client.clientId, device.deviceCode)).body.error).toBe('authorization_pending')
  })

  test('I-CON-39 I the person who approved a code owns the approval: another person cannot decide it afterwards', async ({ page, browser, operator, readyUser }) => {
    const [alice, bob] = [await readyUser({ label: 'qa-dev-a' }), await readyUser({ label: 'qa-dev-b' })]
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, alice)
    await page.goto(`/device?user_code=${device.userCode}`)
    await page.getByRole('button', { name: 'Approve' }).click()
    await expect(page.getByRole('heading', { name: 'Device approved' })).toBeVisible()

    const bobContext = await browser.newContext({ ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': '10.201.7.10' } })
    try {
      const bobPage = await bobContext.newPage()
      await signInToIdentity(bobPage, bob)
      for (const path of ['/api/v1/oauth/device', '/api/v1/oauth/device/deny']) {
        const res = await pageForm(bobPage, path, { user_code: device.userCode })
        expect(res.status, path).toBeGreaterThanOrEqual(400)
        expect(res.status, path).toBeLessThan(500)
      }
      const lookup = await pageFetch(bobPage, 'GET', `/api/v1/oauth/device/lookup?user_code=${device.userCode}`)
      expect(lookup.status).toBeGreaterThanOrEqual(400)
    } finally {
      await bobContext.close()
    }
    // The token is still Alice's, minted once.
    await expect
      .poll(async () => (await pollDevice(client.clientId, device.deviceCode)).body.access_token !== undefined, { timeout: 30_000, intervals: [5_500] })
      .toBe(true)
  })

  test('I-CON-22 J reload on the review step keeps the code and decides nothing; the link form prefilled the code', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, user)
    await page.goto(`/device?user_code=${device.userCode}`)
    await expect(page.getByRole('heading', { name: `Authorize ${client.displayName}` })).toBeVisible()
    await expectNoWrite(page, { method: 'POST', path: /\/api\/v1\/oauth\/device(\/deny)?$/ }, () => page.reload(), () =>
      expect(page.getByRole('heading', { name: `Authorize ${client.displayName}` })).toBeVisible(),
    )
    expect((await pollDevice(client.clientId, device.deviceCode)).body.error).toBe('authorization_pending')

    // Typed codes live only in the page: a reload on the bare entry form starts over, empty.
    await page.goto('/device')
    await page.getByRole('textbox', { name: 'User code' }).fill(device.userCode)
    await page.reload()
    await expect(page.getByRole('textbox', { name: 'User code' })).toHaveValue('')
  })

  test('I-CON-23 K keyboard only: type the code, Enter, Tab to Approve; axe on each step', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, user)
    await page.goto('/device')
    const box = page.getByRole('textbox', { name: 'User code' })
    await expect(box).toBeVisible()
    await expectAccessible(page, 'device: entry', LOGIN_FOOTER)
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expectAccessible(page, 'device: entry with error', LOGIN_FOOTER)

    await box.focus()
    await page.keyboard.press('ControlOrMeta+A')
    await page.keyboard.type(device.userCode)
    await page.keyboard.press('Enter')
    const approve = page.getByRole('button', { name: 'Approve' })
    await expect(approve).toBeVisible()
    await expectAccessible(page, 'device: review', LOGIN_FOOTER)
    for (let i = 0; i < 12 && !(await approve.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
    await expect(approve).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: 'Device approved' })).toBeVisible()
    await expectAccessible(page, 'device: approved', LOGIN_FOOTER)
  })

  test('I-CON-33 L no raw translation key on the device entry, review, result and error states', async ({ page, operator, readyUser }) => {
    const user = await readyUser({ label: 'qa-dev' })
    const client = await createClient(operator, { grantTypes: [DEVICE_GRANT] })
    const device = await startDevice(client.clientId)
    await signInToIdentity(page, user)
    await page.goto('/device')
    await expectNoRawTranslationKeys(page, 'device: entry')
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'device: empty error')
    await page.getByRole('textbox', { name: 'User code' }).fill('BAD-CODE')
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'device: invalid code')
    await page.getByRole('textbox', { name: 'User code' }).fill(device.userCode)
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(page.getByRole('button', { name: 'Approve' })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'device: review')
    await page.getByRole('button', { name: 'Deny' }).click()
    await expect(page.getByRole('heading', { name: 'Device denied' })).toBeVisible()
    await expectNoRawTranslationKeys(page, 'device: denied')
  })

  test('I-CON-46 a refused user code shows the product wording, not the server\'s protocol phrase or a bare "Validation failed"', async ({ page, readyUser }) => {
    knownBug('UIX-319', 'the device page prints the server message ("invalid or expired user_code", "Validation failed") instead of its own copy')
    await signInToIdentity(page, await readyUser({ label: 'qa-dev' }))
    await page.goto('/device')
    for (const code of ['NOPE-NOPE', 'A']) {
      await page.getByRole('textbox', { name: 'User code' }).fill(code)
      await page.getByRole('button', { name: 'Continue' }).click()
      await expect(page.getByRole('alert'), `code ${code}`).toHaveText(INVALID)
    }
  })

  test('I-CON-45 a signed-out visit to /device asks for a sign-in first', async ({ page }) => {
    await page.goto('/device')
    await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login`))
  })
})
