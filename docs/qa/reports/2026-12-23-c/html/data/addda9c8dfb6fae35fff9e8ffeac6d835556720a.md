# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: console/templates/form.spec.ts >> email template subject >> C-TPL-23 D a whitespace-only subject is refused (it would send mail with a blank subject line)
- Location: tests/console/templates/form.spec.ts:370:3

# Error details

```
Error: expect(locator).toBeVisible() failed

Locator: getByRole('group').filter({ has: getByRole('textbox', { name: 'Subject' }) }).getByRole('alert')
Expected: visible
Timeout: 5000ms
Error: element(s) not found

Call log:
  - Expect "toBeVisible" getByRole('group').filter({ has: getByRole('textbox', { name: 'Subject' }) }).getByRole('alert') with timeout 5000ms
  - waiting for getByRole('group').filter({ has: getByRole('textbox', { name: 'Subject' }) }).getByRole('alert')

```

```yaml
- banner:
  - button "Toggle Sidebar"
  - img "Maintainerd-Auth"
  - text: Maintainerd-Auth Identity and Access Management E2E Root
  - combobox "Search features": Search features ⌘K
  - button "Create"
  - button "Help & resources"
  - button "QA qa-admin Tester"
- text: Overview
- list:
  - listitem:
    - link "Dashboard":
      - /url: /dashboard
- text: Identity & Access
- list:
  - listitem:
    - link "User Management":
      - /url: /user-management
  - listitem:
    - link "Authentication":
      - /url: /authentication
- text: Applications & APIs
- list:
  - listitem:
    - link "Applications":
      - /url: /applications
  - listitem:
    - link "APIs & Resources":
      - /url: /apis-resources
- text: Security
- list:
  - listitem:
    - link "Security":
      - /url: /security
- text: Branding & Messaging
- list:
  - listitem:
    - link "Branding":
      - /url: /branding
  - listitem:
    - link "Messaging":
      - /url: /messaging
- text: Operations
- list:
  - listitem:
    - link "Events & Webhooks":
      - /url: /events
  - listitem:
    - link "Monitoring":
      - /url: /monitoring
- text: Administration
- list:
  - listitem:
    - link "Tenants":
      - /url: /tenants
  - listitem:
    - link "Settings":
      - /url: /settings
- main:
  - main:
    - heading "Branding" [level=1]
    - paragraph: Configure themes, hosted-auth login templates, previews, and messaging templates for the auth experience.
    - tablist:
      - tab "Themes"
      - tab "Email Templates" [selected]
      - tab "SMS Templates"
    - tabpanel "Email Templates":
      - textbox "Search templates by name or subject…"
      - button "Filters"
      - button "Columns"
      - table:
        - rowgroup:
          - row "Name Status Created":
            - columnheader "Name":
              - button "Name"
            - columnheader "Status":
              - button "Status"
            - columnheader "Created":
              - button "Created"
            - columnheader
        - rowgroup:
          - row "user:invite You're Invited to Join Our Organization! Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:invite You're Invited to Join Our Organization!"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
          - row "user:password:reset Password Reset Request Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:password:reset Password Reset Request"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
          - row "user:email:verification Verify Your Email Address Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:email:verification Verify Your Email Address"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
          - row "user:magic_link Sign in to your account Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:magic_link Sign in to your account"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
          - row "user:ciba:notification Authentication Request Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:ciba:notification Authentication Request"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
          - row "user:device:approved Device Authorization Approved Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:device:approved Device Authorization Approved"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
          - row "user:email:change Your email change verification code Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:email:change Your email change verification code"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
          - row "user:email:changed Your account email address was changed Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:email:changed Your account email address was changed"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
          - row "user:mfa:enroll MFA Enrollment Verification Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:mfa:enroll MFA Enrollment Verification"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
          - row "user:mfa:stepup Verification Code Active 10 minutes ago 12/23/2026 Open menu":
            - cell "user:mfa:stepup Verification Code"
            - cell "Active"
            - cell "10 minutes ago 12/23/2026"
            - cell "Open menu":
              - button "Open menu"
      - paragraph: Rows per page
      - combobox "Rows per page": "10"
      - text: 1-10 of 12 results
      - button "Go to first page" [disabled]
      - button "Go to previous page" [disabled]
      - button "Go to next page"
      - button "Go to last page"
- region "Notifications Alt+T":
  - alert:
    - img
    - text: Email template updated successfully
    - button "close"
  - alert:
    - img
    - text: Email template updated successfully
    - button "close"
```

# Test source

