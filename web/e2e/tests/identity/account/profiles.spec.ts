import { randomBytes, randomInt } from 'node:crypto'
import type { Page } from '@playwright/test'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, test, toast, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
import { IDENTITY_API, api } from '../../../lib/stack'
import { signInToIdentity } from './account'
import { CREATE_PROFILE, ProfileForm, TINY_PNG, profilesOf } from './profiles'

// Identity › Account and profile › profiles (docs/qa/README.md, I-ACC-01…, inventory §28):
// list, add, edit, set default, delete, avatar link/upload/remove.

test.setTimeout(90_000)

const LIST = /\/api\/v1\/profiles$/
const PROFILE = /\/api\/v1\/profiles\/[0-9a-f-]{36}$/

/** The list row of the profile shown as `name`. */
function row(page: Page, name: string) {
  return page.locator('div').filter({ hasText: name }).filter({ has: page.getByRole('button', { name: 'Open menu' }) }).last()
}

/** Seeds a second (non-default) profile through the API and returns it. */
async function seedProfile(page: Page, first: string, extra: Record<string, unknown> = {}) {
  const res = await pageFetch(page, 'POST', '/api/v1/profiles', { first_name: first, ...extra })
  expect(res.status).toBe(201)
  return (res.body as { data: { profile_id: string } }).data
}

