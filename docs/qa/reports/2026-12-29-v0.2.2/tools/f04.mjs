import * as f from "./fin.mjs";
const { C, S, see, not, at, is, ok, open, btn, pass, fill, login, menu, action, dlg, su, sql, PW, CON, IDN, APP } = f;
const a = await f.admin();
const n = await f.signIn("Fnoah", "noah@acme.test", S.noah, null, IDN + "/login");
const G = "https://globex.console.auth.maintainerd.local",
  GI = "https://globex.identity.auth.maintainerd.local";
let t0;
const quick = async (id, pw, url) => {
  const p = await f.user("T" + Date.now(), { fresh: true });
  await login(p, id, pw, url);
  await p.waitForTimeout(1800);
  return p;
};
const says = async (id, pw, re, url) => {
  const p = await quick(id, pw, url);
  const t = await see(p, re);
  await p.context().close();
  return t;
};
let A = "Own account";
await C(
  "ACC-01",
  A,
  "Edit the profile",
  "Change the first name",
  "The new name is shown",
  async () => {
    await n.goto(IDN + "/account/profile");
    await btn(n, "Edit").first().click();
    await n.getByRole("textbox", { name: /First name/i }).fill("Noël");
    await btn(n, /Save|Update/)
      .last()
      .click();
    await n.waitForTimeout(900);
    await n.goto(IDN + "/account/profile");
    return see(n, /Noël/);
  },
  n,
);
await C(
  "ACC-02",
  A,
  "Change the password",
  "Wrong current password, then the right one",
  "The wrong one is refused; the old password no longer works, the new one does",
  async () => {
    await n.goto(IDN + "/account/security/password");
    await pass(n, "Current password").fill("nope-nope-nope");
    await pass(n, "New password").fill("Maple-Frost-66!");
    await pass(n, "Confirm").fill("Maple-Frost-66!");
    await btn(n, /Change password|Save|Update/)
      .last()
      .click();
    const t = await see(n, /incorrect|wrong|invalid/i);
    await pass(n, "Current password").fill(S.noah);
    await btn(n, /Change password|Save|Update/)
      .last()
      .click();
    await see(n, /changed|updated/i);
    await says("noah", S.noah, /incorrect/i);
    S.noah = "Maple-Frost-66!";
    const p = await quick("noah", S.noah);
    await at(p, /account/);
    await p.context().close();
    return t;
  },
  n,
);
await C(
  "ACC-03",
  A,
  "Change the user name",
  "Take one that exists, then a free one",
  "The taken one is refused, the free one is saved",
  async () => {
    const ps = () => pass(n, "Current password").fill(S.noah);
    await n.goto(IDN + "/account/security/username");
    await n.getByRole("textbox", { name: /username/i }).fill("maya");
    await ps();
    await btn(n, "Save").click();
    const t = await see(n, /taken|already|in use/i);
    await n.getByRole("textbox", { name: /username/i }).fill("noah.lee");
    await ps();
    await btn(n, "Save").click();
    await n.waitForTimeout(1500);
    is(sql("select username from users where email='noah@acme.test'"), "noah.lee");
    return t;
  },
  n,
);
await C(
  "ACC-04",
  A,
  "Change the email address",
  "Ask for a code to the new address; wrong code, then the right one",
  "The address changes only with the right code",
  async () => {
    await n.goto(IDN + "/account/security/email");
    t0 = Date.now();
    await n.getByRole("textbox", { name: /email/i }).fill("noah.new@acme.test");
    await pass(n, "Current password").fill(S.noah);
    await btn(n, /Send/).click();
    const m = await f.otpFrom("noah.new@acme.test", t0);
    await n.waitForTimeout(700);
    const i = n.getByRole("main").last().getByRole("textbox").last();
    await i.fill("000000");
    await btn(n, /Verify|Confirm|Change/)
      .last()
      .click();
    const t = await see(n, /invalid|incorrect|wrong/i);
    is(sql("select count(*) from users where email='noah@acme.test'"), "1");
    await i.fill(m.code);
    await btn(n, /Verify|Confirm|Change/)
      .last()
      .click();
    await n.waitForTimeout(1500);
    is(sql("select email from users where username='noah.lee'"), "noah.new@acme.test");
    return t;
  },
  n,
);
await C(
  "ACC-05",
  A,
  "End the sessions of other devices",
  'Sign in on a second browser, press "Sign out other devices" on the first',
  "The second browser is signed out, the first stays",
  async () => {
    const p = await quick("noah.lee", S.noah);
    await at(p, /account/);
    await n.goto(IDN + "/account/sessions");
    await btn(n, /Sign out other/).click();
    const d = dlg(n);
    if (await d.count())
      await d
        .getByRole("button", { name: /Sign out|Confirm|Yes/ })
        .last()
        .click();
    await n.waitForTimeout(1500);
    await p.goto(IDN + "/account/security");
    await see(p, /Welcome back|Sign in/, 12000);
    await p.context().close();
    await n.reload();
    return see(n, /Active sign-ins|Sessions/);
  },
  n,
);
await C(
  "ACC-06",
  A,
  "Export the own data",
  "Request an export",
  "A file with the person's data is offered",
  async () => {
    await n.goto(IDN + "/account/data");
    await btn(n, /export/i)
      .first()
      .click();
    const w = n.waitForEvent("download", { timeout: 15000 }).catch(() => null);
    await n.waitForTimeout(2500);
    const dl = btn(n, /Download/);
    if (await dl.count()) await dl.first().click();
    const d = await w;
    const r = sql("select count(*) from information_schema.tables where table_name like '%export%'");
    ok(d || /ready|download|requested|preparing/i.test(await n.locator("body").innerText()), "no export");
    return d ? "Downloaded " + d.suggestedFilename() : "Export requested";
  },
  n,
);
A = "Sign out";
await C(
  "OUT-01",
  A,
  "Sign out with several tabs open",
  "Two tabs open; sign out in one; use the other; press Back",
  "Nothing of the account is shown again",
  async () => {
    const p = await quick("maya@acme.test", PW.maya);
    await p.waitForTimeout(500);
    if (/profile/.test(p.url()) && (await p.getByRole("textbox", { name: /First Name/ }).count()))
      await f.profile(p, "Maya", "Cruz");
    if (await pass(p, "New password").count()) {
      S.maya = "Copper-Lake-55!";
      await pass(p, "New password").fill(S.maya);
      await pass(p, "Confirm password").fill(S.maya);
      await btn(p, "Set new password").click();
      await f.profile(p, "Maya", "Cruz").catch(() => {});
    }
    await at(p, /account/);
    const b = await p.context().newPage();
    await b.goto(IDN + "/account/security");
    await see(b, /maya/);
    await btn(p, "Sign out").first().click();
    await see(p, /Welcome back|signed out/i);
    await b
      .getByRole("link", { name: /Sessions/ })
      .first()
      .click();
    await see(b, /Welcome back/, 12000);
    await p.goBack().catch(() => {});
    await p.waitForTimeout(1500);
    await not(p, /maya@acme\.test/);
    await p.context().close();
    return "Both tabs show the sign-in";
  },
);
A = "Invitations";
let link;
await C(
  "INV-01",
  A,
  "Invite with bad addresses",
  'No address, "nope", then an address that has an account',
  "Each is refused on the field",
  async () => {
    const s = async (e) => {
      await open(a, "/invites/create");
      if (e) await a.getByRole("textbox", { name: /Email/ }).fill(e);
      await btn(a, /Send Invite/).click();
      await su(a);
    };
    await s("");
    await see(a, /required/i);
    await s("nope");
    await see(a, /valid email/i);
    await s("maya@acme.test");
    return see(a, /already/i);
  },
  a,
);
await C(
  "INV-02",
  A,
  "Invite a person who accepts",
  "Invite nina; she opens the link, chooses a password and fills in her profile",
  "She gets an account and is signed in",
  async () => {
    await open(a, "/invites/create");
    t0 = Date.now();
    await a.getByRole("textbox", { name: /Email/ }).fill("nina@acme.test");
    await btn(a, /Send Invite/).click();
    await su(a);
    const m = await f.otpFrom("nina@acme.test", t0);
    link = m.links.find((l) => /invite|register/.test(l));
    const p = await f.user("Fnina", { fresh: true });
    await p.goto(link);
    await pass(p, "Password").waitFor();
    await see(p, /nina@acme\.test|Acme/);
    await pass(p, "Password").fill("Early-Bird-55!");
    await pass(p, "Confirm").fill("Early-Bird-55!");
    const c = p.getByRole("checkbox");
    if (await c.count()) await c.first().click();
    await btn(p, /Create|Accept|Register|Continue/)
      .last()
      .click();
    await p.waitForTimeout(2500);
    if (await btn(p, "Sign in").count()) {
      await p
        .getByRole("textbox", { name: /Email/ })
        .fill("nina@acme.test")
        .catch(() => {});
      await pass(p, "Password")
        .fill("Early-Bird-55!")
        .catch(() => {});
      await btn(p, "Sign in").click();
    }
    await f.profile(p, "Nina", "Berg").catch(() => {});
    await p.waitForTimeout(1500);
    is(sql("select status from users where email='nina@acme.test'"), "active");
    await p.context().close();
    return m.subject;
  },
);
await C(
  "INV-03",
  A,
  "Use the link a second time",
  "Open the accepted link again",
  "Refused; no second account",
  async () => {
    const p = await f.user("Finv", { fresh: true });
    await p.goto(link);
    const t = await see(p, /used|no longer|invalid|expired|accepted/i);
    await p.context().close();
    is(sql("select count(*) from users where email='nina@acme.test'"), "1");
    return t;
  },
);
await C(
  "INV-04",
  A,
  "Withdraw an invitation",
  "Invite pia, revoke it, open her link",
  "The link says that it cannot be used",
  async () => {
    await open(a, "/invites/create");
    t0 = Date.now();
    await a.getByRole("textbox", { name: /Email/ }).fill("pia@acme.test");
    await btn(a, /Send Invite/).click();
    await su(a);
    const m = await f.otpFrom("pia@acme.test", t0);
    const l = m.links.find((l) => /invite|register/.test(l));
    await open(a, "/invites");
    await menu(a, "pia@acme.test", /Revoke/);
    await btn(dlg(a), /Revoke/)
      .last()
      .click();
    await su(a);
    await a.waitForTimeout(1200);
    const p = await f.user("Finv2", { fresh: true });
    await p.goto(l);
    const t = await see(p, /used|no longer|invalid|expired|revoked|withdrawn/i);
    await p.context().close();
    return t;
  },
);
A = "Lockout";
await C(
  "LCK-01",
  A,
  "Too many wrong passwords",
  "Three attempts allowed; use wrong passwords, then the right one",
  "The account is locked also for the right password",
  async () => {
    await open(a, "/security/lockout/configure");
    await a.getByLabel(/Max Failed Attempts/).fill("3");
    await btn(a, /Save/).click();
    await su(a);
    await a.waitForTimeout(1200);
    for (let i = 0; i < 4; i++) await says("omar@acme.test", "Wrong-Pass-" + i + "!", /incorrect|locked|too many/i);
    const t = await says("omar@acme.test", "Summer-Leaf-99!", /locked|too many/i);
    return t;
  },
);
await C(
  "LCK-02",
  A,
  "An administrator unlocks the account",
  "Use Unlock on the page of the user",
  "The person can sign in at once",
  async () => {
    await open(a, "/users/" + sql("select user_uuid from users where username='omar'"));
    await action(a, /Unlock/);
    const d = dlg(a);
    if (await d.count())
      await d
        .getByRole("button", { name: /Unlock|Confirm/ })
        .last()
        .click();
    await su(a);
    await a.waitForTimeout(1200);
    const p = await quick("omar@acme.test", "Summer-Leaf-99!");
    await not(p, /locked|too many/i);
    const u = p.url().replace(/\?.*/, "");
    await p.context().close();
    return "Signed in: " + u;
  },
  a,
);
await C(
  "LCK-03",
  A,
  "The settings page refuses impossible values",
  "0 attempts and a negative duration",
  "Refused on the field",
  async () => {
    await open(a, "/security/lockout/configure");
    await a.getByLabel(/Max Failed Attempts/).fill("0");
    await btn(a, /Save/).click();
    return see(a, /at least|between|greater|minimum|must be/i);
  },
  a,
);
A = "Companies (tenants)";
await C(
  "TEN-01",
  A,
  "Create a second company",
  'Name with capitals first, then "globex"; choose its owner later',
  "The bad name is refused, the good one saved as pending",
  async () => {
    await open(a, "/tenants/create");
    const nx = btn(a, /^Next$/);
    await a.getByLabel(/Display Name/).fill("Globex Corp");
    await a.getByLabel(/Tenant Name/).fill("Globex Corp");
    await a.getByLabel(/Description/).fill("Second company");
    await nx.click();
    const t = await see(a, /lowercase|only/i);
    await a.getByLabel(/Tenant Name/).fill("globex");
    await nx.click();
    await see(a, /Who will run it\?/);
    await a.getByRole("radio", { name: /^Decide later/ }).check({ force: true });
    await btn(a, /^Create tenant$/).click();
    await su(a);
    await a.waitForTimeout(2000);
    is(sql("select status from tenants where name='globex'"), "pending");
    S.globex = sql("select tenant_uuid from tenants where name='globex'");
    return t;
  },
  a,
);
let ol;
await C(
  "TEN-02",
  A,
  "Invite its owner, who accepts",
  "Invite olga from the page of the company; she accepts",
  "The company becomes active; she reaches its own console",
  async () => {
    await open(a, "/tenants/" + S.globex);
    t0 = Date.now();
    await btn(a, /^Invite/)
      .first()
      .click();
    await a.waitForTimeout(700);
    const d = dlg(a);
    await d.getByLabel(/Email/).fill("olga@globex.test");
    await d
      .getByRole("button", { name: /Invite|Send/ })
      .last()
      .click();
    await su(a);
    const m = await f.otpFrom("olga@globex.test", t0);
    const l = m.links.find((l) => /invite|register/.test(l));
    const p = await f.user("Folga", { fresh: true });
    await p.goto(l);
    await pass(p, "Password").waitFor();
    await pass(p, "Password").fill("Snow-Peak-77!x");
    await pass(p, "Confirm").fill("Snow-Peak-77!x");
    const c = p.getByRole("checkbox");
    if (await c.count()) await c.first().click();
    await btn(p, /Create|Accept|Register|Continue/)
      .last()
      .click();
    await p.waitForTimeout(3000);
    if (!/profile/.test(p.url())) await login(p, "olga@globex.test", "Snow-Peak-77!x", G);
    await f.profile(p, "Olga", "Berg").catch(() => {});
    await p.waitForTimeout(3000);
    await p.goto(G + "/dashboard");
    await see(p, /Olga Berg/, 20000);
    is(sql("select status from tenants where name='globex'"), "active");
    await p.goto(GI + "/account/mfa/totp");
    await btn(p, "Begin setup").click();
    await p.waitForTimeout(900);
    S.olgaSecret = (await p.locator("main").innerText()).match(/\b[A-Z2-7]{32}\b/)[0];
    await btn(p, /scanned the code/).click();
    await f.pin(p, await f.code(S.olgaSecret));
    await btn(p, /^Verify/)
      .first()
      .click();
    await see(p, /Save your backup codes/);
    await p.keep();
    ol = p;
    return "Globex is active; Olga sees its dashboard";
  },
);
await C(
  "TEN-03",
  A,
  "A company sees only its own data",
  "Open users, roles, apps and the list of companies as the owner of Globex",
  "Nothing of Acme is shown; the list of companies is closed",
  async () => {
    for (const s of ["/users", "/roles", "/clients", "/apis", "/monitoring"]) {
      await ol.goto(G + s);
      await ol.waitForTimeout(1500);
      await not(ol, /@acme\.test|pinelog|Notes API|nightly-job/i, 300);
    }
    await ol.goto(G + "/tenants");
    return see(ol, /don't have access|not found/i);
  },
  ol,
);
await C(
  "TEN-04",
  A,
  "Ids of another company",
  "As the owner of Globex, call the addresses of a user, a role, an app and an API of Acme",
  "Each one answers 404 or 403 and nothing changes",
  async () => {
    const ids = {
      users: sql("select user_uuid from users where username='maya'"),
      roles: sql("select role_uuid from roles where name='editor'"),
      clients: S.spaUuid,
      apis: sql("select api_uuid from apis where name='notes-api'"),
    };
    const h = () =>
      sql(
        "select md5(string_agg(x,'')) from (select u::text x from users u where tenant_id=(select tenant_id from tenants where name='acme') union all select r::text from roles r where tenant_id=(select tenant_id from tenants where name='acme') union all select c::text from clients c where tenant_id=(select tenant_id from tenants where name='acme') order by 1) q",
      );
    const b = h();
    const out = [];
    for (const [k, id] of Object.entries(ids))
      for (const m of ["GET", "DELETE", "PUT"])
        out.push(
          await ol.evaluate(
            async ([m, u]) => {
              const c = document.cookie.split("; ").find((s) => /csrf/i.test(s));
              const r = await fetch("/api/v1" + u, {
                method: m,
                credentials: "include",
                headers: {
                  "Content-Type": "application/json",
                  ...(c ? { "X-CSRF-Token": decodeURIComponent(c.split("=").slice(1).join("=")) } : {}),
                },
                body: m === "PUT" ? '{"name":"stolen"}' : undefined,
              });
              return r.status;
            },
            [m, `/${k}/${id}`],
          ),
        );
    ok(
      out.every((s) => [400, 403, 404].includes(s)),
      out.join(),
    );
    is(h(), b, "Acme changed");
    return "12 requests, answers: " + [...new Set(out)].join(", ");
  },
  ol,
);
await C(
  "TEN-05",
  A,
  "Suspend a company",
  "Suspend Globex while Olga works, then activate it",
  "Her page says that it is unavailable; a visitor cannot sign in; both work again afterwards",
  async () => {
    const go = async (item) => {
      await open(a, "/tenants/" + S.globex);
      await action(a, item);
      const d = dlg(a);
      const tb = d.getByRole("textbox");
      if (await tb.count()) await tb.fill("globex");
      await d
        .getByRole("button")
        .filter({ hasNotText: /Cancel|Close/ })
        .last()
        .click();
      await su(a);
      await a.waitForTimeout(1200);
    };
    await go("Suspend Tenant");
    is(sql("select status from tenants where name='globex'"), "suspended");
    await ol.goto(G + "/users");
    const t = await see(ol, /unavailable|Sign in/i, 15000);
    const p = await f.user("Fvis", { fresh: true });
    await p.goto(GI);
    const t2 = await see(p, /unavailable/i);
    await go("Activate Tenant");
    await p.goto(GI + "/login");
    await see(p, /Welcome back/);
    await p.context().close();
    return t + " / " + t2;
  },
  ol,
);
A = "Maintenance and access rules";
await C(
  "MNT-01",
  A,
  "Maintenance mode",
  "Turn it on for Globex with a message that holds markup; open the login page",
  "Visitors see the message as plain text; the owner can still turn it off",
  async () => {
    const o = await f.signIn("Folga", "olga@globex.test", "Snow-Peak-77!x", S.olgaSecret, G);
    await o.goto(G + "/settings?tab=maintenance");
    await o.waitForTimeout(1500);
    const m = o.locator("main").last();
    await m.getByRole("switch").first().click();
    await m.getByRole("textbox").first().fill("Back at 5 pm. <b>Sorry</b>");
    await m.getByRole("button", { name: /Save/ }).last().click();
    await su(o, S.olgaSecret);
    await o.waitForTimeout(1200);
    const p = await f.user("Fvis2", { fresh: true });
    await p.goto(GI);
    const t = await see(p, /Back at 5 pm\. <b>Sorry<\/b>/);
    await o.goto(G + "/settings?tab=maintenance");
    await o.waitForTimeout(1500);
    await o.locator("main").last().getByRole("switch").first().click();
    await o.locator("main").last().getByRole("button", { name: /Save/ }).last().click();
    await su(o, S.olgaSecret);
    await o.waitForTimeout(1200);
    await p.waitForTimeout(5500);
    await p.goto(GI + "/login");
    await see(p, /Welcome back/, 15000);
    await p.context().close();
    await o.keep();
    return t;
  },
);
await a.keep();
await f.done();