```ts
  276 |         expect((await getTemplate(operator, kind, original.name))[short.key]).toBe('typed by keyboard')
  277 |       })
  278 |     })
  279 | 
  280 |     test(`${idFor(kind, 19)} K keyboard only: the status select opens, moves and chooses with the keys and keeps focus`, async ({ page, operator }) => {
  281 |       const t = await getTemplate(operator, kind, kind.reader)
  282 |       const form = new TemplateForm(page, kind)
  283 |       await form.open(idOf(kind, t))
  284 |       await form.status.focus()
  285 |       await page.keyboard.press('Enter')
  286 |       await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
  287 |       await page.keyboard.press('ArrowDown')
  288 |       await expect(page.getByRole('option', { name: 'Inactive', exact: true })).toBeFocused()
  289 |       await page.keyboard.press('Enter')
  290 |       await expect(page.getByRole('listbox')).toBeHidden()
  291 |       await expect(form.status).toHaveText('Inactive')
  292 |       await expect(form.status).toBeFocused()
  293 |     })
  294 | 
  295 |     test(`${idFor(kind, 20)} K and L axe scan and raw-key scan: the form, with every error shown, and the discard dialog`, async ({ page, operator }) => {
  296 |       const t = await getTemplate(operator, kind, kind.reader)
  297 |       const form = new TemplateForm(page, kind)
  298 |       await form.open(idOf(kind, t))
  299 |       await expectAccessible(page, `${kind.key} template form`, HEADER_KBD)
  300 |       await expectNoRawTranslationKeys(page, `${kind.key} template form`)
  301 |       for (const f of kind.fields) await form.set(f.label, '')
  302 |       await form.update.click()
  303 |       await expect(form.summary).toBeVisible()
  304 |       await expectAccessible(page, `${kind.key} template form with errors`, HEADER_KBD)
  305 |       await expectNoRawTranslationKeys(page, `${kind.key} template form with errors`)
  306 |       await form.cancel.click()
  307 |       await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
  308 |       await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
  309 |       await expectNoRawTranslationKeys(page, 'discard dialog')
  310 |     })
  311 |   })
  312 | }
  313 | 
  314 | // --- email-only rules ---------------------------------------------------------
  315 | 
  316 | test.describe('email template subject', () => {
  317 |   test.beforeEach(async ({ page, admin }) => {
  318 |     await signInToConsole(page, admin)
  319 |   })
  320 | 
  321 |   test('C-TPL-03 D a subject of 255 characters is saved (the server limit)', async ({ page, operator }) => {
  322 |     await withTemplate(operator, EMAIL, async (original) => {
  323 |       const form = new TemplateForm(page, EMAIL)
  324 |       await form.open(idOf(EMAIL, original))
  325 |       await form.set('Subject', 'a'.repeat(255))
  326 |       await form.update.click()
  327 |       await expect(toast(page, EMAIL.updated)).toBeVisible()
  328 |       expect((await getTemplate(operator, EMAIL, original.name)).subject).toHaveLength(255)
  329 |     })
  330 |   })
  331 | 
  332 |   test('C-TPL-21 D a subject of 256 characters is refused on the field before any request', async ({ page, operator }) => {
  333 |     knownBug('UIX-253', 'the template forms accept whitespace-only content and the email subject has no maximum')
  334 |     const t = await getTemplate(operator, EMAIL, EMAIL.reader)
  335 |     const form = new TemplateForm(page, EMAIL)
  336 |     await form.open(idOf(EMAIL, t))
  337 |     await form.set('Subject', 'b'.repeat(256))
  338 |     await expectNoWrite(page, put(EMAIL, idOf(EMAIL, t)), () => form.update.click(), () => expect(form.error('Subject')).toBeVisible())
  339 |     await expect(form.error('Subject')).toContainText(/255/)
  340 |   })
  341 | 
  342 |   test('C-TPL-04 D 255 emoji (four bytes each) are 255 characters: saved; 256 refused by the server with its own message', async ({ page, operator }) => {
  343 |     knownBug('IAM-040', 'server length limits count bytes, not characters')
  344 |     await withTemplate(operator, EMAIL, async (original) => {
  345 |       const form = new TemplateForm(page, EMAIL)
  346 |       await form.open(idOf(EMAIL, original))
  347 |       await form.set('Subject', '😀'.repeat(255))
  348 |       await form.update.click()
  349 |       await expect(toast(page, EMAIL.updated)).toBeVisible()
  350 |       expect([...(await getTemplate(operator, EMAIL, original.name)).subject]).toHaveLength(255)
  351 |       const res = await operator.raw('PUT', `${EMAIL.api}/${idOf(EMAIL, original)}`, { subject: '😀'.repeat(256), body_html: '<p>x</p>', body_plain: 'x', status: 'active' })
  352 |       expect(res.status()).toBe(400)
  353 |       expect(await res.text()).toContain('between 1 and 255')
  354 |     })
  355 |   })
  356 | 
  357 |   test('C-TPL-22 C the server refuses a body that is not a valid template (an unclosed action would break every send)', async ({ page, operator }) => {
  358 |     knownBug('PLT-042', 'template content is not validated on save: whitespace-only subjects, unparsable bodies and unbounded SMS messages are stored')
  359 |     await withTemplate(operator, EMAIL, async (original) => {
  360 |       const form = new TemplateForm(page, EMAIL)
  361 |       await form.open(idOf(EMAIL, original))
  362 |       await form.set('HTML Content', '<p>Hello {{.Unclosed</p>')
  363 |       await form.update.click()
  364 |       await expect(toast(page, /invalid|syntax|template/i).first()).toBeVisible()
  365 |       await expect(toast(page, EMAIL.updated)).toHaveCount(0)
  366 |       expect((await getTemplate(operator, EMAIL, original.name)).body_html).toBe(original.body_html)
  367 |     })
  368 |   })
  369 | 
  370 |   test('C-TPL-23 D a whitespace-only subject is refused (it would send mail with a blank subject line)', async ({ page, operator }) => {
  371 |     knownBug('PLT-042', 'template content is not validated on save: whitespace-only subjects, unparsable bodies and unbounded SMS messages are stored')
  372 |     await withTemplate(operator, EMAIL, async (original) => {
  373 |       const form = new TemplateForm(page, EMAIL)
  374 |       await form.open(idOf(EMAIL, original))
  375 |       await form.set('Subject', '     ')
> 376 |       await expectNoWrite(page, put(EMAIL, idOf(EMAIL, original)), () => form.update.click(), () => expect(form.error('Subject')).toBeVisible())
      |                                                                                                                                   ^ Error: expect(locator).toBeVisible() failed
  377 |     })
  378 |   })
  379 | })
  380 | 
  381 | test.describe('SMS template message', () => {
  382 |   test.beforeEach(async ({ page, admin }) => {
  383 |     await signInToConsole(page, admin)
  384 |   })
  385 | 
  386 |   test('C-TPL-51 C the server refuses a message that is not a valid template ({{.OTP is stored today)', async ({ page, operator }) => {
  387 |     knownBug('PLT-042', 'template content is not validated on save: whitespace-only subjects, unparsable bodies and unbounded SMS messages are stored')
  388 |     await withTemplate(operator, SMS, async (original) => {
  389 |       const form = new TemplateForm(page, SMS)
  390 |       await form.open(idOf(SMS, original))
  391 |       await form.set('Message', 'Your code is {{.OTP')
  392 |       await form.update.click()
  393 |       await expect(toast(page, /invalid|syntax|template/i).first()).toBeVisible()
  394 |       expect((await getTemplate(operator, SMS, original.name)).message).toBe(original.message)
  395 |     })
  396 |   })
  397 | 
  398 |   test('C-TPL-52 D the message field counts characters, not bytes, and the server keeps them all', async ({ page, operator }) => {
  399 |     await withTemplate(operator, SMS, async (original) => {
  400 |       const form = new TemplateForm(page, SMS)
  401 |       await form.open(idOf(SMS, original))
  402 |       await form.set('Message', '日本語😀'.repeat(10))
  403 |       await form.update.click()
  404 |       await expect(toast(page, SMS.updated)).toBeVisible()
  405 |       expect([...(await getTemplate(operator, SMS, original.name)).message]).toHaveLength(40)
  406 |       // The counter is the UTF-16 length, which is what a carrier's UCS-2 segment limit counts.
  407 |       await page.goto(`/branding/sms-templates/${idOf(SMS, original)}`)
  408 |       await expect(page.getByText(`${'日本語😀'.repeat(10).length} characters`)).toBeVisible()
  409 |     })
  410 |   })
  411 | 
  412 |   test('C-TPL-53 D the server bounds an SMS message (a text over the carrier limit is refused, not stored)', async ({ operator }) => {
  413 |     knownBug('PLT-042', 'template content is not validated on save: whitespace-only subjects, unparsable bodies and unbounded SMS messages are stored')
  414 |     await withTemplate(operator, SMS, async (original) => {
  415 |       const res = await operator.raw('PUT', `${SMS.api}/${idOf(SMS, original)}`, { description: 'long', message: 'm'.repeat(5000), status: 'active' })
  416 |       expect(res.status()).toBe(400)
  417 |     })
  418 |   })
  419 | })
  420 | 
```