# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: console/security/settings.spec.ts >> Account Lockout configure page >> C-SEC-40 D a value that cannot be stored (2147483648) is refused on Progression Reset (hours)
- Location: tests/console/security/settings.spec.ts:228:5

# Error details

```
Error: expect(received).toBe(expected) // Object.is equality

Expected: 400
Received: 200
```

# Page snapshot

```yaml
- generic [ref=f2e2]:
  - generic [ref=f2e4]:
    - banner [ref=f2e5]:
      - generic [ref=f2e6]:
        - button "Toggle Sidebar" [ref=f2e7]
        - img "Maintainerd-Auth" [ref=f2e9]
        - generic [ref=f2e10]:
          - generic [ref=f2e11]: Maintainerd-Auth
          - generic [ref=f2e12]: Identity and Access Management
        - generic [ref=f2e13]:
          - generic "Current tenant" [ref=f2e14]:
            - generic [ref=f2e15]: E2E
            - generic [ref=f2e16]: Root
          - combobox "Search features" [ref=f2e18]:
            - generic [ref=f2e20]: ⌘K
      - generic [ref=f2e21]:
        - button "Create" [ref=f2e22]
        - button "Help & resources" [ref=f2e23]
        - button "QA qa-admin Tester" [ref=f2e24]:
          - generic [ref=f2e25]: QA
          - generic [ref=f2e27]: qa-admin Tester
    - generic [ref=f2e31]:
      - generic [ref=f2e32]:
        - generic [ref=f2e33]: Overview
        - list [ref=f2e35]:
          - listitem [ref=f2e36]:
            - link "Dashboard" [ref=f2e37] [cursor=pointer]:
              - /url: /dashboard
      - generic [ref=f2e44]:
        - generic [ref=f2e45]: Identity & Access
        - list [ref=f2e47]:
          - listitem [ref=f2e48]:
            - link "User Management" [ref=f2e49] [cursor=pointer]:
              - /url: /user-management
          - listitem [ref=f2e56]:
            - link "Authentication" [ref=f2e57] [cursor=pointer]:
              - /url: /authentication
      - generic [ref=f2e62]:
        - generic [ref=f2e63]: Applications & APIs
        - list [ref=f2e65]:
          - listitem [ref=f2e66]:
            - link "Applications" [ref=f2e67] [cursor=pointer]:
              - /url: /applications
          - listitem [ref=f2e73]:
            - link "APIs & Resources" [ref=f2e74] [cursor=pointer]:
              - /url: /apis-resources
      - generic [ref=f2e79]:
        - generic [ref=f2e80]: Security
        - list [ref=f2e82]:
          - listitem [ref=f2e83]:
            - link "Security" [ref=f2e84] [cursor=pointer]:
              - /url: /security
      - generic [ref=f2e88]:
        - generic [ref=f2e89]: Branding & Messaging
        - list [ref=f2e91]:
          - listitem [ref=f2e92]:
            - link "Branding" [ref=f2e93] [cursor=pointer]:
              - /url: /branding
          - listitem [ref=f2e101]:
            - link "Messaging" [ref=f2e102] [cursor=pointer]:
              - /url: /messaging
      - generic [ref=f2e107]:
        - generic [ref=f2e108]: Operations
        - list [ref=f2e110]:
          - listitem [ref=f2e111]:
            - link "Events & Webhooks" [ref=f2e112] [cursor=pointer]:
              - /url: /events
          - listitem [ref=f2e118]:
            - link "Monitoring" [ref=f2e119] [cursor=pointer]:
              - /url: /monitoring
      - generic [ref=f2e124]:
        - generic [ref=f2e125]: Administration
        - list [ref=f2e127]:
          - listitem [ref=f2e128]:
            - link "Tenants" [ref=f2e129] [cursor=pointer]:
              - /url: /tenants
          - listitem [ref=f2e135]:
            - link "Settings" [ref=f2e136] [cursor=pointer]:
              - /url: /settings
    - main [ref=f2e141]:
      - main [ref=f2e142]:
        - generic [ref=f2e144]:
          - generic [ref=f2e145]:
            - heading "Dashboard" [level=1] [ref=f2e146]
            - paragraph [ref=f2e147]: Monitor tenant identity posture, application access, and authentication activity for Maintainerd.
          - alert [ref=f2e148]:
            - paragraph [ref=f2e153]: Two-factor authentication is enabled
          - generic [ref=f2e154]:
            - generic [ref=f2e157]:
              - paragraph [ref=f2e158]: Users
              - paragraph [ref=f2e159]: "153"
              - paragraph [ref=f2e160]: 153 active / 0 pending
            - generic [ref=f2e169]:
              - paragraph [ref=f2e170]: Applications
              - paragraph [ref=f2e171]: "4"
              - paragraph [ref=f2e172]: 4 active clients
            - generic [ref=f2e180]:
              - paragraph [ref=f2e181]: Sign-ins (24h)
              - paragraph [ref=f2e182]: "400"
              - paragraph [ref=f2e183]: Successful authentication events
            - generic [ref=f2e189]:
              - paragraph [ref=f2e190]: Failed sign-ins (24h)
              - paragraph [ref=f2e191]: "6"
              - paragraph [ref=f2e192]: 0 account lockouts to date
          - generic [ref=f2e196]:
            - generic [ref=f2e197]:
              - generic [ref=f2e198]: IAM Shortcuts
              - generic [ref=f2e202]: Common control-plane workflows for identity and access administration
            - generic [ref=f2e204]:
              - button "Users & Roles Manage identities and access grants" [ref=f2e205]:
                - generic [ref=f2e213]:
                  - generic [ref=f2e214]: Users & Roles
                  - generic [ref=f2e215]: Manage identities and access grants
              - button "Security Policies Review MFA, sessions, and threat controls" [ref=f2e218]:
                - generic [ref=f2e223]:
                  - generic [ref=f2e224]: Security Policies
                  - generic [ref=f2e225]: Review MFA, sessions, and threat controls
              - button "Services & APIs Register protected resources" [ref=f2e228]:
                - generic [ref=f2e234]:
                  - generic [ref=f2e235]: Services & APIs
                  - generic [ref=f2e236]: Register protected resources
              - button "Identity Providers Connect enterprise and social IdPs" [ref=f2e239]:
                - generic [ref=f2e245]:
                  - generic [ref=f2e246]: Identity Providers
                  - generic [ref=f2e247]: Connect enterprise and social IdPs
          - generic [ref=f2e250]:
            - generic [ref=f2e251]:
              - generic [ref=f2e252]: Application Access
              - generic [ref=f2e255]: Connect applications to Maintainerd using standard protocols
            - generic [ref=f2e256]:
              - generic [ref=f2e257]:
                - generic [ref=f2e259]:
                  - generic [ref=f2e260]: OAuth 2.0 / OpenID Connect
                  - generic [ref=f2e261]: Standard authentication flows
                - generic [ref=f2e266]:
                  - generic [ref=f2e267]: REST APIs
                  - generic [ref=f2e268]: Direct API integration
              - generic [ref=f2e272]:
                - button "Create OAuth Client" [ref=f2e273]
                - button "View Documentation" [ref=f2e274]
          - generic [ref=f2e275]:
            - generic [ref=f2e276]:
              - generic [ref=f2e277]: Security Posture
              - generic [ref=f2e280]: Configure authentication policy, session controls, and access protections
            - generic [ref=f2e282]:
              - button "Multi-Factor Auth Require a second authentication factor" [ref=f2e283]:
                - generic [ref=f2e289]:
                  - generic [ref=f2e290]: Multi-Factor Auth
                  - generic [ref=f2e291]: Require a second authentication factor
              - button "Password Policy Set password strength requirements" [ref=f2e294]:
                - generic [ref=f2e300]:
                  - generic [ref=f2e301]: Password Policy
                  - generic [ref=f2e302]: Set password strength requirements
              - button "Sessions Session lifetime and concurrency limits" [ref=f2e305]:
                - generic [ref=f2e311]:
                  - generic [ref=f2e312]: Sessions
                  - generic [ref=f2e313]: Session lifetime and concurrency limits
              - button "Threat Protection Detect and block suspicious activity" [ref=f2e316]:
                - generic [ref=f2e321]:
                  - generic [ref=f2e322]: Threat Protection
                  - generic [ref=f2e323]: Detect and block suspicious activity
              - button "IP Restrictions Allow or block access by IP range" [ref=f2e326]:
                - generic [ref=f2e332]:
                  - generic [ref=f2e333]: IP Restrictions
                  - generic [ref=f2e334]: Allow or block access by IP range
          - generic [ref=f2e337]:
            - generic [ref=f2e338]:
              - generic [ref=f2e339]:
                - generic [ref=f2e340]: Recent Activity
                - generic [ref=f2e343]: Latest authentication and security events
              - button "View all" [ref=f2e344]
            - generic [ref=f2e346]:
              - generic [ref=f2e351]:
                - paragraph [ref=f2e354]: Privilege permissions changed
                - generic [ref=f2e355]:
                  - generic [ref=f2e356]: now
                  - generic [ref=f2e357]: 10.40.12.94
              - generic [ref=f2e365]:
                - paragraph [ref=f2e368]: User created
                - generic [ref=f2e369]:
                  - generic [ref=f2e370]: now
                  - generic [ref=f2e371]: 10.40.12.94
              - generic [ref=f2e379]:
                - paragraph [ref=f2e382]: Authn oauth token exchange
                - generic [ref=f2e383]:
                  - generic [ref=f2e384]: now
                  - generic [ref=f2e385]: 10.219.121.120
              - generic [ref=f2e393]:
                - paragraph [ref=f2e396]: Authn oauth authorize
                - generic [ref=f2e397]:
                  - generic [ref=f2e398]: 1 second ago
                  - generic [ref=f2e399]: 10.219.121.120
              - generic [ref=f2e407]:
                - paragraph [ref=f2e410]: Authn login success
                - generic [ref=f2e411]:
                  - generic [ref=f2e412]: 1 second ago
                  - generic [ref=f2e413]: 10.219.121.120
  - region "Notifications Alt+T"
```

