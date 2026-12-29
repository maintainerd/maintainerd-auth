import * as f from "./fin.mjs";
import { readFileSync, writeFileSync } from "node:fs";
const { C, S, see, not, at, is, ok, open, btn, pass, fill, login, menu, action, dlg, su, sql, PW, CON, IDN, APP } = f;
const a = await f.admin();
const API = "https://identity-api.auth.maintainerd.local/api/v1/oauth";
let A = "Services, APIs and permissions";
await C(
  "API-01",
  A,
  "Service with nothing filled in",
  "Press Create Service on the empty form",
  "The missing fields are named",
  async () => {
    await open(a, "/services/create");
    await btn(a, "Create Service").click();
    return see(a, /fields? needs? attention|required/i);
  },
  a,
);
await C(
  "API-02",
  A,
  "Create a service and an API",
  'Service "notes", then an API for it with its own identifier',
  "Both are saved; the API shows its service",
  async () => {
    await fill(a, { "Service Name": "notes", "Display Name": "Notes Service", Version: "v1.0.0" });
    await btn(a, "Create Service").click();
    await su(a);
    await see(a, /created/i);
    await open(a, "/apis/create");
    await fill(a, { "API Name": "notes-api", "Display Name": "Notes API", Identifier: "https://api.notes.test" });
    await a.getByRole("combobox", { name: /Service/ }).click();
    await a.waitForTimeout(500);
    await a.getByRole("option", { name: /Notes/ }).click();
    await btn(a, "Create API").click();
    await su(a);
    await see(a, /created/i);
    await open(a, "/apis");
    await see(a, /Notes API/);
    return see(a, /Notes Service/);
  },
  a,
);
await C(
  "API-03",
  A,
  "Permissions of an API",
  "Add notes:read and notes:write; try notes:read a second time",
  "Two are saved, the double one is refused",
  async () => {
    await open(a, "/apis");
    await a.getByRole("row").filter({ hasText: "Notes API" }).getByText("Notes API").click();
    await a.waitForTimeout(900);
    for (const n of ["notes:read", "notes:write", "notes:read"]) {
      if (!(await a.getByRole("dialog").count()))
        await btn(a, /(Add|New|Create) Permission/)
          .first()
          .click();
      const d = dlg(a);
      await d.getByRole("textbox", { name: /Name/ }).first().fill(n);
      await d.getByRole("textbox", { name: /Description/ }).fill("Can " + n);
      await d
        .getByRole("button", { name: /Create|Add|Save/ })
        .last()
        .click();
      await su(a);
      await a.waitForTimeout(1200);
    }
    const t = await see(a, /already exists/i);
    is(sql("select count(*) from permissions where name like 'notes:%'"), "2");
    await a.keyboard.press("Escape");
    return t;
  },
  a,
);
await C(
  "API-04",
  A,
  "Give a role a permission",
  'Add notes:read to "editor", then open the dialog again',
  "The role has it, and it is not offered a second time",
  async () => {
    const openD = async () => {
      await btn(a, "Add Permission").first().click();
      const d = a.getByRole("dialog");
      await d.getByRole("combobox").click();
      await a.waitForTimeout(500);
      await a.getByRole("option", { name: /Notes API/ }).click();
      await a.waitForTimeout(900);
      return d;
    };
    await open(a, "/roles");
    await a.getByRole("row").filter({ hasText: "editor" }).getByText("editor").first().click();
    await a.waitForTimeout(900);
    let d = await openD();
    await d.getByText("notes:read", { exact: true }).click();
    await btn(d, /^Add Permission/).click();
    await su(a);
    await a.waitForTimeout(1200);
    await see(a, /1 permission in 1 API/);
    await a.getByText("List", { exact: true }).click();
    await see(a, /notes:read/);
    d = await openD();
    const t = await d.innerText();
    ok(!/notes:read/.test(t) && /notes:write/.test(t), t);
    await a.keyboard.press("Escape");
    return "notes:read is listed on the role; only notes:write is offered";
  },
  a,
);
A = "Apps (clients)";
const made = async () => {
  const d = a.getByRole("dialog");
  const n = sql("select count(*) from clients");
  for (let i = 0; i < 20 && !(await d.count()); i++) await a.waitForTimeout(150);
};
const next = () => a.getByRole("button", { name: "Next", exact: true }).click();
const kind = (n) => a.getByRole("radio", { name: new RegExp("^" + n) }).check({ force: true });
await C(
  "APP-01",
  A,
  "App with nothing filled in",
  "Go on to the step About and press Next with nothing filled in",
  "The missing fields are named; the step does not go on",
  async () => {
    await open(a, "/clients/create");
    await see(a, /What are you connecting\?/);
    await kind("Single page app");
    await next();
    await a.getByRole("textbox", { name: /^Display Name/ }).waitFor();
    await next();
    const t = await see(a, /is required/i);
    ok(await a.getByRole("textbox", { name: /^Name/ }).isVisible(), "the step went on");
    return t;
  },
  a,
);
await C(
  "APP-02",
  A,
  "Single-page app: address without https",
  "Use http:// as the address after sign-in, then correct it",
  "Refused on the field; saved once corrected; the last screen has the settings to paste, without a secret",
  async () => {
    await fill(a, { "Display Name": "Pinelog", Domain: "app.pinelog.test" });
    await fill(a, { Name: "pinelog" });
    await next();
    const r = a.getByRole("textbox", { name: "Address after sign-in 1" });
    await r.fill("http://app.pinelog.test/callback");
    await next();
    const t = await see(a, /https/i);
    await r.fill("https://app.pinelog.test/callback");
    await next();
    await btn(a, "Create application").click();
    await su(a);
    await see(a, /Pinelog is ready/);
    const p = await a.getByRole("region", { name: "Paste into your app" }).innerText();
    is(sql("select count(*) from clients where name='pinelog'"), "1");
    S.spa = sql("select identifier from clients where name='pinelog'");
    S.spaUuid = sql("select client_uuid from clients where name='pinelog'");
    ok(p.includes("AUTH_CLIENT_ID=" + S.spa) && !/SECRET/.test(p), p);
    writeFileSync("app/client.txt", S.spa);
    return t + '; then "Pinelog is ready"';
  },
  a,
);
await C(
  "APP-03",
  A,
  "Machine client: the secret is shown once",
  "Create a job or service and keep its secret",
  "The secret is shown once, with a warning; it is not shown on the page of the app",
  async () => {
    await open(a, "/clients/create");
    await kind("Job or service");
    await next();
    await a.getByRole("textbox", { name: /^Display Name/ }).waitFor();
    await fill(a, { "Display Name": "Nightly job" });
    await fill(a, { Name: "nightly-job" });
    await next();
    await a.getByRole("textbox", { name: /Allowed Scopes/ }).fill("notes:read");
    await next();
    await btn(a, "Create application").click();
    await su(a);
    await see(a, /Nightly job is ready/);
    const t = await see(a, /secret.*(once|again|now)|only.*secret|won't be able/i);
    S.m2m = sql("select identifier from clients where name='nightly-job'");
    S.m2mUuid = sql("select client_uuid from clients where name='nightly-job'");
    S.m2mSecret = ((await a.getByRole("region", { name: "Paste into your app" }).locator("pre").innerText()).match(
      /AUTH_CLIENT_SECRET=(\S+)/,
    ) || [])[1];
    ok(S.m2mSecret, "no secret");
    await open(a, "/clients/" + S.m2mUuid);
    await a.getByRole("tab", { name: /Credentials/ }).click();
    await a.waitForTimeout(700);
    ok(!(await a.locator("body").innerText()).includes(S.m2mSecret), "secret shown again");
    return t;
  },
  a,
);
const token = async (form, h = {}) => {
  const r = await a.request.post(API + "/token", { form, headers: h });
  return { s: r.status(), j: await r.json().catch(() => ({})) };
};
await C(
  "APP-04",
  A,
  "Token for a machine client",
  "Give the client the API and permission; ask for a token with the right and with a wrong secret",
  "The right secret gets a token with the scope, the wrong one is refused",
  async () => {
    await open(a, "/clients/" + S.m2mUuid);
    await a.getByRole("tab", { name: /API/ }).click();
    await a.waitForTimeout(600);
    await btn(a, /Add API/)
      .first()
      .click();
    await a.waitForTimeout(700);
    const d = dlg(a);
    await d.getByRole("combobox").first().click();
    await a.waitForTimeout(600);
    await a.getByText("Notes API").last().click();
    await a.waitForTimeout(700);
    const pr = d.getByText("notes:read", { exact: true });
    if (await pr.count()) await pr.first().click();
    await btn(d, /^(Add|Save)/)
      .last()
      .click();
    await su(a);
    await a.waitForTimeout(1200);
    if (sql(`select count(*) from client_permissions`) === "0") {
      await btn(a, /Add Permission/)
        .first()
        .click();
      await a.waitForTimeout(600);
      await dlg(a).getByText("notes:read", { exact: true }).first().click();
      await btn(dlg(a), /^Add/).last().click();
      await su(a);
      await a.waitForTimeout(900);
    }
    const B = (s) => ({ authorization: "Basic " + Buffer.from(S.m2m + ":" + s).toString("base64") });
    const g = await token(
      { grant_type: "client_credentials", scope: "notes:read", audience: "https://api.notes.test" },
      B(S.m2mSecret),
    );
    ok(
      g.s === 200 &&
        /notes:read/.test(
          g.j.scope ?? JSON.stringify(Buffer.from(g.j.access_token.split(".")[1], "base64url").toString()),
        ),
      JSON.stringify(g).slice(0, 200),
    );
    const w = await token({ grant_type: "client_credentials", scope: "notes:read" }, B("wrong"));
    is(w.s, 401);
    return `Token with scope notes:read; wrong secret: ${w.s} ${w.j.error}`;
  },
  a,
);
A = "Sign in from an app on another domain";
const v = await f.user("Fivy", { fresh: true });
let t0;
const go = async (p) => {
  await p.goto(APP);
  await btn(p, "Sign in").click();
  await p.waitForURL(/identity/);
};
await C(
  "REG-00",
  "Sign up",
  "Sign-up is closed in a new company",
  "Open the sign-in from an app, then turn Self Registration on in the security settings",
  "No sign-up link before, a link afterwards",
  async () => {
    await go(v);
    await v.waitForTimeout(900);
    is(await v.getByRole("link", { name: "Sign up" }).count(), 0);
    await open(a, "/security/registration/configure");
    await a.getByRole("switch", { name: /Self Registration/i }).click();
    await btn(a, /Save/).click();
    await su(a);
    await a.waitForTimeout(1000);
    is(
      sql("select registration_config->>'self_registration_enabled' from security_settings order by 1 desc limit 1"),
      "true",
    );
    await go(v);
    await v.getByRole("link", { name: "Sign up" }).waitFor();
    return "No link before, a link after";
  },
  v,
);
await C(
  "REG-01",
  "Sign up",
  "Sign up with nothing, weak and different passwords",
  "Open the sign-up from an app; send it empty, then with bad passwords",
  "Every field says what is wrong; no account is made",
  async () => {
    await go(v);
    await v.getByRole("link", { name: "Sign up" }).click();
    await v.getByRole("heading", { name: "Create your account" }).waitFor();
    await btn(v, "Create account").click();
    await see(v, /required|Enter/i);
    await fill(v, { Email: "ivy@acme.test" });
    await pass(v, "Password").fill("short");
    await pass(v, "Confirm").fill("shortx");
    await btn(v, "Create account").click();
    const t = await see(v, /match/i);
    await see(v, /at least/i);
    is(sql("select count(*) from users where email='ivy@acme.test'"), "0");
    return t;
  },
  v,
);
await C(
  "REG-02",
  "Sign up",
  "Sign up with an address that has an account",
  "Use the address of maya",
  "The page answers as for a new address; maya gets an email; no second account",
  async () => {
    await go(v);
    await v.getByRole("link", { name: "Sign up" }).click();
    await v.getByRole("heading", { name: "Create your account" }).waitFor();
    t0 = Date.now();
    await fill(v, { Email: "maya@acme.test" });
    await pass(v, "Password").fill(PW.ivy);
    await pass(v, "Confirm").fill(PW.ivy);
    await v.getByRole("checkbox").click();
    await btn(v, "Create account").click();
    const m = await f.otpFrom("maya@acme.test", t0);
    is(sql("select count(*) from users where email='maya@acme.test'"), "1");
    return "Email to maya: " + m.subject;
  },
  v,
);
await C(
  "REG-03",
  "Sign up",
  "Sign up, confirm the address, reach the app",
  "New address, code from the email, profile, consent",
  "The app greets the person by name",
  async () => {
    await go(v);
    await v.getByRole("link", { name: "Sign up" }).click();
    await v.getByRole("heading", { name: "Create your account" }).waitFor();
    t0 = Date.now();
    await fill(v, { Email: "ivy@acme.test" });
    await pass(v, "Password").fill(PW.ivy);
    await pass(v, "Confirm").fill(PW.ivy);
    await v.getByRole("checkbox").click();
    await btn(v, "Create account").click();
    const m = await f.otpFrom("ivy@acme.test", t0);
    await v.getByLabel(/Verification code/).fill(m.code);
    await btn(v, "Verify email").click();
    await see(v, /Email verified/);
    await btn(v, "Sign in").click();
    await pass(v, "Password").waitFor();
    await v.getByRole("textbox", { name: /Email/ }).fill("ivy@acme.test");
    await pass(v, "Password").fill(PW.ivy);
    await btn(v, "Sign in").click();
    await f.profile(v, "Ivy", "Stone");
    await btn(v, "Allow").click();
    return see(v, /Welcome, Ivy/, 12000);
  },
  v,
);
await C(
  "CON-01",
  A,
  "Second time: no question",
  "Press Sign in in the app again",
  "The person is in the app at once",
  async () => {
    await v.goto(APP);
    await btn(v, "Sign in").click();
    return see(v, /Welcome, Ivy/);
  },
  v,
);
await C(
  "CON-02",
  A,
  "Withdraw the consent",
  "Remove the app under Connected Apps, sign in again, press Deny",
  "The app is asked for again; on Deny the app gets no token",
  async () => {
    await v.goto(IDN + "/oauth/grants");
    await see(v, /Pinelog/);
    await btn(v, /Revoke/)
      .first()
      .click();
    await see(v, /No connected app/);
    await go(v);
    await btn(v, "Allow").waitFor();
    await btn(v, /Deny|Cancel|Decline/)
      .first()
      .click();
    await v.waitForURL((u) => u.host === "app.pinelog.test");
    ok(/error=access_denied/.test(v.url()), v.url());
    return "access_denied is returned to the app";
  },
  v,
);
await C(
  "CON-03",
  A,
  "A return address that is not registered",
  "Open the sign-in with another return address",
  "Refused on our page; nothing is sent to the other address",
  async () => {
    await v.goto(
      IDN +
        "/oauth/authorize?" +
        new URLSearchParams({
          response_type: "code",
          client_id: S.spa,
          redirect_uri: "https://evil.pinelog.test/cb",
          scope: "openid",
          state: "s",
          code_challenge: "x".repeat(43),
          code_challenge_method: "S256",
        }),
    );
    const t = await see(v, /redirect|invalid|cannot|can't/i);
    ok(/auth\.maintainerd\.local/.test(v.url()), v.url());
    return t;
  },
  v,
);
await C(
  "CON-04",
  A,
  "A code can be used once",
  "Exchange the same code twice, and once with a wrong verifier",
  "Only the first exchange works; the token from it is withdrawn after the second try",
  async () => {
    const { randomBytes, createHash } = await import("node:crypto");
    const get = async () => {
      const ver = randomBytes(40).toString("base64url");
      let code;
      await v.route("https://app.pinelog.test/callback*", (r) => {
        code = new URL(r.request().url()).searchParams.get("code");
        r.fulfill({ body: "ok" });
      });
      await v.goto(
        IDN +
          "/oauth/authorize?" +
          new URLSearchParams({
            response_type: "code",
            client_id: S.spa,
            redirect_uri: "https://app.pinelog.test/callback",
            scope: "openid profile offline_access",
            state: "s",
            code_challenge: createHash("sha256").update(ver).digest("base64url"),
            code_challenge_method: "S256",
          }),
      );
      const al = btn(v, "Allow");
      await Promise.race([
        al.waitFor().catch(() => {}),
        v.waitForURL((u) => u.host === "app.pinelog.test").catch(() => {}),
      ]);
      if (await al.count()) await al.click();
      for (let i = 0; i < 40 && !code; i++) await v.waitForTimeout(150);
      await v.unroute("https://app.pinelog.test/callback*");
      return { code, ver };
    };
    const b = (c, ver) => ({
      grant_type: "authorization_code",
      client_id: S.spa,
      redirect_uri: "https://app.pinelog.test/callback",
      code: c,
      code_verifier: ver,
    });
    const w = await get();
    const bad = await token(b(w.code, "y".repeat(50)));
    is(bad.s, 400, "wrong verifier");
    const g = await get();
    const one = await token(b(g.code, g.ver));
    is(one.s, 200, JSON.stringify(one.j).slice(0, 100));
    const two = await token(b(g.code, g.ver));
    is(two.s, 400);
    S.rt = one.j.refresh_token;
    const r = S.rt ? await token({ grant_type: "refresh_token", client_id: S.spa, refresh_token: S.rt }) : { s: "-" };
    return `first 200, second ${two.s} ${two.j.error}, wrong verifier ${bad.s} ${bad.j.error}, refresh token after the reuse ${r.s}`;
  },
  v,
);
await v.keep();
A = "Two-factor authentication";
const i2 = async (name = "X") => {
  const p = await f.user(name + Date.now(), { fresh: true });
  await login(p, "ivy@acme.test", PW.ivy);
  return p;
};
await C(
  "MFA-05",
  A,
  "A person sets up an authenticator app",
  "Ivy adds the app and keeps the backup codes",
  "Ten backup codes are shown once",
  async () => {
    await v.goto(IDN + "/account/mfa/totp");
    await btn(v, "Begin setup").click();
    await v.waitForTimeout(900);
    S.ivySecret = (await v.locator("main").innerText()).match(/\b[A-Z2-7]{32}\b/)[0];
    await btn(v, /scanned the code/).click();
    await f.pin(v, await f.code(S.ivySecret));
    await btn(v, /^Verify/)
      .first()
      .click();
    await btn(v, "Reveal codes").click();
    await v.waitForTimeout(700);
    S.ivyCodes = (await dlg(v).innerText()).split(/\s+/).filter((x) => /^[a-z0-9]{5}-[a-z0-9]{5}$/.test(x));
    is(S.ivyCodes.length, 10);
    await btn(v, "Done").click();
    return "10 codes";
  },
  v,
);
await C(
  "MFA-06",
  A,
  "Sign in with the app: wrong code, right code, trusted device",
  'Wrong code, then the right one with "trust this device"; sign out and in again',
  "Wrong refused, right accepted; the trusted device is not asked again",
  async () => {
    const p = await i2();
    await see(p, /code/i);
    await p.getByRole("textbox").last().fill("000000");
    await btn(p, /Verify|Continue|Sign in/)
      .last()
      .click();
    const t = await see(p, /invalid|incorrect|wrong/i);
    await p.getByRole("checkbox").first().click();
    await p
      .getByRole("textbox")
      .last()
      .fill(await f.code(S.ivySecret));
    await btn(p, /Verify|Continue|Sign in/)
      .last()
      .click();
    await at(p, /account/);
    await btn(p, "Sign out").first().click();
    await p.waitForTimeout(1500);
    await login(p, "ivy@acme.test", PW.ivy);
    await at(p, /account\/|profile/);
    await p.goto(IDN + "/account/devices");
    await see(p, /Chrome|Linux/);
    await p.context().close();
    return t + "; no code on the trusted device";
  },
  v,
);
await C(
  "MFA-07",
  A,
  "A backup code works once",
  "Sign in with a backup code, then with the same one on another browser",
  "The first time accepted, the second time refused",
  async () => {
    const use = async () => {
      const p = await i2();
      const b = p.getByRole("radio", { name: /backup/i }).or(btn(p, /backup/i));
      await b.first().click();
      await p.waitForTimeout(400);
      await p.getByRole("textbox").last().fill(S.ivyCodes[0]);
      await btn(p, /Verify|Continue|Sign in/)
        .last()
        .click();
      return p;
    };
    const p = await use();
    await at(p, /account/);
    await p.context().close();
    const r = await use();
    const t = await see(r, /invalid|incorrect|used/i);
    await r.context().close();
    return t;
  },
  v,
);
await C(
  "MFA-08",
  A,
  "Passkey: register and sign in",
  "Add a passkey, sign out, sign in with it as second step",
  "The passkey is listed and accepted",
  async () => {
    const c = await v.context().newCDPSession(v);
    await c.send("WebAuthn.enable");
    await c.send("WebAuthn.addVirtualAuthenticator", {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
      },
    });
    await v.goto(IDN + "/account/mfa/passkeys");
    await v.waitForTimeout(900);
    const n = v.getByRole("textbox", { name: /name/i });
    if (await n.count()) await n.first().fill("Laptop");
    await btn(v, /Register passkey/).click();
    await su(v, S.ivySecret);
    await see(v, /Laptop/);
    await v.context().clearCookies();
    await login(v, "ivy@acme.test", PW.ivy);
    await v.bringToFront();
    await v
      .getByRole("radio", { name: /Passkey/i })
      .or(btn(v, /^Passkey/))
      .first()
      .click();
    await v.waitForTimeout(400);
    await btn(v, "Use passkey").click();
    return at(v, /account/);
  },
  v,
);
await C(
  "MFA-12",
  A,
  "Methods that the company did not allow",
  "Open the set-up of email codes in a new company, then allow email and text codes in the security settings",
  "Refused at first with the reason; the administrator can allow them",
  async () => {
    await v.goto(IDN + "/account/mfa/email-otp");
    await v.waitForTimeout(900);
    await btn(v.getByRole("main").last(), /Send/).first().click();
    await su(v, S.ivySecret);
    const t = await see(v, /not permitted/i);
    await open(a, "/security/mfa/configure");
    for (const n of [/^SMS/, /^Email OTP/]) {
      const c = a.getByRole("checkbox", { name: n });
      if ((await c.getAttribute("aria-checked")) !== "true" && !(await c.isChecked())) await c.click();
    }
    await btn(a, /Save/).click();
    await su(a);
    await a.waitForTimeout(1200);
    const m = sql("select mfa_config->>'allowed_methods' from security_settings");
    ok(/sms/.test(m) && /email/.test(m), m);
    return t + "; allowed afterwards";
  },
  v,
);
await C(
  "MFA-09",
  A,
  "Codes by email",
  "Turn on email codes and sign in with one",
  "The code from the email is accepted",
  async () => {
    await v.goto(IDN + "/account/mfa/email-otp");
    await v.waitForTimeout(900);
    t0 = Date.now();
    await btn(v.getByRole("main").last(), /Send/).first().click();
    await su(v, S.ivySecret);
    let m = await f.otpFrom("ivy@acme.test", t0);
    await f.pin(v, m.code);
    await btn(v.getByRole("main").last(), /Verify|Confirm|Enable/)
      .first()
      .click();
    await v.waitForTimeout(1500);
    const p = await i2();
    const b = p.getByRole("radio", { name: /email/i }).or(btn(p, /email/i));
    await b.first().click();
    await p.waitForTimeout(400);
    t0 = Date.now();
    await btn(p, /Send/).click();
    m = await f.otpFrom("ivy@acme.test", t0);
    await p.getByRole("textbox").last().fill(m.code);
    await btn(p, "Verify").last().click();
    const u = await at(p, /account/);
    await p.context().close();
    return u;
  },
  v,
);
await C(
  "MFA-11",
  A,
  "Second factor after coming from an app",
  "In a tab that came from an app, open the login page directly and sign in with the second factor",
  "The second factor is accepted",
  async () => {
    const p = await f.user("Tapp", { fresh: true });
    await go(p);
    await p.goto(IDN + "/login");
    await p.getByRole("textbox", { name: /Email/ }).fill("ivy@acme.test");
    await pass(p, "Password").fill(PW.ivy);
    await btn(p, "Sign in").click();
    await p
      .getByRole("radio", { name: /Authenticator/i })
      .or(btn(p, /Authenticator/i))
      .first()
      .click()
      .catch(() => {});
    await p
      .getByRole("textbox")
      .last()
      .fill(await f.code(S.ivySecret));
    await btn(p, "Verify").last().click();
    const u = await at(p, /account/);
    await p.context().close();
    return u;
  },
  v,
);
const sms = async (t0) => {
  for (let i = 0; i < 40; i++) {
    const l = readFileSync("server.log", "utf8")
      .split("\n")
      .filter((x) => /log provider/.test(x))
      .at(-1);
    if (l && Date.parse(JSON.parse(l).time) >= t0) return l.match(/\D(\d{6})\D(?!.*\D\d{6}\D)/)[1];
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error("no text message");
};
await C(
  "MFA-10",
  A,
  "Codes by text message",
  "Turn on text messages with a number and sign in with a code (a test provider writes the message to a log)",
  "The number is confirmed and the code accepted",
  async () => {
    await open(a, "/messaging/sms/configure");
    const c = a.getByRole("combobox", { name: /Provider/ });
    if (!/Log/.test(await c.innerText())) await a.pick(c, /Log/);
    const sv = btn(a, "Save Changes");
    if (await sv.isEnabled()) {
      await sv.click();
      await su(a);
      await a.waitForTimeout(900);
    }
    await v.goto(IDN + "/account/mfa/sms");
    await v.waitForTimeout(900);
    await v.locator("input[type=tel]").first().fill("+15550002222");
    t0 = Date.now() - 300;
    await btn(v.getByRole("main").last(), /Send/).first().click();
    await su(v, S.ivySecret);
    let k = await sms(t0);
    await f.pin(v, k);
    await btn(v.getByRole("main").last(), /Verify|Confirm|Enable/)
      .first()
      .click();
    await v.waitForTimeout(1500);
    const p = await i2();
    const b = p.getByRole("radio", { name: /text|sms/i }).or(btn(p, /text|sms/i));
    await b.first().click();
    await p.waitForTimeout(400);
    t0 = Date.now() - 300;
    await btn(p, /Send/).click();
    await p.waitForTimeout(500);
    k = await sms(t0);
    await p.getByRole("textbox").last().fill(k);
    await btn(p, "Verify").last().click();
    const u = await at(p, /account/);
    await p.context().close();
    return u;
  },
  v,
);
await C(
  "MGL-01",
  "Magic link",
  "Sign in with a link by email",
  "Turn magic links on for the app, ask for a link as noah and open it",
  "The person is signed in and reaches the app",
  async () => {
    await open(a, "/clients/" + S.spaUuid + "/edit");
    await a.getByRole("switch", { name: /magic-link/i }).click();
    await btn(a, /Update Client/).click();
    await su(a);
    await a.waitForTimeout(1200);
    const p = await f.user("Fmag", { fresh: true });
    await go(p);
    t0 = Date.now();
    await p.getByRole("textbox", { name: /Email/ }).fill("noah@acme.test");
    await btn(p, /link/i).click();
    const m = await f.otpFrom("noah@acme.test", t0);
    S.magic = m.links.find((x) => /magic/.test(x));
    ok(S.magic, "no link");
    await p.goto(S.magic);
    await btn(p, "Allow").click();
    const t = await see(p, /Welcome, Noah/, 12000);
    await p.context().close();
    return t;
  },
);
await C(
  "MGL-02",
  "Magic link",
  "Open the same link again",
  "Open the used link in another browser",
  "Refused",
  async () => {
    const p = await f.user("Fmag2", { fresh: true });
    await p.goto(S.magic);
    const t = await see(p, /invalid|expired|used|unavailable/i);
    await p.context().close();
    return t;
  },
);
await v.keep();
await a.keep();
await f.done();
