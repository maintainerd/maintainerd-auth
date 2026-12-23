# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: console/security/access.spec.ts >> security: permission denied for a lesser role >> C-SEC-313 H an ip-restriction-rule:read-only admin sees the rules but no Add IP Rule or row actions; the browser is answered 403 to create, update, status and delete
- Location: tests/console/security/access.spec.ts:133:3

# Error details

```
Error: expect(locator).toHaveCount(expected) failed

Locator:  getByRole('button', { name: 'Add IP Rule' })
Expected: 0
Received: 1
Timeout:  5000ms

Call log:
  - Expect "toHaveCount" getByRole('button', { name: 'Add IP Rule' }) with timeout 5000ms
  - waiting for getByRole('button', { name: 'Add IP Rule' })
    14 × locator resolved to 1 element
       - unexpected value "1"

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
        - button "Help & resources" [ref=f3e22]
        - button "QA QA Tester" [ref=f3e23]:
          - generic [ref=f3e24]: QA
          - generic [ref=f3e26]: QA Tester
    - generic [ref=f3e30]:
      - generic [ref=f3e31]:
        - generic [ref=f3e32]: Overview
        - list [ref=f3e34]:
          - listitem [ref=f3e35]:
            - link "Dashboard" [ref=f3e36] [cursor=pointer]:
              - /url: /dashboard
      - generic [ref=f3e43]:
        - generic [ref=f3e44]: Identity & Access
        - list [ref=f3e46]:
          - listitem [ref=f3e47]:
            - link "User Management" [ref=f3e48] [cursor=pointer]:
              - /url: /user-management
      - generic [ref=f3e55]:
        - generic [ref=f3e56]: Security
        - list [ref=f3e58]:
          - listitem [ref=f3e59]:
            - link "Security" [ref=f3e60] [cursor=pointer]:
              - /url: /security
    - main [ref=f3e64]:
      - main [ref=f3e65]:
        - generic [ref=f3e66]:
          - generic [ref=f3e67]:
            - heading "Security" [level=1] [ref=f3e69]
            - paragraph [ref=f3e70]: Manage authentication policies, session settings, threat protection, and IP access controls.
          - generic [ref=f3e71]:
            - tablist [ref=f3e72]:
              - tab "Password Policy" [ref=f3e73]
              - tab "Multi-Factor Auth" [ref=f3e74]
              - tab "Account Lockout" [ref=f3e75]
              - tab "Sessions" [ref=f3e76]
              - tab "Tokens" [ref=f3e77]
              - tab "Registration" [ref=f3e78]
              - tab "Threat Protection" [ref=f3e79]
              - tab "IP Restrictions" [selected] [ref=f3e80]
            - tabpanel "IP Restrictions" [ref=f3e81]:
              - generic [ref=f3e82]:
                - generic [ref=f3e83]:
                  - generic [ref=f3e84]:
                    - textbox "Search IP rules by address or description…" [ref=f3e85]
                    - button "Filters" [ref=f3e86]
                  - generic [ref=f3e88]:
                    - button "Columns" [ref=f3e89]
                    - button "Add IP Rule" [ref=f3e90]
                - table [ref=f3e94]:
                  - rowgroup [ref=f3e102]:
                    - row [ref=f3e103]:
                      - columnheader [ref=f3e104]:
                        - button "IP Address/Range" [ref=f3e105]
                      - columnheader [ref=f3e106]:
                        - button "Description" [ref=f3e107]
                      - columnheader [ref=f3e108]:
                        - button "Type" [ref=f3e109]
                      - columnheader [ref=f3e110]:
                        - button "Status" [ref=f3e111]
                      - columnheader [ref=f3e112]:
                        - button "Created" [ref=f3e113]
                      - columnheader [ref=f3e114]
                  - rowgroup [ref=f3e115]:
                    - row [ref=f3e116]:
                      - cell "2001:db8:2662:950f::1" [ref=f3e117]
                      - cell "QA seeded rule" [ref=f3e119]
                      - cell "Deny" [ref=f3e121]
                      - cell "Active" [ref=f3e124]
                      - cell "3 seconds ago 12/23/2026" [ref=f3e128]:
                        - generic [ref=f3e129]:
                          - generic [ref=f3e130]: 3 seconds ago
                          - generic [ref=f3e131]: 12/23/2026
                      - cell [ref=f3e132]:
                        - button "Open menu" [ref=f3e134]
                - generic [ref=f3e136]:
                  - generic [ref=f3e137]:
                    - generic [ref=f3e138]:
                      - paragraph [ref=f3e139]: Rows per page
                      - combobox "Rows per page" [ref=f3e140]:
                        - generic: "50"
                    - generic [ref=f3e141]: 1-1 of 1 results
                  - generic [ref=f3e142]:
                    - button "Go to first page" [disabled]
                    - button "Go to previous page" [disabled]
                    - button "Go to next page" [disabled]
                    - button "Go to last page" [disabled]
  - region "Notifications Alt+T"
```

