# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: console/templates/form.spec.ts >> SMS Template form >> C-TPL-40 A one success toast per save (the hook and the page both announce it)
- Location: tests/console/templates/form.spec.ts:125:5

# Error details

```
Error: expect(locator).toHaveCount(expected) failed

Locator:  locator('.Toastify__toast').filter({ hasText: 'SMS template updated successfully' })
Expected: 1
Received: 2
Timeout:  5000ms

Call log:
  - Expect "toHaveCount" locator('.Toastify__toast').filter({ hasText: 'SMS template updated successfully' }) with timeout 5000ms
  - waiting for locator('.Toastify__toast').filter({ hasText: 'SMS template updated successfully' })
    14 × locator resolved to 2 elements
       - unexpected value "2"

```

# Page snapshot

```yaml
- generic [ref=f3e2]:
  - generic [ref=f3e4]:
    - banner [ref=f3e5]:
      - generic [ref=f3e6]:
        - button "Toggle Sidebar" [ref=f3e7]
        - img "Maintainerd-Auth" [ref=f3e9]
        - generic [ref=f3e10]:
          - generic [ref=f3e11]: Maintainerd-Auth
          - generic [ref=f3e12]: Identity and Access Management
        - generic [ref=f3e13]:
          - generic "Current tenant" [ref=f3e14]:
            - generic [ref=f3e15]: E2E
            - generic [ref=f3e16]: Root
          - combobox "Search features" [ref=f3e18]:
            - generic [ref=f3e20]: ⌘K
      - generic [ref=f3e21]:
        - button "Create" [ref=f3e22]
        - button "Help & resources" [ref=f3e23]
        - button "QA qa-admin Tester" [ref=f3e24]:
          - generic [ref=f3e25]: QA
          - generic [ref=f3e27]: qa-admin Tester
    - generic [ref=f3e31]:
      - generic [ref=f3e32]:
        - generic [ref=f3e33]: Overview
        - list [ref=f3e35]:
          - listitem [ref=f3e36]:
            - link "Dashboard" [ref=f3e37] [cursor=pointer]:
              - /url: /dashboard
      - generic [ref=f3e44]:
        - generic [ref=f3e45]: Identity & Access
        - list [ref=f3e47]:
          - listitem [ref=f3e48]:
            - link "User Management" [ref=f3e49] [cursor=pointer]:
              - /url: /user-management
          - listitem [ref=f3e56]:
            - link "Authentication" [ref=f3e57] [cursor=pointer]:
              - /url: /authentication
      - generic [ref=f3e62]:
        - generic [ref=f3e63]: Applications & APIs
        - list [ref=f3e65]:
          - listitem [ref=f3e66]:
            - link "Applications" [ref=f3e67] [cursor=pointer]:
              - /url: /applications
          - listitem [ref=f3e73]:
            - link "APIs & Resources" [ref=f3e74] [cursor=pointer]:
              - /url: /apis-resources
      - generic [ref=f3e79]:
        - generic [ref=f3e80]: Security
        - list [ref=f3e82]:
          - listitem [ref=f3e83]:
            - link "Security" [ref=f3e84] [cursor=pointer]:
              - /url: /security
      - generic [ref=f3e88]:
        - generic [ref=f3e89]: Branding & Messaging
        - list [ref=f3e91]:
          - listitem [ref=f3e92]:
            - link "Branding" [ref=f3e93] [cursor=pointer]:
              - /url: /branding
          - listitem [ref=f3e101]:
            - link "Messaging" [ref=f3e102] [cursor=pointer]:
              - /url: /messaging
      - generic [ref=f3e107]:
        - generic [ref=f3e108]: Operations
        - list [ref=f3e110]:
          - listitem [ref=f3e111]:
            - link "Events & Webhooks" [ref=f3e112] [cursor=pointer]:
              - /url: /events
          - listitem [ref=f3e118]:
            - link "Monitoring" [ref=f3e119] [cursor=pointer]:
              - /url: /monitoring
      - generic [ref=f3e124]:
        - generic [ref=f3e125]: Administration
        - list [ref=f3e127]:
          - listitem [ref=f3e128]:
            - link "Tenants" [ref=f3e129] [cursor=pointer]:
              - /url: /tenants
          - listitem [ref=f3e135]:
            - link "Settings" [ref=f3e136] [cursor=pointer]:
              - /url: /settings
    - main [ref=f3e141]:
      - main [ref=f3e142]:
        - generic [ref=f3e143]:
          - generic [ref=f3e144]:
            - heading "Branding" [level=1] [ref=f3e146]
            - paragraph [ref=f3e147]: Configure themes, hosted-auth login templates, previews, and messaging templates for the auth experience.
          - generic [ref=f3e148]:
            - tablist [ref=f3e149]:
              - tab "Themes" [ref=f3e150]
              - tab "Email Templates" [ref=f3e151]
              - tab "SMS Templates" [selected] [ref=f3e152]
            - tabpanel "SMS Templates" [ref=f3e153]:
              - generic [ref=f3e154]:
                - generic [ref=f3e155]:
                  - generic [ref=f3e156]:
                    - textbox "Search templates by name…" [ref=f3e157]
                    - button "Filters" [ref=f3e158]
                  - button "Columns" [ref=f3e161]
                - table [ref=f3e164]:
                  - rowgroup [ref=f3e170]:
                    - row [ref=f3e171]:
                      - columnheader [ref=f3e172]:
                        - button "Name" [ref=f3e173]
                      - columnheader [ref=f3e174]:
                        - button "Status" [ref=f3e175]
                      - columnheader [ref=f3e176]:
                        - button "Created" [ref=f3e177]
                      - columnheader [ref=f3e178]
                  - rowgroup [ref=f3e179]:
                    - row [ref=f3e180] [cursor=pointer]:
                      - cell "sms:login:otp SMS Login OTP" [ref=f3e181]:
                        - generic [ref=f3e186]:
                          - generic [ref=f3e187]: sms:login:otp
                          - generic [ref=f3e188]: SMS Login OTP
                      - cell "Active" [ref=f3e189]
                      - cell "9 minutes ago 12/23/2026" [ref=f3e193]:
                        - generic [ref=f3e194]:
                          - generic [ref=f3e195]: 9 minutes ago
                          - generic [ref=f3e196]: 12/23/2026
                      - cell [ref=f3e197]:
                        - button "Open menu" [ref=f3e199]
                    - row [ref=f3e201] [cursor=pointer]:
                      - cell "sms:mfa:stepup one toast" [ref=f3e202]:
                        - generic [ref=f3e207]:
                          - generic [ref=f3e208]: sms:mfa:stepup
                          - generic [ref=f3e209]: one toast
                      - cell "Active" [ref=f3e210]
                      - cell "9 minutes ago 12/23/2026" [ref=f3e214]:
                        - generic [ref=f3e215]:
                          - generic [ref=f3e216]: 9 minutes ago
                          - generic [ref=f3e217]: 12/23/2026
                      - cell [ref=f3e218]:
                        - button "Open menu" [ref=f3e220]
                    - row [ref=f3e222] [cursor=pointer]:
                      - 'cell "sms:mfa:enroll Café ☕ 日本語 — 你好 😀 {{.OTP}}" [ref=f3e223]':
                        - generic [ref=f3e228]:
                          - generic [ref=f3e229]: sms:mfa:enroll
                          - generic [ref=f3e230]: "Café ☕ 日本語 — 你好 😀 {{.OTP}}"
                      - cell "Active" [ref=f3e231]
                      - cell "9 minutes ago 12/23/2026" [ref=f3e235]:
                        - generic [ref=f3e236]:
                          - generic [ref=f3e237]: 9 minutes ago
                          - generic [ref=f3e238]: 12/23/2026
                      - cell [ref=f3e239]:
                        - button "Open menu" [ref=f3e241]
                - generic [ref=f3e243]:
                  - generic [ref=f3e244]:
                    - generic [ref=f3e245]:
                      - paragraph [ref=f3e246]: Rows per page
                      - combobox "Rows per page" [ref=f3e247]:
                        - generic: "10"
                    - generic [ref=f3e248]: 1-3 of 3 results
                  - generic [ref=f3e249]:
                    - button "Go to first page" [disabled]
                    - button "Go to previous page" [disabled]
                    - button "Go to next page" [disabled]
                    - button "Go to last page" [disabled]
  - region "Notifications Alt+T":
    - generic [ref=f3e250]:
      - alert [ref=f3e251] [cursor=pointer]:
        - text: SMS template updated successfully
        - button "close" [ref=f3e255]
        - progressbar [aria-hidden] [ref=f3e260]
      - alert [ref=f3e261] [cursor=pointer]:
        - text: SMS template updated successfully
        - button "close" [ref=f3e265]
        - progressbar [aria-hidden] [ref=f3e270]
```

