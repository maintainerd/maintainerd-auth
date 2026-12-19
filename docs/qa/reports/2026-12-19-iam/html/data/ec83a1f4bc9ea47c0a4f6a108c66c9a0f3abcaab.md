# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: console/permissions/create.spec.ts >> add permission >> C-PRM-05 a five-segment name passes the form but the server refuses it: the refusal is shown on the Permission Name field
- Location: tests/console/permissions/create.spec.ts:80:3

# Error details

```
Error: expect(locator).toContainText(expected) failed

Locator: getByRole('dialog', { name: 'Add Permission' }).getByRole('group').filter({ has: getByRole('textbox', { name: /Permission Name/ }) }).getByRole('alert')
Expected pattern: /2 to 4 lowercase colon-separated segments/
Timeout: 5000ms
Error: element(s) not found

Call log:
  - Expect "toContainText" getByRole('dialog', { name: 'Add Permission' }).getByRole('group').filter({ has: getByRole('textbox', { name: /Permission Name/ }) }).getByRole('alert') with timeout 5000ms
  - waiting for getByRole('dialog', { name: 'Add Permission' }).getByRole('group').filter({ has: getByRole('textbox', { name: /Permission Name/ }) }).getByRole('alert')

```

```yaml
- region "Notifications Alt+T":
  - alert:
    - img
    - text: "Validation failed: Name Name must be 2 to 4 lowercase colon-separated segments, e.g. 'reports:read' or 'users:read:own'"
    - button "close"
- dialog "Add Permission":
  - heading "Add Permission" [level=2]
  - paragraph: Create a new permission and assign it to an API.
  - group:
    - text: API *
    - combobox "API *": QA API 0726d121
    - paragraph: The API this permission belongs to.
  - group:
    - text: Permission Name *
    - textbox "Permission Name *":
      - /placeholder: e.g., users:read, posts:write
      - text: qac88a6e:a:b:c:d
    - paragraph: "Use format: resource:action (lowercase, hyphens allowed)"
  - group:
    - text: Description *
    - textbox "Description *":
      - /placeholder: Describe what this permission allows
      - text: too deep
  - group:
    - text: Status *
    - combobox "Status *": Active
  - button "Cancel"
  - button "Create Permission"
  - button "Close"
```

# Test source