# Test source

```ts
  40  |     const lockout = await operator.api<Record<string, number>>('GET', settingById('lockout').api)
  41  |     await page.goto('/security?tab=lockout')
  42  |     await expect(page.getByRole('tabpanel')).toContainText(String(lockout.max_failed_attempts))
  43  |   })
  44  | 
  45  |   test('C-SEC-302 K keyboard only: the arrow keys move between the tabs, Tab reaches Configure, Enter opens the form', async ({ page }) => {
  46  |     await page.goto('/security?tab=password')
  47  |     await page.getByRole('tab', { name: 'Password Policy' }).focus()
  48  |     await page.keyboard.press('ArrowRight')
  49  |     await expect(page.getByRole('tab', { name: 'Multi-Factor Auth' })).toBeFocused()
  50  |     await page.keyboard.press('Enter')
  51  |     await expect(page.getByRole('tab', { name: 'Multi-Factor Auth' })).toHaveAttribute('aria-selected', 'true')
  52  |     const configure = page.getByRole('button', { name: 'Configure' })
  53  |     for (let i = 0; i < 6 && !(await configure.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
  54  |     await expect(configure).toBeFocused()
  55  |     await page.keyboard.press('Enter')
  56  |     await expect(page).toHaveURL(/\/security\/mfa\/configure$/)
  57  |   })
  58  | 
  59  |   test('C-SEC-303 A Configure on each tab opens its own form', async ({ page }) => {
  60  |     for (const s of SETTINGS) {
  61  |       await page.goto(`/security?tab=${s.tab}`)
  62  |       await page.getByRole('button', { name: 'Configure' }).click()
  63  |       await expect(page.getByRole('heading', { name: s.configureTitle })).toBeVisible()
  64  |     }
  65  |   })
  66  | 
  67  |   test('C-SEC-304 A the Signing Keys tab lists the active key; Mark compromised asks first and Cancel sends nothing', async ({ page, operator }) => {
  68  |     await page.goto('/security?tab=signing-keys')
  69  |     await expect(page.getByText(/Signing/).first()).toBeVisible()
  70  |     await expect(page.getByRole('button', { name: 'Rotate key' })).toBeVisible()
  71  |     const compromise = page.getByRole('button', { name: 'Mark compromised' }).first()
  72  |     await compromise.click()
  73  |     const dialog = page.getByRole('dialog')
  74  |     await expect(dialog).toBeVisible()
  75  |     await expectAccessible(page, 'mark compromised dialog', { include: '[role="dialog"]' })
  76  |     await expectNoRawTranslationKeys(page, 'mark compromised dialog')
  77  |     let sent = false
  78  |     page.on('request', (r) => {
  79  |       if (r.method() === 'POST' && /signing-keys/.test(r.url())) sent = true
  80  |     })
  81  |     await dialog.getByRole('button', { name: 'Cancel' }).click()
  82  |     await expect(dialog).toBeHidden()
  83  |     expect(sent, 'Cancel sends no request').toBe(false)
  84  |     expect((await operator.raw('GET', '/api/v1/oauth/signing-keys')).status()).toBe(200)
  85  |   })
  86  | 
  87  |   test('C-SEC-305 K and L axe and raw-key scan of the Signing Keys tab', async ({ page }) => {
  88  |     await page.goto('/security?tab=signing-keys')
  89  |     await expect(page.getByRole('button', { name: 'Rotate key' })).toBeVisible()
  90  |     await expectAccessible(page, 'signing keys', HEADER_KBD)
  91  |     await expectNoRawTranslationKeys(page, 'signing keys')
  92  |   })
  93  | })
  94  | 
  95  | test.describe('security: permission denied for a lesser role', () => {
  96  |   test('C-SEC-310 H a security-setting:read-only admin sees every settings tab but no Configure button; the configure routes are refused', async ({ page, operator, readyUser }) => {
  97  |     knownBug('UIX-259', 'menus and headers offer actions the signed-in role cannot perform (templates, webhooks, security, messaging)')
  98  |     const reader = await operator.role(['security-setting:read', 'user:read'], 'qa-sec-reader')
  99  |     const lesser = await readyUser({ roleIds: [reader.id], totp: true })
  100 |     await signInToConsole(page, lesser)
  101 |     for (const s of SETTINGS) {
  102 |       await page.goto(`/security?tab=${s.tab}`)
  103 |       await expect(page.getByRole('tabpanel', { name: s.tabLabel })).toBeVisible()
  104 |       await expect(page.getByText('Loading')).toHaveCount(0)
  105 |       await expect(page.getByRole('button', { name: 'Configure' }), `Configure on ${s.tab}`).toHaveCount(0)
  106 |       await page.goto(`/security/${s.id}/configure`)
  107 |       await expect(page.getByRole('heading', { name: "You don't have access" }), s.id).toBeVisible()
  108 |     }
  109 |   })
  110 | 
  111 |   test('C-SEC-311 H the same admin\'s browser reads every setting and is answered 403 to every save; nothing changes', async ({ page, operator, readyUser }) => {
  112 |     const reader = await operator.role(['security-setting:read', 'user:read'], 'qa-sec-reader')
  113 |     const lesser = await readyUser({ roleIds: [reader.id], totp: true })
  114 |     const setting = settingById('token')
  115 |     await withSetting(operator, setting, async (original) => {
  116 |       await signInToConsole(page, lesser)
  117 |       for (const s of SETTINGS) expect((await pageFetch(page, 'GET', s.api)).status, `GET ${s.id}`).toBe(200)
  118 |       for (const s of SETTINGS) expect((await pageFetch(page, 'PUT', s.api, { [s.benign.key]: s.benign.value })).status, `PUT ${s.id}`).toBe(403)
  119 |       expect((await operator.api<Record<string, unknown>>('GET', setting.api)).clock_skew_leeway_seconds).toBe(original.clock_skew_leeway_seconds)
  120 |     })
  121 |   })
  122 | 
  123 |   test('C-SEC-312 H an admin with no security permission gets "You don\'t have access" on /security and 403 from every setting', async ({ page, operator, readyUser }) => {
  124 |     const none = await operator.role(['user:read'], 'qa-sec-none')
  125 |     const lesser = await readyUser({ roleIds: [none.id], totp: true })
  126 |     await signInToConsole(page, lesser)
  127 |     await page.goto('/security')
  128 |     await expect(page.getByRole('heading', { name: "You don't have access" })).toBeVisible()
  129 |     for (const s of SETTINGS) expect((await pageFetch(page, 'GET', s.api)).status, s.id).toBe(403)
  130 |     expect((await pageFetch(page, 'GET', IP_API)).status).toBe(403)
  131 |   })
  132 | 
  133 |   test('C-SEC-313 H an ip-restriction-rule:read-only admin sees the rules but no Add IP Rule or row actions; the browser is answered 403 to create, update, status and delete', async ({ page, operator, readyUser, rules }) => {
  134 |     knownBug('UIX-259', 'menus and headers offer actions the signed-in role cannot perform (templates, webhooks, security, messaging)')
  135 |     const reader = await operator.role(['ip-restriction-rule:read', 'user:read'], 'qa-ip-reader')
  136 |     const lesser = await readyUser({ roleIds: [reader.id], totp: true })
  137 |     const rule = await rules.seed()
  138 |     await signInToConsole(page, lesser)
  139 |     const row = await ruleRow(page, rule.ip_address)
> 140 |     await expect(page.getByRole('button', { name: 'Add IP Rule' })).toHaveCount(0)
      |                                                                     ^ Error: expect(locator).toHaveCount(expected) failed
  141 |     await row.getByRole('button', { name: 'Open menu' }).click().catch(() => undefined)
  142 |     for (const item of ['Edit Rule', 'Activate Rule', 'Deactivate Rule', 'Delete Rule']) await expect(page.getByRole('menuitem', { name: item }), item).toHaveCount(0)
  143 |     await page.keyboard.press('Escape')
  144 |     const body = { ip_address: uniqueIp(), type: 'deny', description: 'hijack', status: 'active' }
  145 |     expect((await pageFetch(page, 'POST', IP_API, body)).status).toBe(403)
  146 |     expect((await pageFetch(page, 'PUT', `${IP_API}/${rule.ip_restriction_rule_id}`, body)).status).toBe(403)
  147 |     expect((await pageFetch(page, 'PATCH', `${IP_API}/${rule.ip_restriction_rule_id}/status`, { status: 'inactive' })).status).toBe(403)
  148 |     expect((await pageFetch(page, 'DELETE', `${IP_API}/${rule.ip_restriction_rule_id}`)).status).toBe(403)
  149 |     expect((await operator.api<IpRule>('GET', `${IP_API}/${rule.ip_restriction_rule_id}`)).status).toBe('active')
  150 |   })
  151 | 
  152 |   test('C-SEC-314 H a lesser admin cannot rotate, retire or compromise a signing key', async ({ page, operator, readyUser }) => {
  153 |     const reader = await operator.role(['security-setting:read', 'user:read'], 'qa-key-reader')
  154 |     const lesser = await readyUser({ roleIds: [reader.id], totp: true })
  155 |     await signInToConsole(page, lesser)
  156 |     await page.goto('/security?tab=signing-keys')
  157 |     await expect(page.getByRole('button', { name: 'Rotate key' })).toHaveCount(0)
  158 |     expect((await pageFetch(page, 'POST', '/api/v1/oauth/signing-keys/rotate', {})).status).toBe(403)
  159 |     expect((await pageFetch(page, 'POST', '/api/v1/oauth/signing-keys/no-such-kid/retire', {})).status).toBe(403)
  160 |     expect((await pageFetch(page, 'POST', '/api/v1/oauth/signing-keys/no-such-kid/compromise', {})).status).toBe(403)
  161 |   })
  162 | })
  163 | 
```