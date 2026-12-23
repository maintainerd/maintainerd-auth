import { expect, pageFetch, test } from '../../../lib/qa/fixtures'
import { IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { signInToIdentity } from './account'

// Identity › Account › the default-profile shortcut the UI never calls:
// GET, PUT and DELETE /profile (docs/qa/inventory.md §32 QA note 2), I-ACC-150…154.
// The profile pages themselves are the profiles lane's (I-ACC-01…39).

const PROFILE = '/api/v1/profile'
interface Profile {
  profile_id: string
  first_name: string
  last_name?: string
  display_name?: string
  is_default: boolean
}
const data = (body: unknown) => (body as { data: Profile }).data

test.describe('default profile API', () => {
  // Seeding and a sign-in come first, and the suite shares one stack: more than the 30 s default.
  test.describe.configure({ timeout: 90_000 })

  test('I-ACC-150 A: GET returns the default profile; PUT changes it and the change shows', async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-pro' }))
    const before = await pageFetch(page, 'GET', PROFILE)
    expect(before.status).toBe(200)
    expect(data(before.body)).toMatchObject({ first_name: 'qa-pro', last_name: 'Tester', is_default: true })
    const saved = await pageFetch(page, 'PUT', PROFILE, { first_name: 'Renamed', last_name: 'Tester', display_name: 'Renamed T' })
    expect(saved.status).toBe(200)
    expect(data((await pageFetch(page, 'GET', PROFILE)).body)).toMatchObject({ profile_id: data(before.body).profile_id, first_name: 'Renamed', display_name: 'Renamed T' })
    const list = (await pageFetch(page, 'GET', '/api/v1/profiles')).body as { data: Profile[] }
    expect(list.data).toHaveLength(1)
  })

  test('I-ACC-151 B/D: first_name is required and counted in characters (1–100)', async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-prb' }))
    const put = async (first_name: string) => (await pageFetch(page, 'PUT', PROFILE, { first_name })).status
    expect(await put('')).toBe(400)
    expect(await put('a')).toBe(200)
    expect(await put('a'.repeat(100))).toBe(200)
    expect(await put('a'.repeat(101))).toBe(400)
    expect(await put('ж'.repeat(100))).toBe(200)
    expect(await put('ж'.repeat(101))).toBe(400)
    expect(data((await pageFetch(page, 'GET', PROFILE)).body).first_name).toBe('ж'.repeat(100))
  })

  test('I-ACC-152 A: DELETE removes the default profile', async ({ page, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-prd' }))
    expect((await pageFetch(page, 'DELETE', PROFILE)).status).toBe(200)
    expect((await pageFetch(page, 'GET', PROFILE)).status).toBe(404)
    expect(((await pageFetch(page, 'GET', '/api/v1/profiles')).body as { data: Profile[] }).data).toEqual([])
  })

  test('I-ACC-153 I: each user reads, changes and deletes only their own default profile', async ({ page, browser, readyUser }) => {
    await signInToIdentity(page, await readyUser({ label: 'qa-pro1' }))
    const mine = data((await pageFetch(page, 'GET', PROFILE)).body)
    const context = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: IDENTITY })
    const otherPage = await context.newPage()
    await signInToIdentity(otherPage, await readyUser({ label: 'qa-pro2' }))
    expect(data((await pageFetch(otherPage, 'GET', PROFILE)).body).profile_id).not.toBe(mine.profile_id)
    expect((await pageFetch(otherPage, 'PUT', PROFILE, { first_name: 'Intruder' })).status).toBe(200)
    expect((await pageFetch(otherPage, 'DELETE', PROFILE)).status).toBe(200)
    expect(data((await pageFetch(page, 'GET', PROFILE)).body)).toMatchObject({ profile_id: mine.profile_id, first_name: 'qa-pro1' })
    // Another user's profile id is not reachable through the profile routes (403 or 404).
    expect([403, 404]).toContain((await pageFetch(otherPage, 'PUT', `/api/v1/profiles/${mine.profile_id}`, { first_name: 'X' })).status)
    expect([403, 404]).toContain((await pageFetch(otherPage, 'DELETE', `/api/v1/profiles/${mine.profile_id}`)).status)
    await context.close()
  })

  test('I-ACC-154 H: signed out, /profile answers 401', async ({ browser }) => {
    const context = await browser.newContext({ ignoreHTTPSErrors: true })
    expect((await context.request.get(`${IDENTITY_API}${PROFILE}`)).status()).toBe(401)
    expect([401, 403]).toContain((await context.request.put(`${IDENTITY_API}${PROFILE}`, { data: { first_name: 'x' } })).status())
    expect([401, 403]).toContain((await context.request.delete(`${IDENTITY_API}${PROFILE}`)).status())
    await context.close()
  })
})
