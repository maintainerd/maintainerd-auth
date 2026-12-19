# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: console/roles/policies.spec.ts >> role policies >> C-ROL-100 attach a policy: toast, listed, saved, one POST on a double click
- Location: tests/console/roles/policies.spec.ts:24:3

# Error details

```
Error: writes sent by the browser

expect(received).toHaveLength(expected)

Expected length: 1
Received length: 2
Received array:  ["POST /api/v1/roles/01a28c1d-6575-7159-9c50-133c73d7e0f0/policies/ba717cd4-e43b-41d4-8491-2b94d79d3511", "POST /api/v1/roles/01a28c1d-6575-7159-9c50-133c73d7e0f0/policies/ba717cd4-e43b-41d4-8491-2b94d79d3511"]
```

# Page snapshot

```yaml
- generic [active] [ref=f3e1]:
  - generic [ref=f3e2]:
    - generic [ref=f3e4]:
      - banner [ref=f3e5]:
        - generic [ref=f3e6]:
          - button [ref=f3e7]:
            - generic [ref=f3e8]: Toggle Sidebar
          - generic [ref=f3e10]:
            - generic [ref=f3e11]: Maintainerd-Auth
            - generic [ref=f3e12]: Identity and Access Management
          - generic [ref=f3e13]:
            - generic [ref=f3e14]:
              - generic [ref=f3e15]: E2E
              - generic [ref=f3e16]: Root
            - combobox [ref=f3e18]:
              - generic [ref=f3e19]: Search features
              - generic [ref=f3e20]: ⌘K
        - generic [ref=f3e21]:
          - button [ref=f3e22]: Create
          - button [ref=f3e23]
          - button [ref=f3e24]:
            - generic [ref=f3e25]: QA
            - generic [ref=f3e27]: qa-admin Tester
      - generic [ref=f3e31]:
        - generic [ref=f3e32]:
          - generic [ref=f3e33]: Overview
          - list [ref=f3e35]:
            - listitem [ref=f3e36]:
              - link [ref=f3e37] [cursor=pointer]:
                - /url: /dashboard
                - generic [ref=f3e43]: Dashboard
        - generic [ref=f3e44]:
          - generic [ref=f3e45]: Identity & Access
          - list [ref=f3e47]:
            - listitem [ref=f3e48]:
              - link [ref=f3e49] [cursor=pointer]:
                - /url: /user-management
                - generic [ref=f3e55]: User Management
            - listitem [ref=f3e56]:
              - link [ref=f3e57] [cursor=pointer]:
                - /url: /authentication
                - generic [ref=f3e61]: Authentication
        - generic [ref=f3e62]:
          - generic [ref=f3e63]: Applications & APIs
          - list [ref=f3e65]:
            - listitem [ref=f3e66]:
              - link [ref=f3e67] [cursor=pointer]:
                - /url: /applications
                - generic [ref=f3e72]: Applications
            - listitem [ref=f3e73]:
              - link [ref=f3e74] [cursor=pointer]:
                - /url: /apis-resources
                - generic [ref=f3e78]: APIs & Resources
        - generic [ref=f3e79]:
          - generic [ref=f3e80]: Security
          - list [ref=f3e82]:
            - listitem [ref=f3e83]:
              - link [ref=f3e84] [cursor=pointer]:
                - /url: /security
                - generic [ref=f3e87]: Security
        - generic [ref=f3e88]:
          - generic [ref=f3e89]: Branding & Messaging
          - list [ref=f3e91]:
            - listitem [ref=f3e92]:
              - link [ref=f3e93] [cursor=pointer]:
                - /url: /branding
                - generic [ref=f3e100]: Branding
            - listitem [ref=f3e101]:
              - link [ref=f3e102] [cursor=pointer]:
                - /url: /messaging
                - generic [ref=f3e106]: Messaging
        - generic [ref=f3e107]:
          - generic [ref=f3e108]: Operations
          - list [ref=f3e110]:
            - listitem [ref=f3e111]:
              - link [ref=f3e112] [cursor=pointer]:
                - /url: /events
                - generic [ref=f3e117]: Events & Webhooks
            - listitem [ref=f3e118]:
              - link [ref=f3e119] [cursor=pointer]:
                - /url: /monitoring
                - generic [ref=f3e123]: Monitoring
        - generic [ref=f3e124]:
          - generic [ref=f3e125]: Administration
          - list [ref=f3e127]:
            - listitem [ref=f3e128]:
              - link [ref=f3e129] [cursor=pointer]:
                - /url: /tenants
                - generic [ref=f3e134]: Tenants
            - listitem [ref=f3e135]:
              - link [ref=f3e136] [cursor=pointer]:
                - /url: /settings
                - generic [ref=f3e140]: Settings
      - main [ref=f3e141]:
        - main [ref=f3e142]:
          - generic [ref=f3e144]:
            - button [ref=f3e145]: Back to Roles
            - generic [ref=f3e147]:
              - generic [ref=f3e148]:
                - generic [ref=f3e153]:
                  - generic [ref=f3e154]:
                    - heading [level=1] [ref=f3e155]: qa-attach-d76b122b
                    - generic [ref=f3e156]: Active
                  - generic [ref=f3e158]: QA seeded role
                - generic [ref=f3e159]:
                  - button [ref=f3e160]: Edit
                  - button [ref=f3e161]:
                    - generic [ref=f3e162]: Open actions
              - generic [ref=f3e163]:
                - generic [ref=f3e164]:
                  - generic [ref=f3e165]: Type
                  - generic [ref=f3e168]: Custom Role
                - generic [ref=f3e169]:
                  - generic [ref=f3e170]: Created
                  - generic [ref=f3e173]: Dec 19, 2026
                - generic [ref=f3e174]:
                  - generic [ref=f3e175]: Last updated
                  - generic [ref=f3e178]: Dec 19, 2026
            - generic [ref=f3e179]:
              - tablist [ref=f3e180]:
                - tab [ref=f3e181]: Permissions
                - tab [ref=f3e182]: Users
                - tab [selected] [ref=f3e183]: Policies
              - tabpanel [ref=f3e184]:
                - generic [ref=f3e185]:
                  - generic [ref=f3e188]:
                    - generic [ref=f3e189]: Policies
                    - paragraph [ref=f3e193]: Every active user holding this role is a principal of these policies.
                  - generic [ref=f3e195]:
                    - button [ref=f3e197]: Attach policy
                    - generic [ref=f3e199]:
                      - button [ref=f3e206]:
                        - paragraph [ref=f3e207]: qa-pol-a39d0497
                        - paragraph [ref=f3e208]: QA seeded policy
                      - button [ref=f3e210]: Detach
    - region "Notifications Alt+T":
      - generic [ref=f3e211]:
        - alert [ref=f3e212] [cursor=pointer]:
          - text: Policy attached
          - button "close" [ref=f3e216]
          - progressbar [aria-hidden] [ref=f3e221]
        - alert [ref=f3e222] [cursor=pointer]:
          - text: A record with these values already exists
          - button "close" [ref=f3e226]
          - progressbar [aria-hidden] [ref=f3e231]
  - dialog [ref=f3e233]:
    - generic [ref=f3e234]:
      - heading "Attach a policy" [level=2] [ref=f3e235]
      - paragraph [ref=f3e236]: Its statements then apply to every active user holding this role.
    - group [ref=f3e237]:
      - generic [ref=f3e238]:
        - text: Policy
        - generic [ref=f3e239]: "*"
      - combobox "Policy *" [ref=f3e240]:
        - generic: Select a policy
    - generic [ref=f3e241]:
      - button "Cancel" [ref=f3e242]
      - button "Attach" [disabled]
    - button "Close" [ref=f3e243]
```