# Test source

```ts
  132 |         await expect(form.number(setting.benign.label)).toHaveValue(String(original[setting.benign.key]))
  133 |         await form.number(setting.benign.label).fill(String(setting.benign.value))
  134 |         await form.cancel.click()
  135 |         const dialog = page.getByRole('dialog', { name: 'Discard changes?' })
  136 |         await dialog.getByRole('button', { name: 'Keep editing' }).click()
  137 |         await expect(form.number(setting.benign.label)).toHaveValue(String(setting.benign.value))
  138 |         await page.getByRole('button', { name: new RegExp(`^Back to `) }).first().click()
  139 |         await dialog.getByRole('button', { name: 'Discard changes' }).click()
  140 |         await expect(page).toHaveURL(new RegExp(`/security\\?tab=${setting.tab}$`))
  141 |         expect((await operator.api<Record<string, unknown>>('GET', setting.api))[setting.benign.key]).toBe(original[setting.benign.key])
  142 | 
  143 |         await form.open()
  144 |         await form.number(setting.benign.label).fill(String(setting.benign.value))
  145 |         await form.save.click()
  146 |         await expect(toast(page, setting.saved)).toBeVisible()
  147 |         await expectNoWrite(page, put(setting), () => page.evaluate(() => history.back()), () => expect(page).toHaveURL(new RegExp(`/security/${setting.id}/configure$`)))
  148 |       })
  149 |     })
  150 | 
  151 |     test(`${id(7)} K keyboard only: reach the field with Tab, type, Enter saves`, async ({ page, operator }) => {
  152 |       await withSetting(operator, setting, async () => {
  153 |         const form = new ConfigPage(page, setting)
  154 |         await form.open()
  155 |         const target = form.number(setting.benign.label)
  156 |         await page.getByRole('button', { name: new RegExp('^Back to ') }).first().focus()
  157 |         for (let i = 0; i < 40 && !(await target.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
  158 |         await expect(target).toBeFocused()
  159 |         await page.keyboard.press('ControlOrMeta+A')
  160 |         await page.keyboard.type(String(setting.benign.value))
  161 |         await page.keyboard.press('Enter')
  162 |         await expect(toast(page, setting.saved)).toBeVisible()
  163 |         expect((await operator.api<Record<string, unknown>>('GET', setting.api))[setting.benign.key]).toBe(setting.benign.value)
  164 |       })
  165 |     })
  166 | 
  167 |     test(`${id(8)} K and L axe and raw-key scan: the view tab, the form, the form after a refusal, the discard dialog`, async ({ page }) => {
  168 |       const form = new ConfigPage(page, setting)
  169 |       const opts = HEADER_KBD
  170 |       await page.goto(`/security?tab=${setting.tab}`)
  171 |       await expect(page.getByRole('tabpanel', { name: setting.tabLabel })).toBeVisible()
  172 |       await expect(page.getByText('Loading')).toHaveCount(0)
  173 |       await expectAccessible(page, `/security?tab=${setting.tab}`, HEADER_KBD)
  174 |       await expectNoRawTranslationKeys(page, `/security?tab=${setting.tab}`)
  175 |       await form.open()
  176 |       await expectAccessible(page, `/security/${setting.id}/configure`, opts)
  177 |       await expectNoRawTranslationKeys(page, `/security/${setting.id}/configure`)
  178 |       // The state with a refusal on screen: the server's 400 (stubbed) as a toast, the form still filled.
  179 |       await page.route(`**${setting.api}`, (route) =>
  180 |         route.request().method() === 'PUT'
  181 |           ? route.fulfill({ status: 400, json: { success: false, error: 'Validation failed', details: { [setting.benign.key]: 'must be within the allowed range' } } })
  182 |           : route.fallback(),
  183 |       )
  184 |       await form.number(setting.benign.label).fill(String(setting.benign.value))
  185 |       await form.save.click()
  186 |       await expect(toast(page, /Validation failed|allowed range/i).first()).toBeVisible()
  187 |       await expectNoRawTranslationKeys(page, `/security/${setting.id}/configure with the refusal toast`)
  188 |       await page.locator('.Toastify__close-button').first().click()
  189 |       await expect(page.locator('.Toastify__toast')).toHaveCount(0)
  190 |       await expectAccessible(page, `/security/${setting.id}/configure after a refusal`, opts)
  191 |       await expectNoRawTranslationKeys(page, `/security/${setting.id}/configure after a refusal`)
  192 |       await form.number(setting.benign.label).fill(String(setting.benign.value + 2))
  193 |       await form.cancel.click()
  194 |       await expect(page.getByRole('dialog', { name: 'Discard changes?' })).toBeVisible()
  195 |       await expectAccessible(page, 'discard dialog', { include: '[role="dialog"]' })
  196 |       await expectNoRawTranslationKeys(page, 'discard dialog')
  197 |     })
  198 | 
  199 |     test(`${id(9)} D the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value`, async ({ operator }) => {
  200 |       await withSetting(operator, setting, async () => {
  201 |         for (const f of setting.numbers) {
  202 |           const refused: number[] = []
  203 |           if (f.server.min !== undefined) refused.push(f.server.min - 1)
  204 |           if (f.server.max !== undefined) refused.push(f.server.max + 1)
  205 |           for (const value of refused) {
  206 |             expect((await operator.raw('PUT', setting.api, { [f.key]: value })).status(), `${f.key} = ${value}`).toBe(400)
  207 |           }
  208 |         }
  209 |         for (const value of [-1, 1.5, 'x']) {
  210 |           expect((await operator.raw('PUT', setting.api, { [setting.benign.key]: value })).status(), `${setting.benign.key} = ${JSON.stringify(value)}`).toBe(400)
  211 |         }
  212 |         // Only fields that cannot disturb another spec have a limit written (NumberField.safe).
  213 |         // The minimums first, then the maximums in the opposite order: min_length may not pass
  214 |         // max_length, nor a step-up threshold the block threshold, on the way.
  215 |         for (const bound of ['min', 'max'] as const) {
  216 |           const fields = setting.numbers.filter((f) => f.safe)
  217 |           for (const f of bound === 'min' ? fields : [...fields].reverse()) {
  218 |             const value = f.server[bound]
  219 |             if (value === undefined) continue
  220 |             const res = await operator.raw('PUT', setting.api, { [f.key]: value })
  221 |             expect(res.status(), `${f.key} = ${value} → ${await res.text()}`).toBe(200)
  222 |             expect((await operator.api<Record<string, unknown>>('GET', setting.api))[f.key], f.key).toBe(value)
  223 |           }
  224 |         }
  225 |       })
  226 |     })
  227 | 
  228 |     test(`${id(0)} D a value that cannot be stored (2147483648) is refused on ${setting.benign.label}`, async ({ operator }) => {
  229 |       const f = setting.numbers.find((n) => n.key === setting.benign.key)!
  230 |       if (f.server.max === undefined) knownBug('PLT-052', 'security settings without a maximum accept any number, however large (2147483648 hours of lockout reset, 2147483648 sessions)')
  231 |       await withSetting(operator, setting, async () => {
> 232 |         expect((await operator.raw('PUT', setting.api, { [setting.benign.key]: 2 ** 31 })).status()).toBe(400)
      |                                                                                                      ^ Error: expect(received).toBe(expected) // Object.is equality
  233 |       })
  234 |     })
  235 |   })
  236 | })
  237 | 
```