```ts
  1   | import { randomBytes } from 'node:crypto'
  2   | import { expectAccessible } from '../../../lib/qa/a11y'
  3   | import { expect, knownBug, signInToConsole, test, toast } from '../../../lib/qa/fixtures'
  4   | import { expectNoRawTranslationKeys } from '../../../lib/qa/i18n'
  5   | import { expectExactlyOneWrite, expectNoWrite, rapidClick } from '../../../lib/qa/writes'
  6   | import { findPermissions, permissionName, PermissionDialog, seedApi, seedPermission, SERVER_ERROR, SERVER_ERROR_TEXT } from './permissions'
  7   | 
  8   | // Console › Permissions › the Add Permission dialog on /permissions
  9   | // (docs/qa/README.md, console/permissions C-PRM-01…18).
  10  | 
  11  | test.describe.configure({ timeout: 90_000 })
  12  | 
  13  | const CREATE = { method: 'POST', path: '/api/v1/permissions' } as const
  14  | const CREATED = 'Permission created successfully'
  15  | 
  16  | test.describe('add permission', () => {
  17  |   test.beforeEach(async ({ page, admin }) => {
  18  |     await signInToConsole(page, admin)
  19  |   })
  20  | 
  21  |   test('C-PRM-01 happy path: API, name, description, saved as entered and with its API', async ({ page, operator }) => {
  22  |     const api = await seedApi(operator)
  23  |     const dialog = new PermissionDialog(page)
  24  |     await dialog.open()
  25  |     const name = permissionName('read')
  26  |     await dialog.chooseApi(api)
  27  |     await dialog.fill({ name, description: 'Read the reports' })
  28  |     await dialog.create.click()
  29  | 
  30  |     await expect(toast(page, CREATED)).toBeVisible()
  31  |     await expect(dialog.dialog).toBeHidden()
  32  |     const [saved] = await findPermissions(operator, name)
  33  |     expect(saved).toMatchObject({ name, description: 'Read the reports', status: 'active', is_system: false, api: { api_id: api.id } })
  34  |   })
  35  | 
  36  |   test('C-PRM-02 a permission created as Inactive is saved inactive', async ({ page, operator }) => {
  37  |     const api = await seedApi(operator)
  38  |     const dialog = new PermissionDialog(page)
  39  |     await dialog.open()
  40  |     const name = permissionName('write')
  41  |     await dialog.chooseApi(api)
  42  |     await dialog.fill({ name, description: 'Write, but off' })
  43  |     await dialog.chooseStatus('Inactive')
  44  |     await dialog.create.click()
  45  |     await expect(toast(page, CREATED)).toBeVisible()
  46  |     const [saved] = await findPermissions(operator, name)
  47  |     expect(saved.status).toBe('inactive')
  48  |   })
  49  | 
  50  |   test('C-PRM-03 required fields empty: an error on API, Permission Name and Description, no request', async ({ page }) => {
  51  |     const dialog = new PermissionDialog(page)
  52  |     await dialog.open()
  53  |     await expectNoWrite(page, CREATE, () => dialog.create.click(), () => expect(dialog.error('name')).toBeVisible())
  54  |     await expect(dialog.error('api')).toHaveText('API is required')
  55  |     await expect(dialog.error('name')).toHaveText('Permission name is required')
  56  |     await expect(dialog.error('description')).toHaveText('Description is required')
  57  |     await expect(dialog.api).toHaveAttribute('aria-invalid', 'true')
  58  |     await expect(dialog.name).toHaveAttribute('aria-invalid', 'true')
  59  |     await expect(dialog.description).toHaveAttribute('aria-invalid', 'true')
  60  |     await expect(dialog.dialog).toBeVisible()
  61  |   })
  62  | 
  63  |   test('C-PRM-04 invalid names: capitals, no colon, empty segments, spaces, other characters', async ({ page }) => {
  64  |     const dialog = new PermissionDialog(page)
  65  |     await dialog.open()
  66  |     const pattern = 'Permission name must be lowercase colon-separated segments, e.g. users:read or users:read:own'
  67  |     await dialog.fill({ description: 'x' })
  68  |     for (const bad of ['Users:read', 'users', 'users:', ':read', 'users::read', 'users read:all', 'users:read:', 'users:-read', 'users:re ad', 'ünï:cödé', 'users.read:all', 'users:read_', '-users:read']) {
  69  |       await dialog.name.fill(bad)
  70  |       await dialog.name.blur()
  71  |       await expect(dialog.error('name'), `name ${JSON.stringify(bad)}`).toHaveText(pattern)
  72  |     }
  73  |     for (const good of ['users:read', 'users:read:own', 'a1:b2', 'billing-api:invoice_line:write', 'a:b:c:d']) {
  74  |       await dialog.name.fill(good)
  75  |       await dialog.name.blur()
  76  |       await expect(dialog.error('name'), `name ${JSON.stringify(good)}`).toHaveCount(0)
  77  |     }
  78  |   })
  79  | 
  80  |   test('C-PRM-05 a five-segment name passes the form but the server refuses it: the refusal is shown on the Permission Name field', async ({ page, operator }) => {
  81  |     knownBug('UIX-224', 'a server validation refusal of the permission name is shown only as a toast, never on the field')
  82  |     const api = await seedApi(operator)
  83  |     const dialog = new PermissionDialog(page)
  84  |     await dialog.open()
  85  |     const name = `qa${randomBytes(3).toString('hex')}:a:b:c:d`
  86  |     await dialog.chooseApi(api)
  87  |     await dialog.fill({ name, description: 'too deep' })
  88  |     const res = await expectExactlyOneWrite(page, CREATE, () => dialog.create.click(), () => expect(dialog.dialog).toBeVisible())
  89  |     expect(res.status()).toBe(400)
> 90  |     await expect(dialog.error('name')).toContainText(/2 to 4 lowercase colon-separated segments/)
      |                                        ^ Error: expect(locator).toContainText(expected) failed
  91  |     expect(await findPermissions(operator, name)).toEqual([])
  92  |   })
  93  | 
  94  |   test('C-PRM-06 a reserved namespace (tenant:delete) is refused by the server and shown on the Permission Name field', async ({ page, operator }) => {
  95  |     knownBug('UIX-224', 'a server validation refusal of the permission name is shown only as a toast, never on the field')
  96  |     const api = await seedApi(operator)
  97  |     const dialog = new PermissionDialog(page)
  98  |     await dialog.open()
  99  |     await dialog.chooseApi(api)
  100 |     await dialog.fill({ name: 'tenant:delete', description: 'escalation attempt' })
  101 |     const res = await expectExactlyOneWrite(page, CREATE, () => dialog.create.click(), () => expect(dialog.dialog).toBeVisible())
  102 |     expect(res.status()).toBe(400)
  103 |     await expect(dialog.error('name')).toContainText(/reserved 'tenant:' namespace/)
  104 |     const mine = await findPermissions(operator, 'tenant:delete')
  105 |     expect(mine.filter((p) => !p.is_system)).toEqual([])
  106 |   })
  107 | 
  108 |   test('C-PRM-07 boundaries in the form: name 2/3/50/51, description 200/201, whitespace-only and padded values', async ({ page }) => {
  109 |     const dialog = new PermissionDialog(page)
  110 |     await dialog.open()
  111 |     const segment = (total: number) => `a:${'b'.repeat(total - 2)}`
  112 |     const names: [string, RegExp | null][] = [
  113 |       ['a:', /lowercase colon-separated|at least 3/],
  114 |       [segment(3), null],
  115 |       [segment(50), null],
  116 |       [segment(51), /must not exceed 50 characters/],
  117 |       ['   ', /lowercase colon-separated/],
  118 |       [' users:read ', /lowercase colon-separated/],
  119 |     ]
  120 |     for (const [value, message] of names) {
  121 |       await dialog.name.fill(value)
  122 |       await dialog.name.blur()
  123 |       await expect(dialog.error('name'), `name ${JSON.stringify(value)}`).toHaveText(message ?? [])
  124 |     }
  125 |     await dialog.name.fill('ab')
  126 |     await dialog.name.blur()
  127 |     await expect(dialog.error('name')).toHaveText(/at least 3 characters/)
  128 |     for (const [value, message] of [
  129 |       ['d'.repeat(200), null],
  130 |       ['d'.repeat(201), 'Description must not exceed 200 characters'],
  131 |       ['é'.repeat(200), null],
  132 |       ['é'.repeat(201), 'Description must not exceed 200 characters'],
  133 |     ] as const) {
  134 |       await dialog.description.fill(value)
  135 |       await dialog.description.blur()
  136 |       await expect(dialog.error('description'), `description of ${[...value].length}`).toHaveText(message ? [message] : [])
  137 |     }
  138 |     await dialog.description.fill('')
  139 |     await dialog.description.blur()
  140 |     await expect(dialog.error('description')).toHaveText('Description is required')
  141 |   })
  142 | 
  143 |   test('C-PRM-08 boundaries saved by the server: 3 and 50 character names, a 200 character description', async ({ page, operator }) => {
  144 |     const api = await seedApi(operator)
  145 |     const dialog = new PermissionDialog(page)
  146 |     const hex = randomBytes(3).toString('hex')
  147 |     const cases = [
  148 |       { name: `${hex.slice(0, 1)}:${hex.slice(1, 2)}`, description: 'd'.repeat(200) },
  149 |       { name: `${hex}:${'x'.repeat(50 - hex.length - 1)}`, description: 'd'.repeat(199) },
  150 |     ]
  151 |     for (const { name, description } of cases) {
  152 |       await dialog.open()
  153 |       await dialog.chooseApi(api)
  154 |       await dialog.fill({ name, description })
  155 |       await dialog.create.click()
  156 |       await expect(toast(page, CREATED)).toBeVisible()
  157 |       await expect(dialog.dialog).toBeHidden()
  158 |       const saved = (await findPermissions(operator, name)).find((p) => p.name === name)
  159 |       expect(saved?.description).toBe(description)
  160 |     }
  161 |   })
  162 | 
  163 |   test('C-PRM-18 a description of 200 multi-byte characters passes the form and is saved by the server', async ({ page, operator }) => {
  164 |     knownBug('IAM-040', 'the server counts the description in bytes, so 200 characters of é are refused')
  165 |     const api = await seedApi(operator)
  166 |     const dialog = new PermissionDialog(page)
  167 |     await dialog.open()
  168 |     const name = permissionName('utf8')
  169 |     await dialog.chooseApi(api)
  170 |     await dialog.fill({ name, description: 'é'.repeat(200) })
  171 |     await dialog.create.click()
  172 |     await expect(toast(page, CREATED)).toBeVisible()
  173 |     expect((await findPermissions(operator, name))[0]?.description).toBe('é'.repeat(200))
  174 |   })
  175 | 
  176 |   test('C-PRM-09 a name the same service already uses is refused on the Permission Name field (409), whichever of its APIs holds it', async ({ page, operator }) => {
  177 |     knownBug('UIX-224', 'a 409 duplicate name is shown only as a toast, never on the field')
  178 |     const api = await seedApi(operator)
  179 |     const second = await operator.api<{ api_id: string }>('POST', '/api/v1/apis', {
  180 |       name: `${api.name}-2`,
  181 |       display_name: `${api.displayName} two`,
  182 |       description: 'second API of the same service',
  183 |       status: 'active',
  184 |       service_id: api.serviceId,
  185 |     })
  186 |     const existing = await seedPermission(operator, api)
  187 |     const dialog = new PermissionDialog(page)
  188 |     await dialog.open()
  189 |     await dialog.chooseApi({ displayName: `${api.displayName} two` })
  190 |     await dialog.fill({ name: existing.name, description: 'same name, sibling API' })
```