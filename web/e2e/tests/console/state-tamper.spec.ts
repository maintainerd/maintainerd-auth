import { CONSOLE, IDENTITY } from '../../lib/stack'
import { expect, submitPassword, test } from '../../lib/test'

// TST-022 case 13: the console is an OAuth client of the hosted login, and
// `state` is its only CSRF defence on the way back. A callback whose state was
// edited must be refused before any token request, leave no session, and spend
// the stored flow so the genuine callback cannot be replayed afterwards.
test('an edited state on the callback: error page, no token request, no session', async ({ page, seed }) => {
  const tokenRequests: string[] = []
  page.on('request', (request) => {
    if (new URL(request.url()).pathname.endsWith('/oauth/token')) tokenRequests.push(request.url())
  })
  // Hold the genuine callback instead of loading it.
  let genuine: URL | undefined
  const isCallback = (url: URL) => url.origin === CONSOLE && url.pathname === '/auth/callback'
  await page.route(isCallback, async (route) => {
    genuine = new URL(route.request().url())
    await route.abort()
  })

  await page.goto('/')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login\\?`))
  await submitPassword(page, seed.users.stateTamper)
  await expect.poll(() => genuine?.searchParams.get('code')).toBeTruthy()
  await page.unroute(isCallback)

  const tampered = new URL(genuine!)
  tampered.searchParams.set('state', `${genuine!.searchParams.get('state')}x`)
  await page.goto(tampered.toString())
  await expect(page.getByRole('heading', { name: /expired or was already used/i })).toBeVisible()

  // The mismatch spent the stored flow: the genuine URL is refused as well.
  await page.goto(genuine!.toString())
  await expect(page.getByRole('heading', { name: /expired or was already used/i })).toBeVisible()

  expect(tokenRequests).toEqual([])
  expect(await page.evaluate(() => fetch('/api/v1/account').then((r) => r.status))).toBe(401)
})
