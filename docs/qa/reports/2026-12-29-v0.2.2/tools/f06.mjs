import * as f from "./fin.mjs";
const {
  C,
  S,
  see,
  not,
  at,
  is,
  ok,
  open,
  btn,
  pass,
  fill,
  login,
  menu,
  action,
  dlg,
  su,
  sql,
  PW,
  CON,
  IDN,
  APP,
  apiCall,
} = f;
const G = "https://globex.console.auth.maintainerd.local",
  GI = "https://globex.identity.auth.maintainerd.local";
const a = await f.admin();
const W = (ms) => a.waitForTimeout(ms);
const m = a.locator("main").last();
const why = async () =>
  (await a.locator("main .text-destructive,main [role=alert],.Toastify__toast").allInnerTexts())
    .map((x) => x.trim())
    .filter((x) => x && x !== "*")
    .join(" | ");
const endOf = (e) =>
  sql(
    `update user_sessions set revoked_at=now() where revoked_at is null and user_id in (select user_id from users where email='${e}')`,
  );
let A = "Sign out from an app";
const v = await f.user("Fout", { fresh: true });
let idt;
const appIn = async () => {
  let r;
  v.on("response", (x) => {
    if (/oauth\/token/.test(x.url()) && x.ok())
      x.json()
        .then((j) => (r = j))
        .catch(() => {});
  });
  await v.goto(APP);
  await btn(v, "Sign in").click();
  const e = v.getByRole("textbox", { name: /Email/ });
  await Promise.race([
    e.waitFor().catch(() => {}),
    v
      .getByText(/Welcome,/)
      .waitFor()
      .catch(() => {}),
  ]);
  if (await e.count()) {
    await e.fill("nina@acme.test");
    await pass(v, "Password").fill("Early-Bird-55!");
    const ts = Date.now();
    await btn(v, "Sign in").click();
    const sc = btn(v, "Send code to my email");
    await Promise.race([
      sc.waitFor().catch(() => {}),
      btn(v, "Allow")
        .waitFor()
        .catch(() => {}),
      v
        .getByText(/Welcome,/)
        .waitFor()
        .catch(() => {}),
    ]);
    if (await sc.count()) {
      await sc.click();
      const c = (await f.otpFrom("nina@acme.test", ts)).code;
      await v.getByRole("checkbox").first().click();
      await v.getByRole("textbox").last().fill(c);
      await btn(v, "Verify")
        .click({ timeout: 2500 })
        .catch(() => {});
    }
  }
  const al = btn(v, "Allow");
  await Promise.race([
    al.waitFor().catch(() => {}),
    v
      .getByText(/Welcome,/)
      .waitFor()
      .catch(() => {}),
  ]);
  if (await al.count()) await al.click();
  await see(v, /Welcome,/, 12000);
  await v.waitForTimeout(400);
  return r;
};
await C(
  "OUT-02",
  A,
  "With a registered return address",
  "Register the address, sign out with the token of the app and a state value",
  "The person is signed out and returns to the app with the state",
  async () => {
    const id = S.spaUuid;
    await open(a, "/clients/" + id + "/edit");
    await a
      .getByRole("textbox", { name: /Logout.*1/i })
      .first()
      .fill("https://app.pinelog.test/bye");
    await btn(a, /Update Client/).click();
    await su(a);
    await W(1200);
    idt = (await appIn()).id_token;
    await v.goto(
      IDN +
        "/oauth/end_session?" +
        new URLSearchParams({
          id_token_hint: idt,
          post_logout_redirect_uri: "https://app.pinelog.test/bye",
          state: "xyz",
        }),
    );
    await v.waitForURL((u) => u.host === "app.pinelog.test", { timeout: 12000 });
    ok(/state=xyz/.test(v.url()), v.url());
    await v.goto(IDN + "/account/profile");
    await see(v, /Welcome back/);
    return "Back at the app with state=xyz";
  },
  v,
);
await C(
  "OUT-03",
  A,
  "With an address that is not registered",
  "Use an address that only starts like the registered one",
  "The person is not sent there",
  async () => {
    idt = (await appIn()).id_token;
    await v.goto(
      IDN +
        "/oauth/end_session?" +
        new URLSearchParams({
          id_token_hint: idt,
          post_logout_redirect_uri: "https://app.pinelog.test/bye.evil.test",
          state: "xyz",
        }),
    );
    await v.waitForTimeout(3000);
    ok(/maintainerd\.local/.test(new URL(v.url()).host), v.url());
    return see(v, /signed out|sign out|invalid|not registered/i);
  },
  v,
);
await C(
  "OUT-04",
  A,
  "Without a token",
  "Open the sign-out address with nothing",
  'The person is asked first; "stay" keeps the session',
  async () => {
    await appIn();
    await v.goto(IDN + "/oauth/end_session");
    const t = await see(v, /sign out\?|want to sign out|Sign out of/i);
    await btn(v, /Stay|Cancel|No/)
      .first()
      .click();
    await v.waitForTimeout(800);
    await v.goto(IDN + "/account/profile");
    await see(v, /Default profile/);
    return t;
  },
  v,
);
A = "Another company as sign-in provider";
const o = await f.signIn("Folga", "olga@globex.test", "Snow-Peak-77!x", S.olgaSecret, G);
await C(
  "IDP-01",
  A,
  "Provider with a bad address or without a secret",
  "Not https, not an address, no secret; then a private address up to the test",
  "The first three are refused at the step; for the private address the test says that it does not answer, and it stays off",
  async () => {
    const out = [];
    const er = async () =>
      (await o.locator("main .text-destructive,main [role=alert],.Toastify__toast").allInnerTexts())
        .map((x) => x.trim())
        .filter((x) => x && x !== "*")
        .join(" | ");
    const nx = () => btn(o, /^Next$/).click();
    const to = async (u, sec) => {
      await o.goto(G + "/providers/identity/create");
      await o.waitForTimeout(1500);
      await o.getByRole("radio", { name: /^Auth0/ }).check({ force: true });
      await nx();
      await see(o, /Connect Auth0/);
      await o.getByRole("textbox", { name: /^Issuer URL/ }).fill(u);
      await o
        .getByRole("textbox", { name: /Client ID/ })
        .first()
        .fill("cid");
      await o.getByRole("textbox", { name: /Client Secret/ }).fill(sec);
      await nx();
      await o.waitForTimeout(900);
    };
    for (const [u, k] of [
      ["http://plain.example.com", "s3cret"],
      ["not a url", "s3cret"],
      ["https://login.example.com", ""],
    ]) {
      await to(u, k);
      const w = await er();
      ok(w && (await o.getByRole("heading", { name: "Connect Auth0" }).count()), u + " accepted");
      out.push(w.slice(0, 60));
    }
    await to("https://169.254.169.254/latest", "s3cret");
    await see(o, /Who can use it\?/);
    await nx();
    const t = await see(o, /restricted address/i, 20000);
    is(sql("select count(*) from identity_providers where provider='auth0' and status='active'"), "0");
    return out.join(" / ") + " / test: " + t;
  },
  o,
);
A = "Odd situations";
await C(
  "ODD-01",
  A,
  "Two tabs change the same record",
  "Open the edit page of a role twice; save in one, then in the other",
  "Both saves are answered; the record holds one of the two values, complete",
  async () => {
    const id = sql("select role_uuid from roles where name='hook-one'");
    const b = await a.context().newPage();
    await a.goto(CON + "/roles/" + id + "/edit");
    await b.goto(CON + "/roles/" + id + "/edit");
    await see(a, /Edit/);
    await b.getByRole("textbox", { name: /Description/ }).waitFor();
    await W(800);
    await fill(a, { Description: "from tab one" });
    await btn(a, "Update Role").click();
    await see(a, /updated/i);
    await b.getByRole("textbox", { name: /Description/ }).fill("from tab two");
    await b.getByRole("button", { name: "Update Role" }).click();
    const t = await see(b, /updated|changed/i);
    await b.waitForTimeout(700);
    const d = sql("select description from roles where name='hook-one'");
    ok(/^from tab (one|two)$/.test(d), d);
    await b.close();
    return `${t}; saved: ${d}`;
  },
  a,
);
await C(
  "ODD-02",
  A,
  "A record is deleted while someone edits it",
  "Open the edit page of a role, delete the role elsewhere, press Save",
  "The person reads that it does not exist any more; nothing is created",
  async () => {
    const id = sql("select role_uuid from roles where name='hook-two'");
    await open(a, "/roles/" + id + "/edit");
    await fill(a, { Description: "too late" });
    const b = await a.context().newPage();
    await b.goto(CON + "/roles");
    await b.waitForTimeout(1000);
    const r = await apiCall(b, "DELETE", "/roles/" + id);
    ok(r.s < 300, JSON.stringify(r));
    await b.close();
    await btn(a, "Update Role").click();
    return see(a, /not found/i);
  },
  a,
);
await C(
  "ODD-03",
  A,
  "No connection while saving",
  "Cut the connection, press Save, connect again, press Save",
  "A clear message, the text stays, and the second try works",
  async () => {
    const id = sql("select role_uuid from roles where name='hook-one'");
    await open(a, "/roles/" + id + "/edit");
    await fill(a, { Description: "typed offline" });
    await a.context().setOffline(true);
    await btn(a, "Update Role").click();
    const t = await see(a, /reach the server|connection|offline/i);
    is(await a.getByRole("textbox", { name: /Description/ }).inputValue(), "typed offline");
    await a.context().setOffline(false);
    await W(800);
    await btn(a, "Update Role").click();
    await su(a);
    await see(a, /updated/i);
    is(sql("select description from roles where name='hook-one'"), "typed offline");
    return t;
  },
  a,
);
await C(
  "ODD-04",
  A,
  "Leave a form with unsaved text",
  "Type in a form, then use the menu, the back button and Cancel",
  'A question each time; "keep editing" keeps the text',
  async () => {
    await open(a, "/roles");
    await btn(a, /New Role/).click();
    await a.getByRole("textbox", { name: /^Name/ }).waitFor();
    await fill(a, { Name: "unsaved" });
    const q1 = [
      ["menu", () => a.getByRole("link", { name: "Dashboard" }).first().click()],
      ["back button", () => a.goBack().catch(() => {})],
      ["Cancel", () => btn(m, "Cancel").click()],
    ];
    for (const [n, fn] of q1) {
      await fn();
      const d = dlg(a);
      await d.waitFor();
      ok(/unsaved|discard/i.test(await d.innerText()), n);
      await d
        .getByRole("button", { name: /Keep|Stay|Cancel/ })
        .first()
        .click();
      await W(400);
      is(await a.getByRole("textbox", { name: /^Name/ }).inputValue(), "unsaved", n);
    }
    await a.getByRole("link", { name: "Dashboard" }).first().click();
    await btn(dlg(a), /Discard|Leave/).click();
    return at(a, /dashboard/);
  },
  a,
);
await C(
  "ODD-05",
  A,
  "Save twice with a double click",
  "Double click on Create Role",
  "One role is made",
  async () => {
    await open(a, "/roles/create");
    await fill(a, { Name: "double-click", Description: "x" });
    await btn(a, "Create Role").dblclick();
    await su(a);
    await see(a, /created/i);
    await W(800);
    is(sql("select count(*) from roles where name='double-click'"), "1");
    return "1 role";
  },
  a,
);
await C(
  "ODD-06",
  A,
  "A session that is ended elsewhere",
  "End all sessions of nina in the database while her page is open; press a menu entry",
  "The sign-in page opens",
  async () => {
    await v.goto(IDN + "/account/profile");
    await see(v, /Default profile/);
    endOf("nina@acme.test");
    await v
      .getByRole("link", { name: /Sessions/ })
      .first()
      .click();
    return see(v, /Welcome back/, 15000);
  },
  v,
);
A = "Bad and strange input";
const L = "L".repeat(5000);
const BAD = {
  nothing: "",
  spaces: "     ",
  "5,000 letters": L,
  "emoji, Arabic, Hebrew": "😀👨‍👩‍👧 مرحبا שלום \u202Eabc",
  "markup and SQL": `"><img src=x onerror=alert(1)> {{.X}} ' OR 1=1;--`,
  "NUL and line break": "a\u0000b\nc",
};
const hits = {};
let popped = false;
const watch = (p) => {
  p.on("dialog", (d) => {
    if (d.type() === "alert") popped = true;
  });
  p.on("response", (r) => {
    if (r.status() >= 500) (hits[r.url()] ??= []).push(r.status());
  });
};
watch(a);
watch(v);
const breakIt = async (p, url, b) => {
  const out = [];
  for (const [k, x] of Object.entries(BAD)) {
    await p.goto(url);
    await p.waitForTimeout(700);
    const main = p.locator("main").last();
    const put = async () => {
      let n = 0;
      const e = main.locator(
        "input:not([type=checkbox]):not([type=radio]):not([type=file]):not([role=combobox]),textarea",
      );
      for (let i = 0; i < (await e.count()); i++) {
        const t = e.nth(i);
        if (!(await t.isVisible()) || !(await t.isEnabled())) continue;
        n++;
        if ((await t.getAttribute("type")) === "number") await t.fill(x ? "99999999999" : "");
        else await t.fill(x).catch(() => {});
      }
      return n;
    };
    const nx = main.getByRole("button", { name: "Next", exact: true });
    if (!(await put()) && (await nx.count())) {
      await nx.click();
      await p.waitForTimeout(500);
      await put();
    }
    const s = main.getByRole("button", { name: b }).or(nx).last();
    if (await s.isEnabled().catch(() => false)) await s.click().catch(() => {});
    await p.waitForTimeout(450);
    const d = p.getByRole("dialog", { name: /Confirm it/ });
    if (await d.count()) await p.keyboard.press("Escape");
    const r = await p.evaluate(() => ({
      w: document.documentElement.scrollWidth - innerWidth,
      c: /went wrong|Unexpected Application/.test(document.body.innerText),
    }));
    if (r.w > 1) out.push(k + ": page too wide by " + r.w);
    if (r.c) out.push(k + ": crash");
  }
  return out;
};
const FORMS = [
  ["users/create", /^Create/],
  ["roles/create", /^Create/],
  ["services/create", /^Create/],
  ["apis/create", /^Create/],
  ["clients/create", /^Create/],
  ["policies/create", /^Create/],
  ["tenants/create", /^Create/],
  ["webhooks/create", /^Create/],
  ["workload-identity/create", /^Create/],
  ["registration-flows/create", /^Create/],
  ["providers/identity/create", /^Create/],
  ["branding/templates/create", /^Create/],
  ["invites/create", /^Send/],
  ["messaging/email/configure", /^Save/],
  ["security/lockout/configure", /^Save/],
  ["security/session/configure", /^Save/],
  ["security/token/configure", /^Save/],
  ["security/password/configure", /^Save/],
  ["security/registration/configure", /^Save/],
];
const cnt = () =>
  sql(
    "select (select count(*) from users)||'/'||(select count(*) from roles)||'/'||(select count(*) from clients)||'/'||(select count(*) from apis)||'/'||(select count(*) from tenants)",
  );
