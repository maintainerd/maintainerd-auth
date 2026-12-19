import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, pageFetch, signInToConsole, test } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { getClientUris, HEADER_KBD, openDetails, seedClient } from './clients'

// Console › Clients › redirect URIs, logout URLs and web origins: the URIs tab
// and the rules the server holds (docs/qa/README.md, console/clients C-CLI-100…).

test.describe.configure({ timeout: 90_000 })

test.describe('client URIs', () => {
  test.beforeEach(async ({ page, admin }) => {
    await signInToConsole(page, admin)
  })

  test('C-CLI-100 the URIs tab lists redirect URIs, logout URLs and web origins under their own headings', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await operator.api('PUT', `/api/v1/clients/${client.id}/uris`, {
      redirect_uri: ['https://app.example.com/callback'],
      logout_uri: ['https://app.example.com/logged-out'],
      cors_origin_uri: ['https://app.example.com'],
    })
    await openDetails(page, client, 'uris')
    const panel = page.getByRole('tabpanel', { name: 'URIs & Origins' })
    for (const heading of ['Redirect URIs', 'Allowed Logout URLs', 'Allowed Web Origins']) await expect(panel).toContainText(heading)
    for (const uri of ['https://app.example.com/callback', 'https://app.example.com/logged-out', 'https://app.example.com']) {
      await expect(panel.getByText(uri, { exact: true }).first()).toBeVisible()
    }
    await expectNoRawTranslationKeys(page, 'URIs tab')
  })

  test('C-CLI-101 a client without URIs shows the empty state', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'm2m' })
    await openDetails(page, client, 'uris')
    await expect(page.getByRole('tabpanel', { name: 'URIs & Origins' })).toContainText('No URIs or origins')
  })

  test('C-CLI-102 replace semantics: a type that is sent is replaced, a type that is left out is untouched, an empty list clears it', async ({ operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    const url = `/api/v1/clients/${client.id}/uris`
    await operator.api('PUT', url, { redirect_uri: ['https://app.example.com/a'], logout_uri: ['https://app.example.com/out'] })
    await operator.api('PUT', url, { redirect_uri: ['https://app.example.com/b', 'https://app.example.com/c'] })
    expect((await getClientUris(operator, client.id)).map((u) => `${u.type} ${u.uri}`).sort()).toEqual([
      'logout_uri https://app.example.com/out',
      'redirect_uri https://app.example.com/b',
      'redirect_uri https://app.example.com/c',
    ])
    await operator.api('PUT', url, { logout_uri: [] })
    expect((await getClientUris(operator, client.id)).map((u) => u.type)).toEqual(['redirect_uri', 'redirect_uri'])
  })

  test('C-CLI-103 one URI at a time: add, change and delete through the URI endpoints; the same URI twice is refused', async ({ operator }) => {
    const client = await seedClient(operator, { type: 'spa', redirect: [] })
    const base = `/api/v1/clients/${client.id}/uris`
    const created = await operator.raw('POST', base, { uri: 'https://app.example.com/one', type: 'redirect_uri' })
    expect(created.status()).toBe(201)
    expect((await operator.raw('POST', base, { uri: 'https://app.example.com/one', type: 'redirect_uri' })).status()).toBe(409)
    const [first] = await getClientUris(operator, client.id)
    const uris = await operator.api<{ uris: { uri_id: string; uri: string }[] }>('GET', base)
    const id = uris.uris[0].uri_id
    expect(first.uri).toBe('https://app.example.com/one')
    expect((await operator.raw('PUT', `${base}/${id}`, { uri: 'https://app.example.com/two', type: 'redirect_uri' })).status()).toBe(200)
    expect((await getClientUris(operator, client.id)).map((u) => u.uri)).toEqual(['https://app.example.com/two'])
    expect((await operator.raw('DELETE', `${base}/${id}`)).status()).toBe(200)
    expect(await getClientUris(operator, client.id)).toEqual([])
    // origin_uri and login_uri are no longer writable.
    expect((await operator.raw('POST', base, { uri: 'https://app.example.com/x', type: 'login_uri' })).status()).toBe(400)
    expect((await operator.raw('POST', base, { uri: 'https://app.example.com/x', type: 'origin_uri' })).status()).toBe(400)
  })

  test('C-CLI-104 length limits: 5 to 2048 characters each, at most 100 per type, no blank entries', async ({ operator }) => {
    const client = await seedClient(operator, { type: 'spa', redirect: [] })
    const url = `/api/v1/clients/${client.id}/uris`
    const long = (n: number) => `https://app.example.com/${'p'.repeat(n - 'https://app.example.com/'.length)}`
    expect((await operator.raw('PUT', url, { logout_uri: ['abcd'] })).status(), '4 characters').toBe(400)
    expect((await operator.raw('PUT', url, { logout_uri: [long(2049)] })).status(), '2049 characters').toBe(400)
    expect((await operator.raw('PUT', url, { logout_uri: [''] })).status(), 'blank').toBe(400)
    expect((await operator.raw('PUT', url, { logout_uri: [long(2048)] })).status(), '2048 characters').toBe(200)
    const many = (n: number) => Array.from({ length: n }, (_, i) => `https://app.example.com/${i}`)
    expect((await operator.raw('PUT', url, { redirect_uri: many(101) })).status(), '101 URIs').toBe(400)
    expect((await operator.raw('PUT', url, { redirect_uri: many(100) })).status(), '100 URIs').toBe(200)
    expect((await getClientUris(operator, client.id)).filter((u) => u.type === 'redirect_uri')).toHaveLength(100)
  })

  test('C-CLI-105 the server applies the same redirect URI rules as the form, per client type', async ({ operator }) => {
    const spa = await seedClient(operator, { type: 'spa', redirect: [] })
    const mobile = await seedClient(operator, { type: 'mobile', redirect: [] })
    const put = (client: { id: string }, uri: string) => operator.raw('PUT', `/api/v1/clients/${client.id}/uris`, { redirect_uri: [uri] })
    const refused: [{ id: string }, string][] = [
      [spa, 'http://app.example.com/cb'],
      [spa, 'https://app.example.com/cb#frag'],
      [spa, 'javascript:alert(1)'],
      [spa, 'data:text/html,hi'],
      [spa, 'https://user:pw@app.example.com/cb'],
      [spa, '/relative/path'],
      [spa, 'com.example.app:/cb'],
      [mobile, 'myapp:/cb'],
      [mobile, 'file:///etc/passwd'],
    ]
    for (const [client, uri] of refused) expect((await put(client, uri)).status(), uri).toBe(400)
    const accepted: [{ id: string }, string][] = [
      [spa, 'https://app.example.com/cb'],
      [spa, 'http://127.0.0.1:8123/cb'],
      [spa, 'http://[::1]:8123/cb'],
      [mobile, 'com.example.app:/cb'],
      [mobile, 'http://127.0.0.1:9000/cb'],
    ]
    for (const [client, uri] of accepted) expect((await put(client, uri)).status(), uri).toBe(200)
  })

  test('C-CLI-107 another tenant\'s client answers 404 on every URI route, for reads and writes alike', async ({ page, operator, otherTenant }) => {
    const created = await operator.api<{ client: { client_id: string } }>('POST', `/api/v1/admin/tenants/${otherTenant.tenant.id}/clients`, {
      name: `qa-foreign-${randomBytes(3).toString('hex').slice(0, 6)}`,
      display_name: 'Foreign tenant client',
      client_type: 'spa',
      status: 'active',
      config: { grant_types: ['authorization_code'], response_types: ['code'], token_endpoint_auth_method: 'none' },
    })
    const id = created.client.client_id
    const attempts = [
      await pageFetch(page, 'GET', `/api/v1/clients/${id}/uris`),
      await pageFetch(page, 'PUT', `/api/v1/clients/${id}/uris`, { redirect_uri: ['https://evil.example.com/cb'] }),
      await pageFetch(page, 'POST', `/api/v1/clients/${id}/uris`, { uri: 'https://evil.example.com/cb', type: 'redirect_uri' }),
    ]
    expect(attempts.map((a) => a.status)).toEqual([404, 404, 404])
    const theirs = await operator.api<{ uris: unknown[] }>('GET', `/api/v1/admin/tenants/${otherTenant.tenant.id}/clients/${id}/uris`)
    expect(theirs.uris ?? []).toEqual([])
  })

  test('C-CLI-108 axe scan and raw-key check: the URIs tab with every kind of URI', async ({ page, operator }) => {
    const client = await seedClient(operator, { type: 'spa' })
    await operator.api('PUT', `/api/v1/clients/${client.id}/uris`, {
      redirect_uri: ['https://app.example.com/callback'],
      logout_uri: ['https://app.example.com/logged-out'],
      cors_origin_uri: ['https://app.example.com'],
    })
    await openDetails(page, client, 'uris')
    await expect(page.getByRole('tabpanel', { name: 'URIs & Origins' })).toContainText('Allowed Web Origins')
    await expectAccessible(page, 'URIs tab', HEADER_KBD)
    await expectNoRawTranslationKeys(page, 'URIs tab')
  })
})