test.describe('profiles', () => {
  test.beforeEach(async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-prof' }))
  })

  test('I-ACC-01 happy path: add a profile with every field, saved as entered and listed', async ({ page }) => {
    const form = new ProfileForm(page)
    await page.goto('/account/profile')
    await page.getByRole('button', { name: 'Add profile' }).click()
    await expect(page).toHaveURL(/\/account\/profile\/new$/)
    const first = uniqueName('Ada')
    await form.firstName.fill(first)
    await form.middleName.fill('Byron')
    await form.lastName.fill('Lovelace')
    await form.displayName.fill(`${first} L`)
    await form.chooseGender('Other')
    await form.birthdate.fill('1990-02-03')
    await form.avatarUrl.fill('https://e2e.test/avatar.png')
    await form.create.click()

    await expect(toast(page, 'Profile created')).toBeVisible()
    await expect(page).toHaveURL(/\/account\/profile$/)
    const saved = (await profilesOf(page)).find((p) => p.first_name === first)
    expect(saved).toMatchObject({
      first_name: first,
      middle_name: 'Byron',
      last_name: 'Lovelace',
      display_name: `${first} L`,
      gender: 'other',
      birthdate: '1990-02-03',
      profile_url: 'https://e2e.test/avatar.png',
      is_default: false,
    })
    await expect(row(page, `${first} L`)).toBeVisible()
    // Back after the create does not write again.
    await expectNoWrite(page, CREATE_PROFILE, () => page.goBack(), () => expect(form.firstName).toHaveValue(''))
    expect((await profilesOf(page)).filter((p) => p.first_name === first)).toHaveLength(1)
  })

  test('I-ACC-13 edit a profile: only the changed field is sent, the rest survives', async ({ page }) => {
    const first = uniqueName('Edit')
    const seeded = await seedProfile(page, first, { last_name: 'Before', gender: 'female', birthdate: '1991-05-06' })
    const form = new ProfileForm(page)
    await form.openEdit(seeded.profile_id)
    await expect(form.lastName).toHaveValue('Before')
    await expect(form.birthdate).toHaveValue('1991-05-06')
    await form.lastName.fill('After')
    const put = page.waitForRequest((r) => r.method() === 'PUT' && PROFILE.test(new URL(r.url()).pathname))
    await form.save.click()
    expect(Object.keys((await put).postDataJSON()).sort()).toEqual(['first_name', 'last_name'])
    await expect(toast(page, 'Profile updated')).toBeVisible()
    await expect(page).toHaveURL(/\/account\/profile$/)
    expect((await profilesOf(page)).find((p) => p.profile_id === seeded.profile_id)).toMatchObject({
      first_name: first,
      last_name: 'After',
      gender: 'female',
      birthdate: '1991-05-06',
    })

    // A stored name cannot be blanked: the field says so and nothing is sent.
    await form.openEdit(seeded.profile_id)
    await form.lastName.fill('')
    await expectNoWrite(page, { method: 'PUT', path: PROFILE }, () => form.save.click(), () => expect(form.error('Last name')).toBeVisible())
    await expect(form.error('Last name')).toContainText("Last name can't be removed here yet")
    // A reload drops the unsaved edit and shows the stored value again.
    await page.reload()
    await expect(form.lastName).toHaveValue('After')
  })

  test('I-ACC-14 set as default moves the badge and the summary card; the default profile offers Edit only', async ({ page }) => {
    await page.goto('/account/profile')
    await page.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.getByRole('menuitem')).toHaveText(['Edit'])
    await page.keyboard.press('Escape')
    const first = uniqueName('Dflt')
    const seeded = await seedProfile(page, first, { display_name: `${first} D` })
    await page.goto('/account/profile')
    await row(page, `${first} D`).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Set as default' }).click()
    await expect(toast(page, 'Default profile updated')).toBeVisible()
    const profiles = await profilesOf(page)
    expect(profiles.filter((p) => p.is_default).map((p) => p.profile_id)).toEqual([seeded.profile_id])
    await expect(page.getByRole('heading', { name: `${first} D` })).toBeVisible()
    await expect(page.getByText('Your default profile')).toBeVisible()
  })

  test('I-ACC-15 delete asks first: Cancel keeps it, Delete removes only that profile', async ({ page }) => {
    const first = uniqueName('Gone')
    const seeded = await seedProfile(page, first, { display_name: `${first} G` })
    await page.goto('/account/profile')
    await row(page, `${first} G`).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    const dialog = page.getByRole('dialog', { name: 'Delete profile' })
    await expect(dialog).toContainText(`"${first} G" will be permanently removed`)
    await expectNoWrite(page, { method: 'DELETE', path: PROFILE }, () => dialog.getByRole('button', { name: 'Cancel' }).click(), () => expect(dialog).toBeHidden())
    expect((await profilesOf(page)).map((p) => p.profile_id)).toContain(seeded.profile_id)

    await row(page, `${first} G`).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    await dialog.getByRole('button', { name: 'Delete' }).click()
    await expect(toast(page, 'Profile deleted')).toBeVisible()
    await expect(page.getByText(`${first} G`)).toHaveCount(0)
    const left = await profilesOf(page)
    expect(left.map((p) => p.profile_id)).not.toContain(seeded.profile_id)
    expect(left.some((p) => p.is_default)).toBe(true)
  })

  test('I-ACC-16 avatar upload: the image is stored by the API and served back', async ({ page }) => {
    const first = uniqueName('Pic')
    const seeded = await seedProfile(page, first)
    const form = new ProfileForm(page)
    await form.openEdit(seeded.profile_id)
    await page.getByRole('button', { name: 'Upload' }).click()
    await page.locator('input[type="file"]').setInputFiles({ name: 'avatar.png', mimeType: 'image/png', buffer: TINY_PNG })
    await expect(page.getByText(/avatar\.png · /)).toBeVisible()
    await form.save.click()
    await expect(toast(page, 'Profile updated')).toBeVisible()
    const saved = (await profilesOf(page)).find((p) => p.profile_id === seeded.profile_id)!
    expect(saved.profile_url).toContain(`/api/v1/profiles/${seeded.profile_id}/picture`)
    const served = await page.evaluate(async (url) => {
      const r = await fetch(url, { credentials: 'include' })
      return { status: r.status, type: r.headers.get('content-type') }
    }, saved.profile_url!)
    expect(served).toEqual({ status: 200, type: expect.stringMatching(/^image\//) })
  })

  test('I-ACC-17 avatar remove: the stored image is deleted', async ({ page }) => {
    knownBug('UIX-312', 'Remove then Save on a profile with an uploaded avatar sends nothing and says nothing')
    const seeded = await seedProfile(page, uniqueName('Rm'))
    const form = new ProfileForm(page)
    await form.openEdit(seeded.profile_id)
    await page.getByRole('button', { name: 'Upload' }).click()
    await page.locator('input[type="file"]').setInputFiles({ name: 'a.png', mimeType: 'image/png', buffer: TINY_PNG })
    await form.save.click()
    await expect(toast(page, 'Profile updated')).toBeVisible()
    expect((await profilesOf(page)).find((p) => p.profile_id === seeded.profile_id)?.profile_url).toBeTruthy()

    await form.openEdit(seeded.profile_id)
    await expect(page.getByRole('button', { name: 'Upload' })).toHaveAttribute('aria-pressed', 'true')
    await page.getByRole('button', { name: 'Remove' }).click()
    await form.save.click()
    await expect(toast(page, 'Profile updated').first()).toBeVisible()
    await expect.poll(async () => (await profilesOf(page)).find((p) => p.profile_id === seeded.profile_id)?.profile_url ?? '').toBe('')
  })

  test('I-ACC-18 an unsupported avatar file is refused on the page, nothing is uploaded', async ({ page }) => {
    const seeded = await seedProfile(page, uniqueName('Bad'))
    const form = new ProfileForm(page)
    await form.openEdit(seeded.profile_id)
    await page.getByRole('button', { name: 'Upload' }).click()
    await expectNoWrite(
      page,
      { method: 'POST', path: /\/picture$/ },
      async () => {
        await page.locator('input[type="file"]').setInputFiles({ name: 'avatar.svg', mimeType: 'image/svg+xml', buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"/>') })
        await form.save.click()
      },
      () => expect(page.getByText('Use a PNG, JPEG, WebP or GIF image.')).toBeVisible(),
    )
  })

  test('I-ACC-02 required first name empty: inline error, aria-invalid, no request', async ({ page }) => {
    const form = new ProfileForm(page)
    await form.openNew()
    await expectNoWrite(page, CREATE_PROFILE, () => form.create.click(), () => expect(form.error('First name')).toBeVisible())
    await expect(form.error('First name')).toHaveText('First name is required.')
    await expect(form.firstName).toHaveAttribute('aria-invalid', 'true')
    // Whitespace only counts as empty.
    await form.firstName.fill('     ')
    await expectNoWrite(page, CREATE_PROFILE, () => form.create.click(), () => expect(form.error('First name')).toHaveText('First name is required.'))
  })

  test('I-ACC-03 invalid avatar URL: a non-http scheme is refused on the field, no request', async ({ page }) => {
    const form = new ProfileForm(page)
    await form.openNew()
    await form.firstName.fill('Fmt')
    for (const bad of ['ftp://e2e.test/a.png', 'javascript:alert(1)', 'file:///etc/passwd']) {
      await form.avatarUrl.fill(bad)
      await expectNoWrite(page, CREATE_PROFILE, () => form.create.click(), () => expect(form.error('Avatar URL')).toHaveText('Enter a full URL, starting with https://'))
      await expect(form.avatarUrl, bad).toHaveAttribute('aria-invalid', 'true')
    }
    await form.avatarUrl.fill('http://e2e.test/a.png')
    await expect(form.error('Avatar URL')).toHaveCount(0)
  })

  test('I-ACC-26 a value that is not a URL at all is refused with the form’s own message, not the browser’s bubble', async ({ page }) => {
    knownBug('UIX-310', 'the avatar URL input is type=url inside a validating form: text that is not a URL gets the browser bubble and never the inline message')
    const form = new ProfileForm(page)
    await form.openNew()
    await form.firstName.fill('Fmt')
    for (const bad of ['not a url', 'e2e.test/a.png']) {
      await form.avatarUrl.fill(bad)
      await expectNoWrite(page, CREATE_PROFILE, () => form.create.click(), () => expect(form.error('Avatar URL')).toHaveText('Enter a full URL, starting with https://'))
    }
  })

  test('I-ACC-04 boundaries on the form: names 100/101, avatar URL 1000/1001, whitespace, unicode', async ({ page }) => {
    const form = new ProfileForm(page)
    await form.openNew()
    // An invalid avatar URL (and later an empty first name) keeps every submit on the client,
    // while the other fields' errors still show.
    await form.avatarUrl.fill('ftp://hold.test/')
    await form.firstName.fill('Bound')
    for (const [field, label] of [
      [form.firstName, 'First name'],
      [form.middleName, 'Middle name'],
      [form.lastName, 'Last name'],
      [form.displayName, 'Display name'],
    ] as const) {
      const keep = await field.inputValue()
      await field.fill('a'.repeat(99))
      await expectNoWrite(page, CREATE_PROFILE, () => form.create.click(), () => expect(form.error('Avatar URL')).toBeVisible())
      await expect(form.error(label), `${label} 99`).toHaveCount(0)
      await field.fill('a'.repeat(100))
      await form.create.click()
      await expect(form.error(label), `${label} 100`).toHaveCount(0)
      await field.fill('a'.repeat(101))
      await form.create.click()
      await expect(form.error(label), `${label} 101`).toHaveText(`${label} must be at most 100 characters.`)
      await field.fill(keep)
    }
    // Multi-byte characters inside the limit: 100 Cyrillic letters are 100 characters and 200 bytes.
    await form.firstName.fill('ж'.repeat(100))
    await form.create.click()
    await expect(form.error('First name')).toHaveCount(0)
    await form.firstName.fill('ж'.repeat(101))
    await form.create.click()
    await expect(form.error('First name')).toHaveText('First name must be at most 100 characters.')
    // Avatar URL 1000 / 1001 characters (the scheme counts); the empty first name keeps the submit on the client.
    await form.firstName.fill('')
    const base = 'https://e2e.test/'
    await form.avatarUrl.fill(base + 'a'.repeat(1000 - base.length))
    await form.create.click()
    await expect(form.error('Avatar URL')).toHaveCount(0)
    await form.avatarUrl.fill(base + 'a'.repeat(1001 - base.length))
    await form.create.click()
    await expect(form.error('Avatar URL')).toHaveText('Avatar URL must be at most 1000 characters.')
  })

  test('I-ACC-20 boundaries saved by the server: 100-character names and a 1000-character URL', async ({ page }) => {
    const form = new ProfileForm(page)
    await form.openNew()
    const first = `${uniqueName('B')}`.padEnd(100, 'q')
    await form.firstName.fill(first)
    await form.middleName.fill('m'.repeat(100))
    await form.lastName.fill('l'.repeat(100))
    await form.displayName.fill('d'.repeat(100))
    const url = `https://e2e.test/${'u'.repeat(1000 - 'https://e2e.test/'.length)}`
    await form.avatarUrl.fill(url)
    await form.create.click()
    await expect(toast(page, 'Profile created')).toBeVisible()
    const saved = (await profilesOf(page)).find((p) => p.first_name === first)
    expect(saved).toMatchObject({ middle_name: 'm'.repeat(100), last_name: 'l'.repeat(100), display_name: 'd'.repeat(100), profile_url: url })
  })

  test('I-ACC-21 the server counts characters, so 100 emoji are accepted and 101 are refused', async ({ page }) => {
    knownBug('UIX-311', 'profile name limits are counted in UTF-16 units by the form and in characters by the server: 100 emoji are refused')
    const form = new ProfileForm(page)
    await form.openNew()
    // 100 emoji are 100 characters (200 UTF-16 units): the server takes them, so the form must too.
    await form.firstName.fill('😀'.repeat(100))
    await form.create.click()
    await expect(form.error('First name')).toHaveCount(0)
    await expect(toast(page, 'Profile created')).toBeVisible()
    expect((await profilesOf(page)).some((p) => p.first_name === '😀'.repeat(100))).toBe(true)
  })

  test('I-ACC-06 double submit: one POST on create, one PUT on save', async ({ page }) => {
    const form = new ProfileForm(page)
    await form.openNew()
    const first = uniqueName('Dbl')
    await form.firstName.fill(first)
    await expectExactlyOneWrite(page, CREATE_PROFILE, () => rapidClick(form.create), () => expect(toast(page, 'Profile created')).toBeVisible())
    expect((await profilesOf(page)).filter((p) => p.first_name === first)).toHaveLength(1)

    const id = (await profilesOf(page)).find((p) => p.first_name === first)!.profile_id
    await form.openEdit(id)
    await form.lastName.fill('Twice')
    await expectExactlyOneWrite(page, { method: 'PUT', path: PROFILE }, () => rapidClick(form.save), () => expect(toast(page, 'Profile updated')).toBeVisible())
  })

  test('I-ACC-27 double click on the delete confirmation sends one DELETE', async ({ page }) => {
    knownBug('UIX-306', 'the delete-profile confirmation accepts a second click in flight (two DELETE requests)')
    const first = uniqueName('Dbl')
    const seeded = await seedProfile(page, first)
    await page.goto('/account/profile')
    await row(page, first).getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    const dialog = page.getByRole('dialog', { name: 'Delete profile' })
    await expectExactlyOneWrite(page, { method: 'DELETE', path: PROFILE }, () => rapidClick(dialog.getByRole('button', { name: 'Delete' })), () => expect(toast(page, 'Profile deleted')).toBeVisible())
    expect((await profilesOf(page)).some((p) => p.profile_id === seeded.profile_id)).toBe(false)
  })

  test('I-ACC-07 server error: a 500 on create, edit, set default and delete (and a real 404 on delete) is shown, values kept', async ({ page }) => {
    const form = new ProfileForm(page)
    const fail = (method: string, path: RegExp) =>
      page.route(path, (route) => (route.request().method() === method ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Boom from the server' }) }) : route.continue()))

    const seeded = await seedProfile(page, uniqueName('Err2'), { display_name: 'Err two' })
    await fail('POST', LIST)
    await form.openNew()
    const first = uniqueName('Err')
    await form.firstName.fill(first)
    await form.lastName.fill('Kept')
    await form.create.click()
    await expect(toast(page, 'Boom from the server')).toBeVisible()
    await expect(form.firstName).toHaveValue(first)
    await expect(form.lastName).toHaveValue('Kept')
    await expect(form.create).toBeEnabled()
    await expect(toast(page, 'Profile created')).toHaveCount(0)
    expect((await profilesOf(page)).some((p) => p.first_name === first)).toBe(false)

    await fail('PUT', PROFILE)
    await form.openEdit(seeded.profile_id)
    await form.lastName.fill('Nope')
    await form.save.click()
    await expect(toast(page, 'Boom from the server')).toBeVisible()
    await expect(form.lastName).toHaveValue('Nope')
    await expect(form.save).toBeEnabled()

    await page.goto('/account/profile')
    await fail('PUT', /\/set-default$/)
    await row(page, 'Err two').getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Set as default' }).click()
    await expect(toast(page, 'Boom from the server')).toBeVisible()
    await expect(toast(page, 'Default profile updated')).toHaveCount(0)

    await fail('DELETE', PROFILE)
    await row(page, 'Err two').getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    await page.getByRole('dialog', { name: 'Delete profile' }).getByRole('button', { name: 'Delete' }).click()
    await expect(toast(page, 'Boom from the server')).toBeVisible()
    await expect(toast(page, 'Profile deleted')).toHaveCount(0)
    expect((await profilesOf(page)).some((p) => p.profile_id === seeded.profile_id)).toBe(true)
    await page.unroute(PROFILE)

    await page.unroute(LIST)

    // A real 4xx: the profile was deleted from another device while the dialog was open.
    const gone = await seedProfile(page, uniqueName('Race'), { display_name: 'Race two' })
    await page.goto('/account/profile')
    await row(page, 'Race two').getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    expect((await pageFetch(page, 'DELETE', `/api/v1/profiles/${gone.profile_id}`)).status).toBe(200)
    await page.getByRole('dialog', { name: 'Delete profile' }).getByRole('button', { name: 'Delete' }).click()
    await expect(toast(page, /not found|Could not delete profile/i)).toBeVisible()
    await expect(toast(page, 'Profile deleted')).toHaveCount(0)
  })

  test('I-ACC-10 reload mid-form asks first and nothing is written', async ({ page }) => {
    knownBug('UIX-315', 'identity account forms have no unsaved-changes guard: a reload drops typed values without a prompt')
    const form = new ProfileForm(page)
    await form.openNew()
    const first = uniqueName('Rel')
    await form.firstName.fill(first)
    let prompted = false
    page.on('dialog', (dialog) => {
      prompted = dialog.type() === 'beforeunload'
      void dialog.accept()
    })
    await expectNoWrite(page, CREATE_PROFILE, () => page.reload(), () => expect(form.firstName).toHaveValue(''))
    expect(prompted, 'the browser asked before dropping the typed values').toBe(true)
    expect((await profilesOf(page)).some((p) => p.first_name === first)).toBe(false)
  })

  test('I-ACC-11 keyboard only: add a profile and delete it without a pointer; axe on every state', async ({ page }) => {
    const form = new ProfileForm(page)
    await page.goto('/account/profile')
    await expectAccessible(page, 'profile list')
    await page.getByRole('button', { name: 'Add profile' }).focus()
    await page.keyboard.press('Enter')
    await expect(form.create).toBeEnabled()
    await expectAccessible(page, 'new profile form')
    const first = uniqueName('Kbd')
    await form.firstName.focus()
    await page.keyboard.type(first)
    await page.keyboard.press('Tab')
    await expect(form.middleName).toBeFocused()
    await page.keyboard.type('M')
    await page.keyboard.press('Tab')
    await expect(form.lastName).toBeFocused()
    await form.create.focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Profile created')).toBeVisible()
    await expect(page).toHaveURL(/\/account\/profile$/)

    await form.openNew()
    await form.create.click()
    await expect(form.error('First name')).toBeVisible()
    await expectAccessible(page, 'new profile form with an error')

    const id = (await profilesOf(page)).find((p) => p.first_name === first)!.profile_id
    await form.openEdit(id)
    await expectAccessible(page, 'edit profile form')
    await page.goto('/account/profile')
    const menu = row(page, first).getByRole('button', { name: 'Open menu' })
    await menu.focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'Delete' }).focus()
    await page.keyboard.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'Delete profile' })
    await expect(dialog).toBeVisible()
    await expectAccessible(page, 'delete profile dialog', { include: '[role="dialog"]' })
    await dialog.getByRole('button', { name: 'Delete' }).focus()
    await page.keyboard.press('Enter')
    await expect(toast(page, 'Profile deleted')).toBeVisible()
  })

  test('I-ACC-12 no raw translation key on the list, forms, dialog, toasts or error states', async ({ page }) => {
    const form = new ProfileForm(page)
    await page.goto('/account/profile')
    await expectNoRawTranslationKeys(page, 'profile list')
    await form.openNew()
    await expectNoRawTranslationKeys(page, 'new profile form')
    await form.create.click()
    await expect(form.error('First name')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'new profile form errors')
    await page.getByRole('button', { name: 'Upload' }).click()
    await expectNoRawTranslationKeys(page, 'avatar upload mode')
    await form.firstName.fill('Raw')
    await page.getByRole('button', { name: 'Use a link' }).click()
    await form.avatarUrl.fill('nope')
    await form.create.click()
    await expectNoRawTranslationKeys(page, 'avatar url error')
    await form.avatarUrl.fill('')
    await form.create.click()
    await expect(toast(page, 'Profile created')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'created toast')
    await page.goto(`/account/profile/${randomBytes(16).toString('hex').replace(/^(.{8})(.{4})(.{4})(.{4})(.{12})$/, '$1-$2-$3-$4-$5')}/edit`)
    await expect(page.getByText('Profile not found.')).toBeVisible()
    await expectNoRawTranslationKeys(page, 'profile not found')
  })
})

test.describe('profiles: access and isolation', () => {
  test('I-ACC-08 signed out: the pages send to sign-in and every profile endpoint answers 401', async ({ page }) => {
    await page.goto('/account/profile')
    await expect(page).toHaveURL(/\/login/)
    await page.goto('/account/profile/new')
    await expect(page).toHaveURL(/\/login/)
    const ctx = await api(IDENTITY_API)
    for (const [method, path] of [
      ['GET', '/api/v1/profiles'],
      ['POST', '/api/v1/profiles'],
      ['PUT', '/api/v1/profiles/00000000-0000-4000-8000-000000000000'],
      ['DELETE', '/api/v1/profiles/00000000-0000-4000-8000-000000000000'],
      ['PUT', '/api/v1/profiles/00000000-0000-4000-8000-000000000000/set-default'],
      ['POST', '/api/v1/profiles/00000000-0000-4000-8000-000000000000/picture'],
    ] as const) {
      const res = await ctx.fetch(path, { method, data: method === 'POST' || method === 'PUT' ? {} : undefined })
      // A write with no session cookie is stopped by the CSRF check (403) before authentication (401).
      expect([401, 403], `${method} ${path}`).toContain(res.status())
      const forged = await ctx.fetch(path, { method, headers: { Authorization: 'Bearer not-a-token' }, data: method === 'POST' || method === 'PUT' ? {} : undefined })
      expect(forged.status(), `${method} ${path} with a forged token`).toBe(401)
    }
    await ctx.dispose()
  })

  test('I-ACC-09 another user’s profile: read, edit, set default, picture and delete all answer 404; not in the list', async ({ page, readyUser, browser }) => {
    knownBug('IDP-044', 'another user’s profile answers 403 "profile does not belong to user", a missing one 404: existence is distinguishable')
    const owner = await readyUser({ label: 'qa-own' })
    const intruder = await readyUser({ label: 'qa-intr' })
    const ownerPage = await (await browser.newContext({ ignoreHTTPSErrors: true, extraHTTPHeaders: { 'X-Forwarded-For': `10.77.${randomInt(1, 255)}.${randomInt(1, 255)}` } })).newPage()
    await signInToIdentity(ownerPage, owner)
    const [victim] = await profilesOf(ownerPage)
    await signInToIdentity(page, intruder)

    const url = `/api/v1/profiles/${victim.profile_id}`
    for (const [method, path, body] of [
      ['GET', url, undefined],
      ['PUT', url, { first_name: 'Hijacked' }],
      ['PUT', `${url}/set-default`, undefined],
      ['DELETE', `${url}/picture`, undefined],
      ['DELETE', url, undefined],
    ] as const) {
      const res = await pageFetch(page, method, path, body)
      expect(res.status, `${method} ${path}`).toBe(404)
    }
    expect((await profilesOf(page)).map((p) => p.profile_id)).not.toContain(victim.profile_id)
    await page.goto(`/account/profile/${victim.profile_id}/edit`)
    await expect(page.getByText('Profile not found.')).toBeVisible()
    // Nothing of the victim changed.
    expect((await profilesOf(ownerPage))[0]).toMatchObject({ profile_id: victim.profile_id, first_name: victim.first_name })
    await ownerPage.context().close()
  })
})