for (const [i, [u, b]] of FORMS.entries())
  await C(
    "BAD-" + String(i + 1).padStart(2, "0"),
    A,
    "Form " + u,
    "Send it six times: " + Object.keys(BAD).join("; "),
    "No crash, no server error, no code runs, the page keeps its width",
    async () => {
      for (const k in hits) delete hits[k];
      popped = false;
      const p = await breakIt(a, CON + "/" + u, b);
      ok(!p.length, p.join(", "));
      ok(!Object.keys(hits).length, "server error: " + JSON.stringify(hits));
      ok(!popped, "code ran");
      return "6 tries";
    },
    a,
  );
const t2 = await f.user("Fbad", { fresh: true });
watch(t2);
for (const [i, [u, b]] of [
  ["login", /Sign in/],
  ["register", /Create account/],
  ["forgot-password", /Send|Reset/],
  ["device", /Continue/],
  ["sms-login", /Send|Continue/],
].entries())
  await C(
    "BAD-" + (21 + i),
    A,
    "Login app, form " + u,
    "Send it six times: " + Object.keys(BAD).join("; "),
    "No crash, no server error, no code runs, the page keeps its width",
    async () => {
      for (const k in hits) delete hits[k];
      popped = false;
      const p = await breakIt(t2, IDN + "/" + u, b);
      ok(!p.length, p.join(", "));
      ok(!Object.keys(hits).length, "server error: " + JSON.stringify(hits));
      ok(!popped, "code ran");
      return "6 tries";
    },
    t2,
  );