# Test source

```ts
  34  |       await signInToConsole(page, admin)
  35  |     })
  36  | 
  37  |     test(`${idFor(kind, 1)} A happy path: every field saved as entered, the list shows the status`, async ({ page, operator }) => {
  38  |       await withTemplate(operator, kind, async (original) => {
  39  |         const form = new TemplateForm(page, kind)
  40  |         await form.open(idOf(kind, original))
  41  |         for (const f of kind.fields) await form.set(f.label, VALID[kind.key][f.key])
  42  |         await form.chooseStatus('Inactive')
  43  |         await form.update.click()
  44  |         await expect(toast(page, kind.updated)).toBeVisible()
  45  |         await expect(page).toHaveURL(new RegExp(`/branding\\?tab=${kind.tab}`))
  46  |         const saved = await getTemplate(operator, kind, original.name)
  47  |         expect(saved.status).toBe('inactive')
  48  |         for (const f of kind.fields) expect(saved[f.key], f.key).toBe(VALID[kind.key][f.key])
  49  |         await page.goto(`/branding?tab=${kind.tab}&search=${encodeURIComponent(original.name)}`)
  50  |         await expect(page.getByRole('row').filter({ hasText: original.name })).toContainText('Inactive')
  51  |       })
  52  |     })
  53  | 
  54  |     test(`${idFor(kind, 2)} A the name is read-only and the edit keeps what was not touched`, async ({ page, operator }) => {
  55  |       await withTemplate(operator, kind, async (original) => {
  56  |         const form = new TemplateForm(page, kind)
  57  |         await form.open(idOf(kind, original))
  58  |         await expect(form.name).toBeDisabled()
  59  |         await expect(form.name).toHaveValue(original.name)
  60  |         const short = SHORT[kind.key]
  61  |         await form.set(short.label, 'only this changed')
  62  |         await form.update.click()
  63  |         await expect(toast(page, kind.updated)).toBeVisible()
  64  |         const saved = await getTemplate(operator, kind, original.name)
  65  |         expect(saved[short.key]).toBe('only this changed')
  66  |         for (const f of kind.fields.filter((x) => x.key !== short.key)) expect(saved[f.key], f.key).toBe(original[f.key])
  67  |         expect(saved.status).toBe(original.status)
  68  |       })
  69  |     })
  70  | 
  71  |     test(`${idFor(kind, 5)} B required fields empty: one error each, summary, aria-invalid, no PUT`, async ({ page, operator }) => {
  72  |       const t = await getTemplate(operator, kind, kind.reader)
  73  |       const form = new TemplateForm(page, kind)
  74  |       await form.open(idOf(kind, t))
  75  |       for (const f of kind.fields) await form.set(f.label, '')
  76  |       await expectNoWrite(page, put(kind, idOf(kind, t)), () => form.update.click(), () => expect(form.summary).toBeVisible())
  77  |       for (const f of kind.fields) {
  78  |         await expect(form.error(f.label), f.label).toHaveText(f.required)
  79  |         await expect(form.field(f.label)).toHaveAttribute('aria-invalid', 'true')
  80  |       }
  81  |       await expect(form.summary).toContainText(new RegExp(`${kind.fields.length} fields need attention`))
  82  |       await expectNoRawTranslationKeys(page, `${kind.key} template form with every error`)
  83  |     })
  84  | 
  85  |     test(`${idFor(kind, 6)} C the short field needs 3 characters; 2 is refused, 3 is accepted`, async ({ page, operator }) => {
  86  |       const t = await getTemplate(operator, kind, kind.reader)
  87  |       const form = new TemplateForm(page, kind)
  88  |       await form.open(idOf(kind, t))
  89  |       const short = SHORT[kind.key]
  90  |       await form.set(short.label, 'ab')
  91  |       await expectNoWrite(page, put(kind, idOf(kind, t)), () => form.update.click(), () => expect(form.error(short.label)).toBeVisible())
  92  |       await expect(form.error(short.label)).toContainText(/at least 3 characters/)
  93  |       await form.set(short.label, 'abc')
  94  |       await expect(form.error(short.label)).toHaveCount(0)
  95  |     })
  96  | 
  97  |     test(`${idFor(kind, 7)} D unicode and emoji are saved as typed (counted in characters, not bytes)`, async ({ page, operator }) => {
  98  |       await withTemplate(operator, kind, async (original) => {
  99  |         const form = new TemplateForm(page, kind)
  100 |         await form.open(idOf(kind, original))
  101 |         const short = SHORT[kind.key]
  102 |         const text = 'Café ☕ 日本語 — 你好 😀 {{.OTP}}'
  103 |         await form.set(short.label, text)
  104 |         await form.update.click()
  105 |         await expect(toast(page, kind.updated)).toBeVisible()
  106 |         expect((await getTemplate(operator, kind, original.name))[short.key]).toBe(text)
  107 |         // And back out on the form: nothing is double-encoded.
  108 |         await form.open(idOf(kind, original))
  109 |         await expect(form.field(short.label)).toHaveValue(text)
  110 |       })
  111 |     })
  112 | 
  113 |     test(`${idFor(kind, 8)} D a whitespace-only body is refused on the form, nothing is sent`, async ({ page, operator }) => {
  114 |       knownBug('UIX-253', 'the template forms accept whitespace-only content and the email subject has no maximum')
  115 |       const body = kind.fields[kind.fields.length - 1]
  116 |       await withTemplate(operator, kind, async (original) => {
  117 |         const form = new TemplateForm(page, kind)
  118 |         await form.open(idOf(kind, original))
  119 |         await form.set(body.label, '     ')
  120 |         await expectNoWrite(page, put(kind, idOf(kind, original)), () => form.update.click(), () => expect(form.summary).toBeVisible())
  121 |         await expect(form.error(body.label)).toBeVisible()
  122 |       })
  123 |     })
  124 | 
  125 |     test(`${idFor(kind, 10)} A one success toast per save (the hook and the page both announce it)`, async ({ page, operator }) => {
  126 |       knownBug('UIX-254', 'saving a template shows the success toast twice')
  127 |       await withTemplate(operator, kind, async (original) => {
  128 |         const form = new TemplateForm(page, kind)
  129 |         await form.open(idOf(kind, original))
  130 |         await form.set(SHORT[kind.key].label, 'one toast')
  131 |         await form.update.click()
  132 |         await expect(toast(page, kind.updated)).toBeVisible()
  133 |         await expect(page).toHaveURL(new RegExp(`/branding\\?tab=${kind.tab}`))
> 134 |         await expect(page.locator('.Toastify__toast').filter({ hasText: kind.updated })).toHaveCount(1)
      |                                                                                          ^ Error: expect(locator).toHaveCount(expected) failed
  135 |       })
  136 |     })
  137 | 
  138 |     test(`${idFor(kind, 9)} D the server saves a very large body and returns it unchanged`, async ({ page, operator }) => {
  139 |       const big = kind.fields[kind.fields.length - 1]
  140 |       const body = `${'0123456789'.repeat(10_000)}`
  141 |       await withTemplate(operator, kind, async (original) => {
  142 |         const form = new TemplateForm(page, kind)
  143 |         await form.open(idOf(kind, original))
  144 |         await form.set(big.label, body)
  145 |         await form.update.click()
  146 |         await expect(toast(page, kind.updated)).toBeVisible()
  147 |         expect((await getTemplate(operator, kind, original.name))[big.key]).toHaveLength(body.length)
  148 |       })
  149 |     })
  150 | 
  151 |     test(`${idFor(kind, 12)} F double click Update Template sends exactly one PUT`, async ({ page, operator }) => {
  152 |       await withTemplate(operator, kind, async (original) => {
  153 |         const form = new TemplateForm(page, kind)
  154 |         await form.open(idOf(kind, original))
  155 |         await form.set(SHORT[kind.key].label, 'saved once')
  156 |         await expectExactlyOneWrite(page, put(kind, idOf(kind, original)), () => rapidClick(form.update), () => expect(toast(page, kind.updated)).toBeVisible())
  157 |       })
  158 |     })
  159 | 
  160 |     test(`${idFor(kind, 13)} G a 500 on save: the error is shown, the form keeps the edit and is usable again`, async ({ page, operator }) => {
  161 |       const t = await getTemplate(operator, kind, kind.reader)
  162 |       await page.route(`**${kind.api}/${idOf(kind, t)}`, (route) => (route.request().method() === 'PUT' ? route.fulfill(SERVER_ERROR) : route.fallback()))
  163 |       const form = new TemplateForm(page, kind)
  164 |       await form.open(idOf(kind, t))
  165 |       await form.set(SHORT[kind.key].label, 'not saved')
  166 |       await form.update.click()
  167 |       await expect(toast(page, SERVER_ERROR_TEXT)).toBeVisible()
  168 |       await expect(toast(page, kind.updated)).toHaveCount(0)
  169 |       await expect(page).toHaveURL(/\/edit$/)
  170 |       await expect(form.field(SHORT[kind.key].label)).toHaveValue('not saved')
  171 |       await expect(form.update).toBeEnabled()
  172 |       await expectNoRawTranslationKeys(page, `${kind.key} template form after a 500`)
  173 |     })
  174 | 
  175 |     test(`${idFor(kind, 14)} G a real 400 from the server: its reason is shown, the form keeps the edit, nothing is saved`, async ({ page, operator }) => {
  176 |       // The server's own rule, reached with a body the client let through: the
  177 |       // required body field is blanked on its way out.
  178 |       const required = kind.serverRequired
  179 |       await withTemplate(operator, kind, async (original) => {
  180 |         await page.route(`**${kind.api}/${idOf(kind, original)}`, async (route) => {
  181 |           if (route.request().method() !== 'PUT') return route.fallback()
  182 |           const body = JSON.parse(route.request().postData() ?? '{}')
  183 |           body[required.key] = ''
  184 |           return route.continue({ postData: JSON.stringify(body) })
  185 |         })
  186 |         const form = new TemplateForm(page, kind)
  187 |         await form.open(idOf(kind, original))
  188 |         await form.set(SHORT[kind.key].label, 'will be refused')
  189 |         const res = await expectExactlyOneWrite(page, put(kind, idOf(kind, original)), () => form.update.click(), () => expect(toast(page, /is required/i)).toBeVisible())
  190 |         expect(res.status()).toBe(400)
  191 |         await expect(toast(page, kind.updated)).toHaveCount(0)
  192 |         await expect(page).toHaveURL(/\/edit$/)
  193 |         await expect(form.field(SHORT[kind.key].label)).toHaveValue('will be refused')
  194 |         expect((await getTemplate(operator, kind, original.name))[required.key]).toBe(original[required.key])
  195 |       })
  196 |     })
  197 | 
  198 |     test(`${idFor(kind, 15)} G an unknown template id shows the not-found state, no crash, no raw keys`, async ({ page }) => {
  199 |       for (const id of ['11111111-2222-4333-8444-555555555555', 'not-a-uuid']) {
  200 |         await page.goto(`/branding/${kind.tab}/${id}/edit`)
  201 |         await expect(page.getByRole('heading', { name: /not found/i })).toBeVisible()
  202 |         await expect(page.getByRole('button', { name: 'Update Template' })).toHaveCount(0)
  203 |         await expectNoRawTranslationKeys(page, `${kind.key} template edit of ${id}`)
  204 |         await page.goto(`/branding/${kind.tab}/${id}`)
  205 |         await expect(page.getByRole('heading', { name: /not found/i })).toBeVisible()
  206 |       }
  207 |     })
  208 | 
  209 |     test(`${idFor(kind, 16)} J reload mid-edit asks first and drops the edit; Back asks Keep editing or Discard`, async ({ page, operator }) => {
  210 |       const t = await getTemplate(operator, kind, kind.reader)
  211 |       const form = new TemplateForm(page, kind)
  212 |       await form.open(idOf(kind, t))
  213 |       const short = SHORT[kind.key]
  214 |       await form.set(short.label, 'half typed')
  215 |       await expectNoWrite(
  216 |         page,
  217 |         put(kind, idOf(kind, t)),
  218 |         async () => {
  219 |           const prompted = page.waitForEvent('dialog').then(async (d) => {
  220 |             expect(d.type()).toBe('beforeunload')
  221 |             await d.accept()
  222 |           })
  223 |           await page.reload()
  224 |           await prompted
  225 |         },
  226 |         () => expect(form.update).toBeEnabled(),
  227 |       )
  228 |       await expect(form.field(short.label)).toHaveValue(t[short.key])
  229 |       await form.set(short.label, 'half typed again')
  230 |       await form.cancel.click()
  231 |       const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
  232 |       await dialog.getByRole('button', { name: 'Keep editing' }).click()
  233 |       await expect(form.field(short.label)).toHaveValue('half typed again')
  234 |       await page.getByRole('button', { name: `Back to ${kind.key === 'email' ? 'Email' : 'SMS'} Templates` }).click()
```