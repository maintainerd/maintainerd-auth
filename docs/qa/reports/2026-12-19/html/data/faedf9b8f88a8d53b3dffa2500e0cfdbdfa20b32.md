# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: console/roles/form.spec.ts >> edit role >> C-ROL-24 renaming onto another role's name: 409 on the field, role unchanged
- Location: tests/console/roles/form.spec.ts:318:3

# Error details

```
Error: expect(locator).toBeVisible() failed

Locator: getByRole('group').filter({ has: getByRole('textbox', { name: 'Name' }) }).getByRole('alert')
Expected: visible
Timeout: 5000ms
Error: element(s) not found

Call log:
  - Expect "toBeVisible" getByRole('group').filter({ has: getByRole('textbox', { name: 'Name' }) }).getByRole('alert') with timeout 5000ms
  - waiting for getByRole('group').filter({ has: getByRole('textbox', { name: 'Name' }) }).getByRole('alert')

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
    - button "Back to Roles"
    - heading "Edit qa-own-085cea10" [level=1]
    - paragraph: Update role settings and configuration
    - text: Basic Information
    - paragraph: The role name, status, and description.
    - group:
      - text: Name *
      - textbox "Name *":
        - /placeholder: e.g., admin, developer, viewer
        - text: qa-taken-8525df24
      - paragraph: Unique identifier for the role (lowercase, numbers, hyphens, and colons only)
    - group:
      - text: Status *
      - combobox "Status *": Active
    - group:
      - text: Description
      - textbox "Description":
        - /placeholder: Describe the role's purpose and permissions
        - text: QA seeded role
    - button "Cancel"
    - button "Update Role"
- region "Notifications Alt+T":
  - alert:
    - img
    - text: qa-taken-8525df24 role already exists
    - button "close"
```

# Test source