A = "Deleting";
await C(
  "RMV-01",
  A,
  "Delete an app",
  "Use Delete: button off until the exact name is typed",
  "The app is gone and its token refused",
  async () => {
    await open(a, "/clients/" + S.m2mUuid);
    await action(a, /Delete/);
    const d = dlg(a);
    const t = d.getByRole("textbox");
    const b = d.getByRole("button", { name: /Delete/ }).last();
    await t.fill("nightly");
    ok(!(await b.isEnabled()), "button on");
    await t.fill("Nightly job");
    if (!(await b.isEnabled())) await t.fill("nightly-job");
    await b.click();
    await su(a);
    await W(1500);
    const r = await a.request.post("https://identity-api.auth.maintainerd.local/api/v1/oauth/token", {
      form: { grant_type: "client_credentials", scope: "notes:read" },
      headers: { authorization: "Basic " + Buffer.from(S.m2m + ":" + S.m2mSecret).toString("base64") },
    });
    is(r.status(), 401);
    return "Deleted; token request answers 401";
  },
  a,
);
await C(
  "RMV-02",
  A,
  "Delete a company",
  "Delete Globex while its owner is signed in",
  "Her pages answer that nothing is there; the sign-in is closed",
  async () => {
    await open(a, "/tenants/" + S.globex);
    await action(a, /Delete/);
    const d = dlg(a);
    await d.getByRole("textbox").fill("globex");
    if (
      !(await d
        .getByRole("button", { name: /Delete/ })
        .last()
        .isEnabled())
    )
      await d.getByRole("textbox").fill("Globex Corp");
    await d
      .getByRole("button", { name: /Delete/ })
      .last()
      .click();
    await su(a);
    await W(2000);
    await o.goto(G + "/users");
    const t = await see(o, /no longer|not found|does not exist|nothing here|unavailable|isn't here/i, 15000);
    await not(o, /olga@globex/);
    return t;
  },
  o,
);
A = "Signing keys";
await C(
  "KEY-01",
  A,
  "Change the signing key",
  "Press Rotate key; sign in to the app afterwards",
  "A new key signs; the old one still checks older tokens; sign-in works",
  async () => {
    const kids = async () =>
      (
        await (await a.request.get("https://identity-api.auth.maintainerd.local/.well-known/jwks.json")).json()
      ).keys.map((k) => k.kid);
    const b = await kids();
    await open(a, "/security?tab=signing-keys");
    await btn(m, /Rotate key/).click();
    const d = dlg(a);
    if (await d.count())
      await d
        .getByRole("button", { name: /Rotate/ })
        .last()
        .click();
    await su(a);
    await W(2000);
    const n = await kids();
    ok(n.length > b.length && b.every((k) => n.includes(k)), b.length + " -> " + n.length);
    const r = await appIn();
    const kid = JSON.parse(Buffer.from(r.id_token.split(".")[0], "base64url")).kid;
    ok(n.includes(kid) && !b.includes(kid), "signed with " + kid);
    return "New key signs, " + b.length + " older kept for checking";
  },
  v,
);
await a.keep();
await f.done();
