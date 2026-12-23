import { randomBytes } from 'node:crypto'
import { expectAccessible } from '../../../lib/qa/a11y'
import { expect, knownBug, pageFetch, signInToConsole, test, uniqueName } from '../../../lib/qa/fixtures'
import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
import { EMAIL, HEADER_KBD, idOf, openListingFor, SMS, getTemplate, withTemplate, type Kind } from './templates'

// Console › Email and SMS templates › listing, details, permission denied,
// unknown ids and page scans (docs/qa/README.md, console/templates C-TPL-100…).

test.describe.configure({ timeout: 180_000 })

const base = (kind: Kind) => (kind.key === 'email' ? 100 : 130)
const idFor = (kind: Kind, n: number) => `C-TPL-${base(kind) + n}`
const missing = '11111111-2222-4333-8444-555555555555'

for (const kind of [EMAIL, SMS]) {
  test.describe(`${kind.label} listing and details`, () => {
    test.beforeEach(async ({ page, admin }) => {
      await signInToConsole(page, admin)
    })

    test(`${idFor(kind, 1)} A search finds a template by name${kind.key === 'email' ? ' and by subject' : ''}; a miss shows the empty state`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      await page.goto(`/branding?tab=${kind.tab}`)
      const search = page.getByRole('textbox', { name: /Search templates/ })
      await search.fill(t.name)
      await expect(page.getByRole('row').filter({ hasText: t.name })).toHaveCount(1)
      if (kind.key === 'email') {
        await search.fill(t.subject)
        await expect(page.getByRole('row').filter({ hasText: t.name })).toHaveCount(1)
      }
      await search.fill(uniqueName('nobody'))
      await expect(page.getByRole('row').filter({ hasText: t.name })).toHaveCount(0)
      await expect(page.getByText(/No (templates|results)/).first()).toBeVisible()
      await expectNoRawTranslationKeys(page, `${kind.key} templates, no results`)
    })

    test(`${idFor(kind, 2)} A the status filter narrows the list and survives a reload`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        await operator.api('PATCH', `${kind.api}/${idOf(kind, original)}/status`, { status: 'inactive' })
        await page.goto(`/branding?tab=${kind.tab}&search=${encodeURIComponent(original.name.split(':')[0])}`)
        await expect(page.getByRole('row').filter({ hasText: original.name })).toHaveCount(1)
        await page.getByRole('button', { name: 'Filters' }).click()
        await page.getByRole('checkbox', { name: 'inactive', exact: true }).click()
        await page.keyboard.press('Escape')
        await expect(page.getByRole('row').filter({ hasText: original.name })).toHaveCount(1)
        await expect(page.getByRole('cell', { name: 'Active', exact: true })).toHaveCount(0)
        await page.reload()
        await expect(page.getByRole('row').filter({ hasText: original.name })).toHaveCount(1)
        await expect(page.getByRole('cell', { name: 'Active', exact: true })).toHaveCount(0)
        await expect(page.getByRole('tab', { name: kind.key === 'email' ? 'Email Templates' : 'SMS Templates' })).toHaveAttribute('aria-selected', 'true')
      })
    })

    test(`${idFor(kind, 3)} J a row opens the details page; browser Back returns to the same searched list`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      const row = await openListingFor(page, kind, t.name)
      const listUrl = page.url()
      await row.getByRole('cell').first().click()
      await expect(page).toHaveURL(new RegExp(`/branding/${kind.tab}/${idOf(kind, t)}$`))
      await page.goBack()
      await expect(page).toHaveURL(listUrl)
      await expect(page.getByRole('row').filter({ hasText: t.name })).toHaveCount(1)
    })

    test(`${idFor(kind, 4)} A the details page shows what was saved${kind.key === 'email' ? ' and the Preview tab renders the HTML' : ' and counts the characters'}`, async ({ page, operator }) => {
      await withTemplate(operator, kind, async (original) => {
        const marker = randomBytes(4).toString('hex')
        if (kind.key === 'email') {
          await operator.api('PUT', `${kind.api}/${idOf(kind, original)}`, { subject: `Subject ${marker}`, body_html: `<h1>Heading ${marker}</h1>`, body_plain: `Plain ${marker}`, status: 'active' })
        } else {
          await operator.api('PUT', `${kind.api}/${idOf(kind, original)}`, { description: `Description ${marker}`, message: `Code ${marker}`, status: 'active' })
        }
        await page.goto(`/branding/${kind.tab}/${idOf(kind, original)}`)
        await expect(page.getByRole('heading', { name: original.name })).toBeVisible()
        if (kind.key === 'email') {
          await expect(page.getByText(`Subject ${marker}`).first()).toBeVisible()
          await page.getByRole('tab', { name: 'Preview' }).click()
          await expect(page.frameLocator('iframe[sandbox]').getByText(`Heading ${marker}`)).toBeVisible()
        } else {
          await expect(page.getByText(`Code ${marker}`)).toBeVisible()
          await expect(page.getByText(`${`Code ${marker}`.length} characters`)).toBeVisible()
        }
      })
    })

    test(`${idFor(kind, 5)} A View Details and Edit Template from the row menu, and Edit from the header, reach the right pages`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      for (const [item, path] of [['View Details', ''], ['Edit Template', '/edit']] as const) {
        const row = await openListingFor(page, kind, t.name)
        await row.getByRole('button', { name: 'Open menu' }).click()
        await page.getByRole('menuitem', { name: item, exact: true }).click()
        await expect(page).toHaveURL(new RegExp(`/branding/${kind.tab}/${idOf(kind, t)}${path}$`))
      }
      await page.goto(`/branding/${kind.tab}/${idOf(kind, t)}`)
      await page.getByRole('button', { name: 'Edit', exact: true }).click()
      await expect(page).toHaveURL(new RegExp(`/branding/${kind.tab}/${idOf(kind, t)}/edit$`))
    })

    test(`${idFor(kind, 6)} K keyboard only: Tab from search reaches the row menu; Enter opens it`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      await openListingFor(page, kind, t.name)
      await page.getByRole('textbox', { name: /Search templates/ }).focus()
      const menu = page.getByRole('row').filter({ hasText: t.name }).getByRole('button', { name: 'Open menu' })
      for (let i = 0; i < 12 && !(await menu.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
      await expect(menu).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('menuitem', { name: 'Edit Template' })).toBeVisible()
    })

    test(`${idFor(kind, 7)} K and L axe and raw-key scan: the listing, the row menu, the details page${kind.key === 'email' ? ' with both tabs' : ''}, the header menu`, async ({ page, operator }) => {
      const t = await getTemplate(operator, kind, kind.reader)
      const row = await openListingFor(page, kind, t.name)
      await expectAccessible(page, `${kind.key} templates list`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `${kind.key} templates list`)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menu')).toBeVisible()
      await expectAccessible(page, 'row menu', { include: '[role="menu"]' })
      await page.keyboard.press('Escape')
      await page.goto(`/branding/${kind.tab}/${idOf(kind, t)}`)
      await expect(page.getByRole('heading', { name: t.name })).toBeVisible()
      await expectAccessible(page, `${kind.key} template details`, HEADER_KBD)
      await expectNoRawTranslationKeys(page, `${kind.key} template details`)
      if (kind.key === 'email') {
        await page.getByRole('tab', { name: 'Preview' }).click()
        await expect(page.getByRole('tabpanel', { name: 'Preview' })).toBeVisible()
        // The preview is the template author's own HTML in a sandboxed, script-less
        // frame (UIX-020): axe cannot run inside it and waits for it forever, and it
        // is not console markup, so the frame is left out and the page around it scanned.
        await expectAccessible(page, 'email template preview', { ...HEADER_KBD, exclude: ['iframe[sandbox]'] })
        await expectNoRawTranslationKeys(page, 'email template preview')
      }
      await page.getByRole('button', { name: 'Open actions' }).click()
      await expect(page.getByRole('menu')).toBeVisible()
      await expectAccessible(page, 'header menu', { include: '[role="menu"]' })
    })

    test(`${idFor(kind, 8)} I an id that belongs to no tenant answers 404 on read, update and status, and the pages show not found`, async ({ page, operator }) => {
      // A second tenant's template id cannot be obtained through any API a test may
      // call (templates have no cross-tenant mirror), so the isolation check is the
      // same answer for an id this tenant does not own: 404, never 403, never data.
      for (const [method, path, body] of [
        ['GET', `${kind.api}/${missing}`, undefined],
        ['PUT', `${kind.api}/${missing}`, kind.key === 'email' ? { subject: 'x', body_html: '<p>x</p>', body_plain: 'x', status: 'active' } : { description: 'x', message: 'x', status: 'active' }],
        ['PATCH', `${kind.api}/${missing}/status`, { status: 'inactive' }],
      ] as const) {
        expect((await operator.raw(method, path, body)).status(), `${method} ${path}`).toBe(404)
      }
      await page.goto(`/branding/${kind.tab}/${missing}`)
      await expect(page.getByRole('heading', { name: /not found/i })).toBeVisible()
    })
  })

  test.describe(`${kind.label}: permission denied for a lesser role`, () => {
    test(`${idFor(kind, 20)} H a ${kind.permission}:read-only admin sees the list and details but no Edit or status action; /edit is refused`, async ({ page, operator, readyUser }) => {
      knownBug('UIX-290', 'menus and headers offer actions the signed-in role cannot perform (templates, webhooks, security rules)')
      const reader = await operator.role([`${kind.permission}:read`, 'user:read'], 'qa-tpl-reader')
      const lesser = await readyUser({ roleIds: [reader.id], totp: true })
      const t = await getTemplate(operator, kind, kind.reader)
      await signInToConsole(page, lesser)
      const row = await openListingFor(page, kind, t.name)
      await row.getByRole('button', { name: 'Open menu' }).click()
      await expect(page.getByRole('menuitem', { name: 'View Details' })).toBeVisible()
      for (const item of ['Edit Template', 'Activate Template', 'Deactivate Template']) await expect(page.getByRole('menuitem', { name: item, exact: true })).toHaveCount(0)
      await page.keyboard.press('Escape')
      await page.goto(`/branding/${kind.tab}/${idOf(kind, t)}`)
      await expect(page.getByRole('heading', { name: t.name })).toBeVisible()
      await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)
      await page.goto(`/branding/${kind.tab}/${idOf(kind, t)}/edit`)
      await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
    })

    test(`${idFor(kind, 21)} H the same admin's browser is answered 403 to a save and a status change; nothing changes`, async ({ page, operator, readyUser }) => {
      const reader = await operator.role([`${kind.permission}:read`, 'user:read'], 'qa-tpl-reader')
      const lesser = await readyUser({ roleIds: [reader.id], totp: true })
      await withTemplate(operator, kind, async (original) => {
        await signInToConsole(page, lesser)
        expect((await pageFetch(page, 'GET', `/api/v1/${kind.api.split('/api/v1/')[1]}/${idOf(kind, original)}`)).status).toBe(200)
        const body = kind.key === 'email' ? { subject: 'hijacked', body_html: '<p>x</p>', body_plain: 'x', status: 'active' } : { description: 'hijacked', message: 'x', status: 'active' }
        expect((await pageFetch(page, 'PUT', `${kind.api}/${idOf(kind, original)}`, body)).status).toBe(403)
        expect((await pageFetch(page, 'PATCH', `${kind.api}/${idOf(kind, original)}/status`, { status: 'inactive' })).status).toBe(403)
        const after = await getTemplate(operator, kind, original.name)
        for (const f of kind.fields) expect(after[f.key], f.key).toBe(original[f.key])
        expect(after.status).toBe(original.status)
      })
    })

    test(`${idFor(kind, 22)} H a user with no template permission cannot read the list or a template`, async ({ page, operator, readyUser }) => {
      const reader = await operator.role(['user:read'], 'qa-tpl-none')
      const lesser = await readyUser({ roleIds: [reader.id], totp: true })
      const t = await getTemplate(operator, kind, kind.reader)
      await signInToConsole(page, lesser)
      expect((await pageFetch(page, 'GET', `${kind.api}?page=1&limit=10`)).status).toBe(403)
      expect((await pageFetch(page, 'GET', `${kind.api}/${idOf(kind, t)}`)).status).toBe(403)
      expect((await pageFetch(page, 'PUT', `${kind.api}/${idOf(kind, t)}`, {})).status).toBe(403)
    })
  })
}
