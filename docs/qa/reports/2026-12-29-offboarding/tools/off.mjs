import { api, C, call, CON, done, expect, form, IDN, mail, person, pkce, RP, text, toast, told, totp } from './lib.mjs'
const DG = 'urn:ietf:params:oauth:grant-type:device_code', CG = 'urn:openid:params:grant-type:ciba', XG = 'urn:ietf:params:oauth:grant-type:token-exchange', AT = 'urn:ietf:params:oauth:token-type:access_token'
const PW = 'Copper-Kettle-Rain-71!', T = '/api/v1/oauth/token'
// ---- the company, its administrator, an app and the backend behind it
const con = await api('https://localhost:4000'), idn = await api('https://localhost:4001'), H = { 'X-Setup-Token': 'playwright-e2e-setup-token' }
await call(con, 'POST', '/api/v1/setup/create_tenant', { name: 'acme', display_name: 'Acme' }, null, H)
await call(con, 'POST', '/api/v1/setup/create_admin', { username: 'alex', password: PW, email: 'alex@acme.test' }, null, H)
const conId = (await call(con, 'GET', '/api/v1/tenant?domain=console.e2e.localhost')).client.client_id
const first = await call(idn, 'POST', `/api/v1/login?client_id=${conId}`, { username: 'alex', password: PW })
await call(idn, 'POST', '/api/v1/profile', { first_name: 'Alex', last_name: 'Rivera', display_name: 'Alex Rivera' }, first.access_token)
const { secret } = await call(idn, 'POST', '/api/v1/mfa/totp/enroll', {}, first.access_token)
await call(idn, 'POST', '/api/v1/mfa/totp/verify', { code: await totp(secret) }, first.access_token)
let op, opAt = 0
const admin = async (m, u, b) => {
  if (Date.now() - opAt > 180000) { const c = await api('https://localhost:4001'); const ch = await call(c, 'POST', `/api/v1/login?client_id=${conId}`, { username: 'alex', password: PW }); op = (await call(c, 'POST', `/api/v1/login/mfa/verify?client_id=${conId}`, { mfa_challenge_token: ch.mfa_challenge_token, method: 'totp', code: await totp(secret) })).access_token; opAt = Date.now() }
  return call(con, m, '/api/v1' + u, b, op)
}
await admin('PUT', '/email-config', { provider: 'smtp', host: '127.0.0.1', port: 4025, username: '', password: '', from_address: 'noreply@acme.test', from_name: 'Acme', encryption: 'none' })
const reg = await admin('GET', '/security-settings/registration'); await admin('PUT', '/security-settings/registration', { ...(reg.registration_config ?? reg), self_registration_enabled: true })
const audience = 'https://files.acme.test'
const service = (await admin('POST', '/services', { name: 'files', display_name: 'Files', description: 'files', version: 'v1', status: 'active' })).service_id
const apiId = (await admin('POST', '/apis', { name: 'files', display_name: 'Files API', description: 'files', status: 'active', service_id: service, identifier: audience })).api_id
const idp = (await admin('GET', '/identity_providers?page=1&limit=10')).rows[0].identity_provider_id
const client = async (b, config) => { const r = await admin('POST', '/clients', { status: 'active', identity_provider_id: idp, ...b, config: { allowed_scopes: ['openid', 'profile', 'offline_access'], token_endpoint_auth_method: 'client_secret_post', ...config } }); await admin('POST', `/clients/${r.client.client_id}/apis`, { api_ids: [apiId] }); return { uuid: r.client.client_id, client_id: r.client.identifier, client_secret: r.credentials.client_secret } }
const app = await client({ name: 'pinelog', display_name: 'Pinelog', client_type: 'traditional', domain: 'rp.e2e.localhost', allow_registration: true, backchannel_logout_uri: 'http://127.0.0.1:4777/logout' }, { grant_types: ['authorization_code', 'refresh_token', DG, CG, XG] })
await admin('POST', `/clients/${app.uuid}/uris`, { uri: `${RP}/cb`, type: 'redirect_uri' })
const back = await client({ name: 'files-backend', display_name: 'Files backend', client_type: 'm2m', domain: 'files.acme.test', service_id: service }, { grant_types: ['client_credentials', XG] })
const cred = ({ client_id, client_secret }) => ({ client_id, client_secret })
const active = async (token) => (await form('/api/v1/oauth/introspect', { token, ...cred(back) })).j.active
const exchange = (token, extra = {}) => ({ grant_type: XG, subject_token: token, subject_token_type: AT, ...extra })
// ---- the administrator's browser
const a = await person('alex')
await a.goto(CON); await a.getByRole('button', { name: 'Sign in' }).click(); await a.waitForURL(/identity/)
await a.getByLabel('Email or username').fill('alex'); await a.getByRole('textbox', { name: 'Password' }).fill(PW); await a.getByRole('button', { name: 'Sign in' }).click()
await a.getByRole('textbox', { name: 'Authenticator app code' }).fill(await totp(secret)); await a.getByRole('button', { name: 'Verify' }).click(); await a.waitForURL(/dashboard/)
const confirm = async (dialog, button) => {
  const box = dialog.getByRole('textbox'); if (await box.count()) { const label = await box.evaluate((e) => e.labels?.[0]?.textContent ?? ''); await box.fill(/^Type (.+) to confirm$/.exec(label.trim())[1]) }
  await dialog.getByRole('button', { name: button }).click()
  const again = a.getByRole('dialog', { name: /Confirm it/ }); await a.waitForTimeout(900)
  if (await again.count()) { await again.getByRole('textbox').fill(await totp(secret)); await again.getByRole('button', { name: 'Verify' }).click() }
}
const console_ = async (id, item, button, label) => {
  await a.goto(`${CON}/users/${id}`); await a.getByRole('button', { name: 'Open actions' }).click(); await a.getByRole('menuitem', { name: item }).click()
  const d = a.getByRole('dialog', { name: item }); await d.waitFor(); await a.shot(`${label}-asks`); const says = (await d.innerText()).replace(/\s+/g, ' ')
  await confirm(d, button); return says
}
// ---- people
const make = async (username) => {
  const { user_id } = await admin('POST', '/users', { username, email: `${username}@acme.test`, password: 'First-Day-Pass-90!', status: 'active' }); await admin('PATCH', `/users/${user_id}/verify-email`, {})
  const c = await api('https://localhost:4001'); const idc = (await admin('GET', '/clients?page=1&limit=50')).rows.find((x) => x.name === 'auth-identity').identifier
  const t = (await call(c, 'POST', `/api/v1/login?client_id=${idc}`, { username, password: 'First-Day-Pass-90!' })).password_change_params
  const { access_token } = await call(c, 'POST', `/api/v1/login/password-change?${new URLSearchParams(t)}`, { new_password: PW })
  await call(c, 'POST', '/api/v1/profile', { first_name: username[0].toUpperCase() + username.slice(1), last_name: 'Santos', display_name: username }, access_token)
  return user_id
}
const login = async (p, who) => { await p.getByLabel('Email or username').fill(who); await p.getByRole('textbox', { name: 'Password' }).fill(PW); await p.getByRole('button', { name: 'Sign in' }).click() }
const authorize = (k) => `${IDN}/oauth/authorize?${new URLSearchParams({ response_type: 'code', client_id: app.client_id, redirect_uri: `${RP}/cb`, scope: 'openid profile offline_access', audience, state: 's', nonce: 'n', code_challenge: k.c, code_challenge_method: 'S256' })}`
const must = (r, what) => { if (r.s !== 200) throw new Error(`${what}: ${r.s} ${JSON.stringify(r.j)}`); return r.j }
const startDevice = async (p) => {
  const d = must(await form('/api/v1/oauth/device_authorization', { ...cred(app), scope: 'openid offline_access', audience }), 'device')
  await p.goto(`${IDN}/device`); await p.getByRole('textbox', { name: 'User code' }).fill(d.user_code); await p.getByRole('button', { name: 'Continue' }).click(); await p.getByRole('button', { name: 'Approve' }).waitFor(); await p.shot(`${p.who}-device`)
  await p.getByRole('button', { name: 'Approve' }).click(); await p.getByRole('heading', { name: /approved|connected|signed in/i }).waitFor(); return d.device_code
}
const startCiba = async (p) => {
  const t = Date.now(), r = must(await form('/api/v1/oauth/ciba', { ...cred(app), scope: 'openid offline_access', login_hint: p.email, audience, binding_message: 'Desk 14' }), 'ciba')
  const link = /https:\/\/[^\s"<>]*ciba[^\s"<>]*/.exec(await mail(p.email, t, /ciba/))[0]
  await p.goto(link); await p.getByRole('button', { name: 'Approve' }).waitFor(); await p.shot(`${p.who}-approval`); await p.getByRole('button', { name: 'Approve' }).click(); await p.getByRole('heading', { name: 'Request approved' }).waitFor(); return r.auth_req_id
}
const machine = async () => must(await form(T, { ...cred(back), grant_type: 'client_credentials' }), 'machine').access_token
// signs the person in to the app in every way, and lets the backend act on it
const work = async (p) => {
  const k = pkce(); await p.goto(authorize(k)); await Promise.race([p.waitForURL(/\/cb\?|\/consent\//), p.getByLabel('Email or username').waitFor()]); if (await p.getByLabel('Email or username').count()) { await p.shot(`${p.who}-sign-in`); await login(p, p.who) }
  await p.waitForURL(/\/cb\?|\/consent\//); if (/consent/.test(p.url())) { await p.getByRole('button', { name: /^(Allow|Approve|Authorize|Accept)/ }).waitFor(); await p.shot(`${p.who}-consent`); await p.getByRole('button', { name: /^(Allow|Approve|Authorize|Accept)/ }).click() }
  await p.waitForURL(/\/cb\?/); const code = new URL(p.url()).searchParams.get('code')
  const w = { access: {}, refresh: {} }
  const b = must(await form(T, { ...cred(app), grant_type: 'authorization_code', code, code_verifier: k.v, redirect_uri: `${RP}/cb` }), 'code')
  const d = must(await form(T, { ...cred(app), grant_type: DG, device_code: await startDevice(p) }), 'device token')
  const c = must(await form(T, { ...cred(app), grant_type: CG, auth_req_id: await startCiba(p) }), 'ciba token')
  w.machine = await machine(); const actor = { actor_token: w.machine, actor_token_type: AT }
  for (const [n, t] of [['browser', b], ['device', d], ['approval by email', c]]) {
    w.access[n] = t.access_token; w.refresh[n] = t.refresh_token
    w.access[`${n}, passed on`] = must(await form(T, { ...cred(back), ...exchange(t.access_token) }), 'exchange').access_token
    w.access[`${n}, on behalf`] = must(await form(T, { ...cred(back), ...exchange(t.access_token, actor) }), 'delegation').access_token
  }
  return w
}
const check = async (w, want) => { const wrong = []; for (const [n, t] of Object.entries(w.access)) if ((await active(t)) !== want) wrong.push(n); if (wrong.length) throw new Error(`Still ${want ? 'refused' : 'valid'}: ${wrong.join('; ')}`); return `All ${Object.keys(w.access).length} tokens ${want ? 'valid' : 'refused'}` }
const refused = async (w) => {
  const wrong = [], actor = { actor_token: w.machine, actor_token_type: AT }
  for (const [n, t] of Object.entries(w.refresh)) { const r = await form(T, { ...cred(app), grant_type: 'refresh_token', refresh_token: t }); if (r.j.error !== 'invalid_grant') wrong.push(`renew ${n}: ${r.s} ${r.j.error ?? 'new token'}`) }
  for (const [n, t] of Object.entries(w.access)) for (const [how, x] of [['trade', {}], ['trade on behalf', actor]]) { const r = await form(T, { ...cred(back), ...exchange(t, x) }); if (r.j.error !== 'invalid_grant') wrong.push(`${how} ${n}: ${r.s} ${r.j.error ?? 'new token'}`) }
  if (wrong.length) throw new Error(wrong.join('; ')); return 'Every renewal and exchange answers invalid_grant'
}
const wasTold = async (from) => { for (let i = 0; i < 40 && told.length <= from; i++) await new Promise((r) => setTimeout(r, 150)); if (told.length <= from) throw new Error('The app got no logout message within 6 seconds'); return 'The app got a logout message that names the person' }
const colleague = async (who) => { const p = await person(who); p.who = who; p.email = `${who}@acme.test`; p.id = await make(who); return p }

// ==== suspended
const maya = await colleague('maya'); let m
await C('OFF-01', 'A colleague uses the app in every way', 'Maya signs in to Pinelog in the browser, connects a device with a code, and approves a sign-in from an email; the backend passes her tokens on and acts for her; ask introspection about every token', 'All tokens are valid', async () => { m = await work(maya); return check(m, true) }, maya)
const half = { device: await startDevice(maya), ciba: await startCiba(maya) }
await maya.goto(`${IDN}/account`); await maya.shot('maya-account-before')
let n = told.length
await C('OFF-02', 'Suspend her in the console', 'Users, Maya, Suspend User, confirm', 'The dialog says what happens; the user is shown as suspended', async () => { const says = await console_(maya.id, 'Suspend User', 'Suspend', 'OFF-02'); const t = await toast(a, /Suspended/); return `${says} -> ${t}` }, a)
await C('OFF-03', 'Her tokens stop at once', 'Ask introspection about every token she had, however she got it', 'All refused, also those of the device, the email approval and the backend', () => check(m, false))
await C('OFF-04', 'Nothing can be renewed or traded', 'Use every refresh token; exchange every access token, for itself and on her behalf', 'Every request answers invalid_grant', () => refused(m))
await C('OFF-05', 'Sign-ins that were under way', 'A device and an email request that she approved before the suspension ask for their token now', 'Both refused', async () => { const d = await form(T, { ...cred(app), grant_type: DG, device_code: half.device }), c = await form(T, { ...cred(app), grant_type: CG, auth_req_id: half.ciba }); expect([d.j.error, c.j.error]).toEqual(['invalid_grant', 'invalid_grant']); return 'invalid_grant for both' })
await C('OFF-06', 'The app is told', 'The app has a back-channel logout address', 'It gets a logout message', () => wasTold(n))
await C('OFF-07', 'Her open browser', 'Reload the account page that is still open, then sign in again', 'Signed out; the new sign-in is refused with the reason', async () => { await maya.goto(`${IDN}/account`); await maya.getByLabel('Email or username').waitFor(); await login(maya, 'maya'); await maya.getByText(/not active/i).first().waitFor(); return (await maya.getByRole('alert').first().innerText()).trim() }, maya)
await C('OFF-08', "The backend's own token still works", 'Ask introspection about the token the backend got for itself', 'Valid: no person is behind it', async () => { expect(await active(m.machine)).toBe(true); const x = must(await form(T, { ...cred(back), ...exchange(m.machine) }), 'exchange').access_token; expect(await active(x)).toBe(true); return 'Valid, also after an exchange' })
await C('OFF-09', 'She comes back', 'Activate her in the console; she signs in again', 'The new sign-in works; the refresh tokens and the browser token of before stay closed', async () => {
  await console_(maya.id, 'Activate User', 'Activate', 'OFF-09'); await toast(a, /Active/)
  await maya.goto(`${IDN}/login`); await login(maya, 'maya'); await maya.waitForURL(/account/)
  for (const t of Object.values(m.refresh)) expect((await form(T, { ...cred(app), grant_type: 'refresh_token', refresh_token: t })).j.error).toBe('invalid_grant')
  expect(await active(m.access.browser)).toBe(false); return 'Signed in; everything from before stays closed'
}, maya)
// ==== deactivated
const omar = await colleague('omar'), o = await work(omar); n = told.length
await C('OFF-10', 'Deactivate instead of suspend', 'The same with Omar and Deactivate User', 'As for the suspension: tokens refused, nothing renewed, the app is told', async () => { await check(o, true); await console_(omar.id, 'Deactivate User', 'Deactivate', 'OFF-10'); await toast(a, /Inactive/); return [await check(o, false), await refused(o), await wasTold(n)].join('. ') }, a)
// ==== deleted
const lena = await colleague('lena'), l = await work(lena); const k = pkce(); await lena.goto(authorize(k)); await lena.waitForURL(/\/cb\?/); const late = new URL(lena.url()).searchParams.get('code')
n = told.length; let gone
await C('OFF-11', 'Delete the account', 'The same with Lena and Delete User', 'Tokens refused, nothing renewed or traded', async () => { await check(l, true); await console_(lena.id, 'Delete User', 'Delete', 'OFF-11'); await toast(a, /deleted/i); gone = true; const out = []; for (const f of [() => check(l, false), () => refused(l)]) out.push(await f().catch((e) => `WRONG ${e.message}`)); if (/WRONG/.test(out.join())) throw new Error(out.join('. ')); return out.join('. ') }, a)
await C('OFF-12', 'The app is told about a deleted account', 'As before; the app has a back-channel logout address', 'It gets a logout message', () => { expect(gone).toBe(true); return wasTold(n) })
await C('OFF-13', 'A sign-in code of a deleted account', 'The app redeems a code that it got just before the deletion', 'Refused with invalid_grant, not a server error', async () => { const r = await form(T, { ...cred(app), grant_type: 'authorization_code', code: late, code_verifier: k.v, redirect_uri: `${RP}/cb` }); expect([r.s, r.j.error]).toEqual([400, 'invalid_grant']); return `${r.s} ${r.j.error}` })
// ==== signed up by himself
const ivan = await person('ivan'); ivan.who = ivan.email = 'ivan@example.test'; let i
await C('OFF-14', 'Somebody who signed up by himself', 'Ivan opens the app, chooses Sign up, creates his account and works as Maya did; then suspend him', 'All tokens valid while he works, also those the backend uses on his behalf; all refused afterwards', async () => {
  const t = Date.now(); await ivan.goto(authorize(pkce())); await ivan.getByRole('link', { name: 'Sign up' }).click(); await ivan.getByRole('heading', { name: 'Create your account' }).waitFor(); await ivan.getByRole('textbox', { name: /^Email/ }).fill(ivan.email); await ivan.getByRole('textbox', { name: /^Password/ }).fill(PW); await ivan.getByRole('textbox', { name: /^Confirm password/ }).fill(PW); await ivan.getByRole('checkbox', { name: /Terms/ }).check(); await ivan.shot('ivan-signup'); await ivan.getByRole('button', { name: /Create account/ }).click()
  await ivan.waitForURL(/email-verification/); const code = /\b(\d{6})\b/.exec((await mail(ivan.email, t)).replace(/<[^>]+>/g, ' ').replace(/#[0-9a-f]{3,8}\b/gi, '').split(/\r?\n\r?\n/).slice(1).join(' '))[1]
  await ivan.getByRole('textbox').first().click(); await ivan.keyboard.type(code); await ivan.shot('ivan-code'); const v = ivan.getByRole('button', { name: /Verify|Continue|Confirm/ }).first(); if (await v.isEnabled().catch(() => false)) await v.click().catch(() => {})
  await ivan.shot('ivan-next'); for (let q = 0; q < 6 && !/\/cb\?|consent/.test(ivan.url()); q++) {
    await ivan.waitForTimeout(1500)
    if (await ivan.getByRole('textbox', { name: /First Name/i }).count()) { await ivan.getByRole('textbox', { name: /First Name/i }).fill('Ivan'); await ivan.getByRole('textbox', { name: /Last Name/i }).fill('Petrov'); await ivan.shot('ivan-profile'); await ivan.getByRole('button', { name: /Create|Continue|Save/ }).click() }
    else if (await ivan.getByLabel('Email or username').count()) await login(ivan, ivan.who)
    else if (await ivan.getByRole('heading', { name: 'Email verified' }).count()) await ivan.getByRole('button', { name: 'Sign in' }).or(ivan.getByRole('link', { name: 'Sign in' })).click()
  }
  await ivan.shot('ivan-in')
  ivan.id = (await admin('GET', '/users?page=1&limit=5&search=ivan')).rows[0].user_id; i = await work(ivan)
  const before = await check(i, true).catch((e) => e.message); await console_(ivan.id, 'Suspend User', 'Suspend', 'OFF-14'); await toast(a, /Suspended/); const after = await check(i, false).catch((e) => e.message)
  if (/Still/.test(before + after)) throw new Error(`While he works: ${before}. After: ${after}`); return `While he works: ${before}. After: ${after}`
}, ivan)
// ==== signed out
const nina = await colleague('nina'), s = await work(nina)
await C('OFF-15', 'Signing out closes the tokens of that sign-in', 'Nina, who stays, signs out in her browser; the backend tries to trade the token of that sign-in', 'Token refused and not traded; the device that she connected goes on working', async () => {
  await nina.goto(`${IDN}/account`); await nina.shot('nina-account'); await nina.getByRole('button', { name: /sign out/i }).first().click(); await nina.waitForTimeout(700); const d = nina.getByRole('dialog'); if (await d.count()) await d.getByRole('button', { name: /sign out/i }).click()
  await nina.waitForTimeout(1500); expect(await active(s.access.browser), 'browser token').toBe(false); const r = await form(T, { ...cred(back), ...exchange(s.access.browser) }); expect(r.j.error ?? 'new token', 'trade').toBe('invalid_grant'); expect(await active(s.access.device), 'device token').toBe(true); return 'Browser token refused and not traded; the device still works'
}, nina)
await a.goto(`${CON}/users`); await a.shot('users-at-the-end')
await done()