```ts
  224 |     await page.keyboard.type('by keyboard')
  225 |     await page.keyboard.press('Tab')
  226 |     await expect(page.getByRole('button', { name: 'Cancel' })).toBeFocused()
  227 |     await page.keyboard.press('Tab')
  228 |     await expect(form.create).toBeFocused()
  229 |     await page.keyboard.press('Enter')
  230 |     await expect(toast(page, 'Role created successfully')).toBeVisible()
  231 |     const found = await operator.api<{ rows: { name: string; description: string }[] }>('GET', `/api/v1/roles?page=1&limit=10&name=${name}`)
  232 |     expect(found.rows[0]).toMatchObject({ name, description: 'by keyboard' })
  233 |   })
  234 | 
  235 |   test('C-ROL-14 keyboard only: choosing a status keeps focus on the field', async ({ page }) => {
  236 |     const form = new RoleForm(page)
  237 |     await form.openCreate()
  238 |     await form.status.focus()
  239 |     await page.keyboard.press('Enter')
  240 |     await expect(page.getByRole('option', { name: 'Active', exact: true })).toBeFocused()
  241 |     await page.keyboard.press('ArrowDown')
  242 |     await expect(page.getByRole('option', { name: 'Inactive', exact: true })).toBeFocused()
  243 |     await page.keyboard.press('Enter')
  244 |     await expect(page.getByRole('listbox')).toBeHidden()
  245 |     await expect(form.status).toHaveText('Inactive')
  246 |     await expect(form.status).toBeFocused()
  247 |     await page.keyboard.press('Tab')
  248 |     await expect(form.description).toBeFocused()
  249 |   })
  250 | 
  251 |   test('C-ROL-15 axe scan and raw-key check: empty form, then with the error shown', async ({ page }) => {
  252 |     const form = new RoleForm(page)
  253 |     await form.openCreate()
  254 |     await expectAccessible(page, '/roles/create', HEADER_KBD)
  255 |     await expectNoRawTranslationKeys(page, '/roles/create')
  256 |     await form.create.click()
  257 |     await expect(form.summary).toBeVisible()
  258 |     await expectAccessible(page, '/roles/create with errors', HEADER_KBD)
  259 |     await expectNoRawTranslationKeys(page, '/roles/create with errors')
  260 |   })
  261 | })
  262 | 
  263 | test.describe('edit role', () => {
  264 |   test.beforeEach(async ({ page, admin }) => {
  265 |     await signInToConsole(page, admin)
  266 |   })
  267 | 
  268 |   test('C-ROL-20 happy path: change the description and status, saved', async ({ page, operator }) => {
  269 |     const role = await operator.role([], 'qa-edit')
  270 |     const form = new RoleForm(page)
  271 |     await form.openEdit(role.id)
  272 |     await expect(form.name).toHaveValue(role.name)
  273 |     await form.description.fill('Edited by the QA suite')
  274 |     await form.chooseStatus('Inactive')
  275 |     await form.update.click()
  276 |     await expect(toast(page, 'Role updated successfully')).toBeVisible()
  277 |     await expect(page).toHaveURL(/\/roles(\?|$)/)
  278 |     const saved = await operator.api<{ description: string; status: string; name: string }>('GET', `/api/v1/roles/${role.id}`)
  279 |     expect(saved).toMatchObject({ name: role.name, description: 'Edited by the QA suite', status: 'inactive' })
  280 |   })
  281 | 
  282 |   test('C-ROL-21 rename: the new name is saved', async ({ page, operator }) => {
  283 |     const role = await operator.role([], 'qa-rename')
  284 |     const next = uniqueName('qa-renamed')
  285 |     const form = new RoleForm(page)
  286 |     await form.openEdit(role.id)
  287 |     await form.name.fill(next)
  288 |     await form.update.click()
  289 |     await expect(toast(page, 'Role updated successfully')).toBeVisible()
  290 |     expect((await operator.api<{ name: string }>('GET', `/api/v1/roles/${role.id}`)).name).toBe(next)
  291 |   })
  292 | 
  293 |   test('C-ROL-22 clear the description: saved empty', async ({ page, operator }) => {
  294 |     const role = await operator.role([], 'qa-clear')
  295 |     const form = new RoleForm(page)
  296 |     await form.openEdit(role.id)
  297 |     await expect(form.description).toHaveValue('QA seeded role')
  298 |     await form.description.fill('')
  299 |     await form.update.click()
  300 |     await expect(toast(page, 'Role updated successfully')).toBeVisible()
  301 |     expect((await operator.api<{ description: string }>('GET', `/api/v1/roles/${role.id}`)).description).toBe('')
  302 |   })
  303 | 
  304 |   test('C-ROL-23 required and boundary rules on edit: empty name, 21 characters, 101-character description; no PUT', async ({ page, operator }) => {
  305 |     const role = await operator.role([], 'qa-editbad')
  306 |     const form = new RoleForm(page)
  307 |     await form.openEdit(role.id)
  308 |     await form.name.fill('')
  309 |     await form.description.fill('d'.repeat(101))
  310 |     await expectNoWrite(page, update(role.id), () => form.update.click(), () => expect(form.summary).toBeVisible())
  311 |     await expect(form.error('Name')).toHaveText('Role name is required')
  312 |     await expect(form.error('Description')).toHaveText('Description must not exceed 100 characters')
  313 |     await form.name.fill('a'.repeat(21))
  314 |     await expect(form.error('Name')).toHaveText('Role name must not exceed 20 characters')
  315 |     expect((await operator.api<{ name: string }>('GET', `/api/v1/roles/${role.id}`)).name).toBe(role.name)
  316 |   })
  317 | 
  318 |   test('C-ROL-24 renaming onto another role\'s name: 409 on the field, role unchanged', async ({ page, operator }) => {
  319 |     knownBug('UIX-224', 'a duplicate role name is answered 409 but shown only as a toast: the Name field carries no error')
  320 |     const [role, other] = [await operator.role([], 'qa-own'), await operator.role([], 'qa-taken')]
  321 |     const form = new RoleForm(page)
  322 |     await form.openEdit(role.id)
  323 |     await form.name.fill(other.name)
> 324 |     const res = await expectExactlyOneWrite(page, update(role.id), () => form.update.click(), () => expect(form.error('Name')).toBeVisible())
      |                                                                                                                                ^ Error: expect(locator).toBeVisible() failed
  325 |     expect(res.status()).toBe(409)
  326 |     await expect(page).toHaveURL(new RegExp(`/roles/${role.id}/edit$`))
  327 |     expect((await operator.api<{ name: string }>('GET', `/api/v1/roles/${role.id}`)).name).toBe(role.name)
  328 |   })
  329 | 
  330 |   test('C-ROL-25 saving a role under its own name is not a duplicate', async ({ page, operator }) => {
  331 |     const role = await operator.role([], 'qa-self')
  332 |     const form = new RoleForm(page)
  333 |     await form.openEdit(role.id)
  334 |     await form.description.fill('same name, new text')
  335 |     await form.update.click()
  336 |     await expect(toast(page, 'Role updated successfully')).toBeVisible()
  337 |   })
  338 | 
  339 |   test('C-ROL-26 double click Update Role: one PUT', async ({ page, operator }) => {
  340 |     const role = await operator.role([], 'qa-editdbl')
  341 |     const form = new RoleForm(page)
  342 |     await form.openEdit(role.id)
  343 |     await form.description.fill('once')
  344 |     await expectExactlyOneWrite(page, update(role.id), () => rapidClick(form.update), () => expect(toast(page, 'Role updated successfully')).toBeVisible())
  345 |   })
  346 | 
  347 |   test('C-ROL-27 server error on update: shown, the edit stays in the form', async ({ page, operator }) => {
  348 |     const role = await operator.role([], 'qa-edit500')
  349 |     await page.route(`**/api/v1/roles/${role.id}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
  350 |     const form = new RoleForm(page)
  351 |     await form.openEdit(role.id)
  352 |     await form.description.fill('not saved')
  353 |     await form.update.click()
  354 |     await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
  355 |     await expect(toast(page, /updated successfully/)).toHaveCount(0)
  356 |     await expect(form.description).toHaveValue('not saved')
  357 |     await expect(form.update).toBeEnabled()
  358 |   })
  359 | 
  360 |   test('C-ROL-28 an unknown role id shows "Role not found", no crash, no raw keys', async ({ page }) => {
  361 |     const form = new RoleForm(page)
  362 |     for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
  363 |       await page.goto(`/roles/${id}/edit`)
  364 |       await expect(page.getByRole('heading', { name: 'Role not found' })).toBeVisible()
  365 |       await expect(form.update).toHaveCount(0)
  366 |       await expectNoRawTranslationKeys(page, `/roles/${id}/edit`)
  367 |       await page.goto(`/roles/${id}`)
  368 |       await expect(page.getByRole('heading', { name: 'Role not found' })).toBeVisible()
  369 |     }
  370 |   })
  371 | 
  372 |   test('C-ROL-29 back with an unsaved edit asks first; saving, then reloading shows the saved value', async ({ page, operator }) => {
  373 |     const role = await operator.role([], 'qa-editback')
  374 |     const form = new RoleForm(page)
  375 |     await form.openEdit(role.id)
  376 |     await form.description.fill('draft')
  377 |     await form.cancel.click()
  378 |     const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
  379 |     await dialog.getByRole('button', { name: 'Keep editing' }).click()
  380 |     await expect(form.description).toHaveValue('draft')
  381 |     await form.update.click()
  382 |     await expect(toast(page, 'Role updated successfully')).toBeVisible()
  383 |     await form.openEdit(role.id)
  384 |     await expect(form.description).toHaveValue('draft')
  385 |     // Clean again: Cancel leaves without a prompt.
  386 |     await form.cancel.click()
  387 |     await expect(page).toHaveURL(/\/roles(\?|$)/)
  388 |   })
  389 | 
  390 |   test('C-ROL-30 keyboard only: Tab to Description, replace, Enter on Update Role', async ({ page, operator }) => {
  391 |     const role = await operator.role([], 'qa-editkbd')
  392 |     const form = new RoleForm(page)
  393 |     await form.openEdit(role.id)
  394 |     await form.description.focus()
  395 |     await page.keyboard.press('ControlOrMeta+A')
  396 |     await page.keyboard.type('typed by keyboard')
  397 |     await form.update.focus()
  398 |     await page.keyboard.press('Enter')
  399 |     await expect(toast(page, 'Role updated successfully')).toBeVisible()
  400 |     expect((await operator.api<{ description: string }>('GET', `/api/v1/roles/${role.id}`)).description).toBe('typed by keyboard')
  401 |   })
  402 | 
  403 |   test('C-ROL-31 axe scan and raw-key check: the edit form and the discard dialog', async ({ page, operator }) => {
  404 |     const role = await operator.role([], 'qa-edita11y')
  405 |     const form = new RoleForm(page)
  406 |     await form.openEdit(role.id)
  407 |     await expectAccessible(page, '/roles/:id/edit', HEADER_KBD)
  408 |     await expectNoRawTranslationKeys(page, '/roles/:id/edit')
  409 |     await form.description.fill('dirty')
  410 |     await form.cancel.click()
  411 |     await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
  412 |     await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
  413 |     await expectNoRawTranslationKeys(page, 'discard dialog')
  414 |   })
  415 | })
  416 | 
```