# Test source

```ts
  1  | import { expect, type Locator, type Page, type Request, type Response } from '@playwright/test'
  2  | 
  3  | // Double submit and rapid re-click (docs/qa/README.md, case D): however often
  4  | // the person clicks, the browser sends exactly one write.
  5  | 
  6  | export interface WriteMatch {
  7  |   method: 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  8  |   /** Matched against the request URL's pathname. */
  9  |   path: string | RegExp
  10 | }
  11 | 
  12 | function matches(request: Request, match: WriteMatch): boolean {
  13 |   if (request.method() !== match.method) return false
  14 |   const { pathname } = new URL(request.url())
  15 |   return typeof match.path === 'string' ? pathname === match.path : match.path.test(pathname)
  16 | }
  17 | 
  18 | /**
  19 |  * Runs `act`, waits for the first matching write to answer and for `settled`
  20 |  * (the UI state that follows it: a toast, a URL, a closed dialog), then asserts
  21 |  * that exactly one matching request left the browser. A duplicate is sent at
  22 |  * click time, so by the time the UI has settled it would have been counted.
  23 |  * Returns the one response.
  24 |  */
  25 | export async function expectExactlyOneWrite(
  26 |   page: Page,
  27 |   match: WriteMatch,
  28 |   act: () => Promise<unknown>,
  29 |   settled: () => Promise<unknown>,
  30 | ): Promise<Response> {
  31 |   const sent: Request[] = []
  32 |   const onRequest = (request: Request) => {
  33 |     if (matches(request, match)) sent.push(request)
  34 |   }
  35 |   page.on('request', onRequest)
  36 |   try {
  37 |     const response = page.waitForResponse((r) => matches(r.request(), match))
  38 |     await act()
  39 |     const first = await response
  40 |     await settled()
> 41 |     expect(sent.map((r) => `${r.method()} ${new URL(r.url()).pathname}`), 'writes sent by the browser').toHaveLength(1)
     |                                                                                                         ^ Error: writes sent by the browser
  42 |     return first
  43 |   } finally {
  44 |     page.off('request', onRequest)
  45 |   }
  46 | }
  47 | 
  48 | /**
  49 |  * Asserts that `act` sends no matching write at all (client-side validation,
  50 |  * a cancelled dialog). `settled` is the state that proves the act finished.
  51 |  */
  52 | export async function expectNoWrite(page: Page, match: WriteMatch, act: () => Promise<unknown>, settled: () => Promise<unknown>): Promise<void> {
  53 |   const sent: string[] = []
  54 |   const onRequest = (request: Request) => {
  55 |     if (matches(request, match)) sent.push(request.url())
  56 |   }
  57 |   page.on('request', onRequest)
  58 |   try {
  59 |     await act()
  60 |     await settled()
  61 |     expect(sent, 'no write may leave the browser').toEqual([])
  62 |   } finally {
  63 |     page.off('request', onRequest)
  64 |   }
  65 | }
  66 | 
  67 | /** Two clicks in a row with no pause between them: a double click on a submit button. */
  68 | export async function rapidClick(target: Locator): Promise<void> {
  69 |   await target.click({ clickCount: 2, delay: 0 })
  70 | }
  71 | 
```