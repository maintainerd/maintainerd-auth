import * as f from "./fin.mjs";
import { readFileSync, writeFileSync, existsSync, rmSync } from "node:fs";
import { createHmac } from "node:crypto";
const { C, S, see, not, at, is, ok, open, btn, pass, fill, login, menu, action, dlg, su, sql, PW, CON, IDN, APP } = f;
const a = await f.admin();
const W = (ms) => a.waitForTimeout(ms);
const m = a.locator("main").last();
const API = "https://identity-api.auth.maintainerd.local/api/v1/oauth";
let t0;
const post = async (p, form, h = {}) => {
  const r = await a.request.post(API + p, { form, headers: h });
  return { s: r.status(), j: await r.json().catch(() => ({})) };
};
const why = async () =>
  (await a.locator("main .text-destructive,main [role=alert],.Toastify__toast").allInnerTexts())
    .map((x) => x.trim())
    .filter((x) => x && x !== "*")
    .join(" | ");
let A = "Webhooks";
const log = () =>
  existsSync("hook.log")
    ? readFileSync("hook.log", "utf8")
        .trim()
        .split("\n")
        .filter(Boolean)
        .map((x) => JSON.parse(x))
    : [];
const until = async (fn, ms = 20000) => {
  const e = Date.now() + ms;
  while (Date.now() < e) {
    const v = await fn();
    if (v) return v;
    await W(300);
  }
  throw new Error("nothing arrived");
};
const role = async (n) => {
  await open(a, "/roles/create");
  await fill(a, { Name: n, Description: "for a webhook" });
  await btn(a, "Create Role").click();
  await su(a);
  await see(a, /created/i);
};
let secret, U;
await C(
  "WHK-01",
  A,
  "Addresses that must not be called",
  "http, a private address, the cloud metadata address, localhost, a password in the address",
  "Each is refused in the form",
  async () => {
    const out = [];
    for (const u of [
      "http://x.example.com",
      "https://169.254.169.254/",
      "https://10.0.0.1/",
      "https://localhost/",
      "nope",
    ]) {
      await open(a, "/webhooks/create");
      await a.locator("#payload-url").fill(u);
      await m.getByRole("button", { name: /^Create Webhook/ }).click();
      await su(a);
      await W(700);
      const w = await why();
      ok(w && /create/.test(a.url()), u + " was accepted");
      out.push(w.slice(0, 60));
    }
    is(sql("select count(*) from webhook_endpoints"), "0");
    return out.join(" / ");
  },
  a,
);
await C(
  "WHK-02",
  A,
  "Create a webhook",
  "A receiver for all events",
  "The signing secret is shown once",
  async () => {
    await open(a, "/webhooks/create");
    await a.locator("#payload-url").fill("https://hooks.pinelog.test/in");
    await m.getByRole("button", { name: /^Create Webhook/ }).click();
    await su(a);
    await W(1500);
    secret = await a.evaluate(
      () =>
        [...document.querySelectorAll("body *")]
          .map((x) => x.value || (!x.children.length && x.textContent) || "")
          .filter((t) => /^[\w-]{40,}$/.test(t))[0],
    );
    ok(secret, "no secret");
    const t = await see(a, /secret/i);
    U = "/webhooks/" + sql("select webhook_endpoint_uuid from webhook_endpoints");
    await btn(a, /saved it|Done|Close|Continue/)
      .first()
      .click()
      .catch(() => {});
    return t;
  },
  a,
);
await C(
  "WHK-03",
  A,
  "An event arrives with a valid signature",
  "Create a role; check the signature with the documented formula",
  "One signed message for role.created",
  async () => {
    const n = log().length;
    await role("hook-one");
    const x = await until(() =>
      log()
        .slice(n)
        .find((x) => x.h["x-maintainerd-event"] === "role.created"),
    );
    const sig =
      "sha256=" +
      createHmac("sha256", secret)
        .update(x.h["x-maintainerd-timestamp"] + "." + x.b)
        .digest("hex");
    is(x.h["x-maintainerd-signature-256"], sig);
    ok(!/password|secret/i.test(x.b), "secret data in the message");
    return "role.created, signature is right";
  },
  a,
);
await C(
  "WHK-04",
  A,
  "The receiver fails",
  "Answer 500, then 200 again",
  "The message is sent again and arrives",
  async () => {
    writeFileSync("hook.code", "500");
    const n = log().length;
    await role("hook-two");
    await until(() =>
      log()
        .slice(n)
        .find((x) => x.code === 500),
    );
    rmSync("hook.code");
    const x = await until(
      () =>
        log()
          .slice(n)
          .find((x) => x.code === 200 && x.h["x-maintainerd-event"] === "role.created"),
      90000,
    );
    return "Delivered at attempt " + x.h["x-maintainerd-attempt"];
  },
  a,
);
await C(
  "WHK-05",
  A,
  "Send a delivery again by hand",
  "Press Replay on the page of the webhook",
  "It arrives once more and is listed",
  async () => {
    await open(a, U + "?tab=deliveries");
    await W(800);
    const n = log().length;
    await m.getByRole("button", { name: "Replay" }).first().click();
    await su(a);
    await until(() => log().length > n);
    return see(a, /role\.created|Role created/i);
  },
  a,
);
await C(
  "WHK-06",
  A,
  "A webhook that is switched off",
  "Deactivate it and create a role",
  "Nothing is sent",
  async () => {
    await open(a, U);
    await action(a, /Deactivate/);
    const d = dlg(a);
    if (await d.count())
      await d
        .getByRole("button")
        .filter({ hasNotText: /Cancel|Close/ })
        .last()
        .click();
    await su(a);
    await W(1200);
    const n = log().length;
    await role("hook-three");
    await W(6000);
    is(log().length, n);
    return "No message in 6 seconds";
  },
  a,
);
A = "Workload identity";
const wi = async (o) => {
  await open(a, "/workload-identity/create");
  const v = {
    name: "ci-deploy",
    client: "Nightly job",
    "issuer-url": "https://issuer.pinelog.test",
    audience: "https://api.notes.test",
    "subject-pattern": "repo:acme/app:*",
    ...o,
  };
  for (const [k, x] of Object.entries(v)) {
    if (k === "client") {
      await m.getByRole("combobox").first().click();
      await W(300);
      await a.getByRole("option", { name: x }).click();
    } else await a.locator("#" + k).fill(x);
  }
  await m
    .getByRole("button", { name: /^Create/ })
    .last()
    .click();
  await su(a);
  await W(1500);
};
const mint = async (o) => (await a.request.post("https://issuer.pinelog.test/mint", { data: o })).text();
const xch = async (o) =>
  post("/token", {
    grant_type: "urn:ietf:params:oauth:grant-type:token-exchange",
    subject_token_type: "urn:ietf:params:oauth:token-type:jwt",
    audience: "https://api.notes.test",
    subject_token: await mint(o),
    client_id: S.m2m,
  });
const GOOD = { claims: { sub: "repo:acme/app:ref:refs/heads/main", aud: "https://api.notes.test" } };
await C(
  "WID-01",
  A,
  "Bad issuers and patterns that are too wide",
  'http, an unknown host, our own address, "*" and "repo:a*"',
  "Each is refused with a reason",
  async () => {
    const out = [];
    for (const o of [
      { "issuer-url": "http://issuer.pinelog.test" },
      { "issuer-url": "https://nobody.pinelog.test" },
      { "issuer-url": "https://identity-api.auth.maintainerd.local" },
      { "subject-pattern": "*" },
      { "subject-pattern": "repo:a*" },
    ]) {
      await wi(o);
      const w = await why();
      ok(w, JSON.stringify(o) + " accepted");
      out.push(w.slice(0, 50));
    }
    is(sql("select count(*) from workload_identity_federations"), "0");
    return out.join(" / ");
  },
  a,
);
await C(
  "WID-02",
  A,
  "Exchange a token of the CI system",
  "Trust the test issuer for one repository; exchange a token of it",
  "An access token of ours is issued, without a stored secret",
  async () => {
    await wi({});
    is(sql("select count(*) from workload_identity_federations"), "1", await why());
    const r = await xch(GOOD);
    is(r.s, 200, JSON.stringify(r.j).slice(0, 160));
    return "Token of type " + r.j.token_type;
  },
  a,
);
await C(
  "WID-03",
  A,
  "Tokens that must be refused",
  'Another repository, other capitals, wrong audience, expired, wrong key, "alg none", HS256 with the public key, no subject',
  "Every one is refused",
  async () => {
    const now = Math.floor(Date.now() / 1000);
    const c = GOOD.claims;
    const T = {
      "other repository": { claims: { ...c, sub: "repo:evil/app:ref" } },
      "other capitals": { claims: { ...c, sub: "repo:Acme/App:x" } },
      "wrong audience": { claims: { ...c, aud: "https://other.test" } },
      expired: { claims: { ...c, exp: now - 600, iat: now - 900 } },
      "not valid yet": { claims: { ...c, nbf: now + 3600 } },
      "wrong key": { ...GOOD, badkey: true },
      "alg none": { ...GOOD, alg: "none" },
      HS256: { ...GOOD, alg: "HS256" },
      "no subject": { claims: { ...c, sub: null } },
    };
    const out = [];
    for (const [k, o] of Object.entries(T)) {
      const r = await xch(o);
      ok(r.s >= 400 && r.s < 500, k + " got " + r.s);
      out.push(k + " " + r.s);
    }
    return out.join(", ");
  },
  a,
);
A = "Apps that register themselves";
const reg = async (b) =>
  a.evaluate(async (b) => {
    const h = { "Content-Type": "application/json" };
    const c = document.cookie.match(/csrf[^=]*=([^;]+)/i);
    if (c) h["X-CSRF-Token"] = decodeURIComponent(c[1]);
    const r = await fetch("/api/v1/oauth/register", {
      method: "POST",
      headers: h,
      credentials: "include",
      body: typeof b === "string" ? b : JSON.stringify(b),
    });
    return { s: r.status, j: await r.json().catch(() => ({})) };
  }, b);
const R = {
  client_name: "dcr app",
  redirect_uris: ["https://dcr.pinelog.test/cb"],
  grant_types: ["authorization_code", "refresh_token"],
  response_types: ["code"],
  token_endpoint_auth_method: "none",
};
await C(
  "DCR-01",
  A,
  "Register an app by the standard (RFC 7591)",
  "A public app, a confidential one",
  "201 with a client id; the confidential one also gets a secret",
  async () => {
    await open(a, "/clients");
    const p = await reg(R);
    is(p.s, 201, JSON.stringify(p.j).slice(0, 200));
    ok(p.j.client_id && !p.j.client_secret, "secret for a public app");
    const c = await reg({ ...R, client_name: "dcr web", token_endpoint_auth_method: "client_secret_basic" });
    is(c.s, 201);
    ok(c.j.client_secret, "no secret");
    return "Both registered";
  },
  a,
);
await C(
  "DCR-02",
  A,
  "Registrations that must be refused",
  "Empty, broken JSON, no return address, http, javascript:, fragment, wildcard, password grant, implicit grant, unknown method",
  "Every one is refused",
  async () => {
    const T = {
      empty: {},
      broken: "{nope",
      "no address": { ...R, redirect_uris: [] },
      http: { ...R, redirect_uris: ["http://evil.test/cb"] },
      javascript: { ...R, redirect_uris: ["javascript:alert(1)"] },
      fragment: { ...R, redirect_uris: ["https://a.test/cb#x"] },
      wildcard: { ...R, redirect_uris: ["https://*.a.test/cb"] },
      password: { ...R, grant_types: ["password"] },
      implicit: { ...R, grant_types: ["implicit"], response_types: ["token"] },
      method: { ...R, token_endpoint_auth_method: "magic" },
    };
    const out = [];
    for (const [k, b] of Object.entries(T)) {
      const r = await reg(b);
      is(r.s, 400, k);
      out.push(k);
    }
    return "400 for: " + out.join(", ");
  },
  a,
);
A = "Sign in on a device without a keyboard";
const n = await f.signIn("Fnoah", "noah.new@acme.test", S.noah, null, IDN + "/login");
const DG = "urn:ietf:params:oauth:grant-type:device_code";
await C(
  "DEV-01",
  A,
  "Approve a device",
  "Allow the device grant for the app; ask for a code; type it on the page and approve",
  "Pending before the approval, a token afterwards, and the code works once",
  async () => {
    sql(
      `update clients set config=jsonb_set(config::jsonb,'{grant_types}','["authorization_code","refresh_token","${DG}"]') ,grant_types=grant_types||array['${DG}']::text[] where client_uuid='${S.spaUuid}'`,
    );
    const d = await post("/device_authorization", { client_id: S.spa, scope: "openid profile" });
    is(d.s, 200, JSON.stringify(d.j));
    const poll = () => post("/token", { grant_type: DG, client_id: S.spa, device_code: d.j.device_code });
    const p1 = await poll();
    is(p1.j.error, "authorization_pending");
    await n.goto(IDN + "/device");
    await n.getByRole("textbox").last().fill("XXXX-XXXX");
    await btn(n, /Continue|Next|Verify/)
      .first()
      .click();
    await see(n, /invalid|expired|not found|check/i);
    await n.getByRole("textbox").last().fill(d.j.user_code);
    await btn(n, /Continue|Next|Verify/)
      .first()
      .click();
    await btn(n, /Approve|Allow/).click();
    const t = await see(n, /approved|connected|return to|signed in|all set/i);
    await W(5500);
    const p2 = await poll();
    is(p2.s, 200, JSON.stringify(p2.j));
    await W(5500);
    const p3 = await poll();
    ok(p3.s >= 400, "code worked twice");
    return t + "; second use: " + p3.j.error;
  },
  n,
);
await C(
  "DEV-02",
  A,
  "Deny a device",
  "Ask for a code, press Deny",
  "The device gets access_denied",
  async () => {
    const d = await post("/device_authorization", { client_id: S.spa, scope: "openid" });
    await n.goto(d.j.verification_uri_complete || IDN + "/device?user_code=" + d.j.user_code);
    await n.waitForTimeout(1500);
    if (!(await btn(n, /Deny/).count()))
      await btn(n, /Continue|Next|Verify/)
        .first()
        .click();
    await btn(n, /Deny/).click();
    await W(5500);
    const p = await post("/token", { grant_type: DG, client_id: S.spa, device_code: d.j.device_code });
    is(p.j.error, "access_denied");
    return "access_denied";
  },
  n,
);
A = "Registration flows";
const flow = async (name, role) => {
  await open(a, "/registration-flows/create");
  await W(800);
  await a.locator("#client").click();
  await W(400);
  await a
    .getByRole("option", { name: /pinelog/i })
    .first()
    .click();
  await a.locator("#name").fill(name);
  await a.locator("#description").fill("Early users");
  await a.locator("#required-phone").click();
  await a.getByText(role, { exact: true }).click();
  await m.getByRole("button", { name: /^Create Registration Flow/ }).click();
  await su(a);
  await W(2000);
};
await C(
  "RFL-00",
  A,
  "A public sign-up link never gives rights",
  "Try to attach a role with a permission of an API to a flow",
  "Refused: such a role needs an invitation",
  async () => {
    await flow("too-much", "editor");
    const t = await see(a, /cannot be attached to a self-service/i);
    is(sql("select count(*) from registration_flows where name='too-much'"), "0");
    return t;
  },
  a,
);
await C(
  "RFL-01",
  A,
  "A flow with its own questions and role",
  'Create "beta-testers" that asks for a phone number and gives a role; sign up through its link',
  "The form asks for the phone; the new account has the role",
  async () => {
    await flow("beta-testers", "hook-one");
    const p = await f.user("Fbeta", { fresh: true });
    await p.goto(`${IDN}/register?client_id=${S.spa}&registration_flow=beta-testers`);
    await p.getByRole("heading", { name: /Create your account/ }).waitFor();
    const tel = p.locator("input[type=tel]").first();
    await tel.waitFor();
    await fill(p, { Email: "omega@acme.test" });
    await tel.fill("+639175550123");
    await pass(p, "Password").fill("Early-Bird-55!");
    await pass(p, "Confirm").fill("Early-Bird-55!");
    const c = p.getByRole("checkbox");
    if (await c.count()) await c.first().click();
    await btn(p, "Create account").click();
    await p.waitForTimeout(2500);
    is(
      sql(
        "select r.name from users u join user_roles using(user_id) join roles r using(role_id) where u.email='omega@acme.test' and r.name='hook-one'",
      ),
      "hook-one",
      (await p.locator("body").innerText()).slice(0, 200),
    );
    await p.context().close();
    return "Account with the role of the flow";
  },
  a,
);
await C(
  "RFL-02",
  A,
  "A flow that is switched off",
  "Set the flow to inactive and open its link",
  "The sign-up is refused",
  async () => {
    const id = sql("select registration_flow_uuid from registration_flows where name='beta-testers'");
    await open(a, "/registration-flows/" + id + "/edit");
    await a.pick(m.getByRole("combobox", { name: /Status/ }), "Inactive");
    await btn(a, /Update/)
      .last()
      .click();
    await su(a);
    await W(1200);
    const p = await f.user("Fbeta2", { fresh: true });
    await p.goto(`${IDN}/register?client_id=${S.spa}&registration_flow=beta-testers`);
    const t = await see(p, /no longer|not available|invalid|unavailable/i);
    await p.context().close();
    return t;
  },
);
A = "Message templates and themes";
await C(
  "TPL-01",
  A,
  "An email template that would break",
  "Remove the link from the password reset email, then use an unknown placeholder",
  "Both are refused with a reason",
  async () => {
    const id = sql("select email_template_uuid from email_templates where name like '%password%reset%' limit 1");
    const out = [];
    for (const body of ["<p>Hello</p>", "<p>{{.Nope}} {{.ResetURL}}</p>"]) {
      await open(a, "/branding/email-templates/" + id + "/edit");
      await W(700);
      const t = m.getByRole("textbox", { name: /HTML/i }).first();
      await t.fill(body);
      await btn(a, /Update|Save/)
        .last()
        .click();
      await su(a);
      await W(900);
      const w = await why();
      ok(w, "accepted: " + body);
      out.push(w.slice(0, 120));
    }
    return out.join(" / ");
  },
  a,
);
await C(
  "THM-01",
  A,
  "Bad links and files in a theme",
  "javascript: as logo address, ftp as privacy page, an SVG with a script as upload",
  "Each is refused",
  async () => {
    const out = [];
    const logo = a.locator('[data-slot="image-field"]').filter({ has: a.getByText("Logo", { exact: true }) });
    const go = async () => {
      await open(a, "/branding/templates/create");
      await W(800);
      await a.locator("#name").fill("qa-theme");
    };
    const sect = async (id) => {
      const t = a.locator("#branding-" + id + "-toggle");
      if ((await t.getAttribute("aria-expanded")) !== "true") await t.click();
      await W(300);
    };
    const send = async () => {
      await m.getByRole("button", { name: "Create Template" }).click();
      await su(a);
      await W(700);
    };
    await go();
    await sect("images");
    await logo.getByRole("button", { name: "Change" }).click();
    await logo.getByRole("button", { name: "Use a link" }).click();
    await a.getByRole("textbox", { name: "Logo, link to the picture", exact: true }).fill("javascript:alert(1)");
    await send();
    let w = await why();
    ok(w, "link to a script accepted");
    out.push(w.slice(0, 60));
    await go();
    await sect("links");
    await a.locator("#privacy-policy-url").fill("ftp://x.y");
    await send();
    w = await why();
    ok(w, "ftp accepted");
    out.push(w.slice(0, 60));
    writeFileSync("bad.svg", '<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>');
    await go();
    await sect("images");
    await logo.getByRole("button", { name: "Change" }).click();
    await a.locator("input[type=file]").first().setInputFiles("bad.svg");
    await W(1200);
    w = await why();
    ok(w, "svg accepted");
    is(sql("select count(*) from branding where name='qa-theme'"), "0");
    return [...out, w.slice(0, 80)].join(" / ");
  },
  a,
);
await C(
  "THM-02",
  A,
  "Change the colors of the sign-in page",
  "Activate the built-in dark theme, open the login page, go back to the light one",
  "The login page follows",
  async () => {
    const bg = async () => {
      const p = await f.user("Fth", { fresh: true });
      await p.goto(IDN + "/login");
      await p.waitForTimeout(1200);
      const c = await p.evaluate(() => getComputedStyle(document.body).backgroundColor);
      await p.context().close();
      return c;
    };
    const b = await bg();
    const set = async (n) => {
      await open(a, "/branding");
      await W(700);
      await m
        .getByText(n, { exact: true })
        .locator("xpath=ancestor::*[.//button][1]")
        .getByRole("button")
        .last()
        .click();
      await a.getByRole("menuitem", { name: /Activate|Set as active|active/i }).click();
      const d = dlg(a);
      if (await d.count())
        await d
          .getByRole("button")
          .filter({ hasNotText: /Cancel|Close/ })
          .last()
          .click();
      await su(a);
      await W(1200);
    };
    await set("dark");
    const d = await bg();
    ok(d !== b, "no change: " + d);
    await set("light");
    return `${b} -> ${d}`;
  },
  a,
);
A = "Monitoring";
await C(
  "MON-01",
  A,
  "The log of sign-ins",
  "Open it, filter by failure, search for a person",
  "The entries match the filter",
  async () => {
    await open(a, "/monitoring");
    await see(a, /authn|login/i);
    await btn(m, /Filters/).click();
    await a.getByRole("checkbox", { name: /failure/i }).click();
    await W(1200);
    await a.keyboard.press("Escape");
    const r = (await a.getByRole("row").allInnerTexts()).slice(1);
    ok(r.length && r.every((x) => /failure|denied/i.test(x)), r[0]);
    return r.length + " rows, all failures";
  },
  a,
);
await C(
  "MON-02",
  A,
  "The log of changes",
  "Open the audit log and the entry of a role that was created",
  "It names who did what and when",
  async () => {
    await open(a, "/monitoring?tab=audit&search=role");
    await see(a, /role\.create/i);
    await a
      .getByRole("row")
      .filter({ hasText: /role/ })
      .first()
      .getByRole("button", { name: /menu/i })
      .click()
      .catch(() => {});
    const v = a.getByRole("menuitem", { name: /View/ });
    if (await v.count()) await v.click();
    return see(a, /Alex Rivera/);
  },
  a,
);
await C(
  "MON-03",
  A,
  "Export the log",
  "Press Export",
  "A CSV file downloads and its lines are complete",
  async () => {
    await open(a, "/monitoring");
    const w = a.waitForEvent("download", { timeout: 15000 });
    await btn(m, /Export/).click();
    const mi = a.getByRole("menuitem", { name: /CSV/ });
    if (await mi.count()) await mi.click();
    const d = await w;
    await d.saveAs("final/export.csv");
    const l = readFileSync("final/export.csv", "utf8").trim().split("\n");
    ok(l.length > 10, "only " + l.length);
    ok(!l.some((x) => /^[=+@]/.test(x)), "formula");
    return d.suggestedFilename() + ", " + l.length + " lines";
  },
  a,
);
A = "Lists";
await C(
  "LST-01",
  A,
  "Strange addresses",
  'Page 999, page -1, page "abc", an unknown order, SQL in the search',
  "The list opens normally each time",
  async () => {
    const out = [];
    for (const u of [
      "/users?page=999",
      "/users?page=-1",
      "/users?page=abc&limit=0",
      "/users?sortBy=password&sortOrder=up",
      "/users?search=%27%20or%201%3D1--",
      "/users?search=" + "x".repeat(2000),
    ]) {
      await open(a, u);
      await W(500);
      const t = await see(a, /\d+-\d+ of \d+|\d+ results?|No results|No users|found/i);
      await not(a, /went wrong|Internal/i, 50);
      out.push(t);
    }
    return out.join(" / ");
  },
  a,
);
await C(
  "LST-02",
  A,
  "Search, sort and pages",
  'Search "maya"; sort by user name both ways',
  "One hit; the order turns around",
  async () => {
    await open(a, "/users?search=maya");
    await see(a, /^1 result$/m);
    await open(a, "/users");
    const names = async () => (await a.getByRole("row").allInnerTexts()).slice(1).map((x) => x.trim().split(/\s+/)[1]);
    const h = a.getByRole("columnheader", { name: /Username/ }).getByRole("button");
    await h.click();
    await W(1000);
    const x = await names();
    await h.click();
    await W(1000);
    const y = await names();
    is([...x].reverse(), y);
    return x.length + " rows";
  },
  a,
);
await C(
  "LST-03",
  A,
  "Find a page with the keyboard",
  'Ctrl K, type "webhook", Enter',
  "The webhooks open",
  async () => {
    await a.keyboard.press("Control+k");
    await a.waitForTimeout(400);
    await a.keyboard.type("webhook");
    await W(600);
    await a.keyboard.press("Enter");
    return at(a, /events|webhooks/);
  },
  a,
);
A = "Delete the own account";
await C(
  "DEL-01",
  A,
  "Delete the account and change one's mind",
  "Wrong password, right password, second question; then cancel with the link in the email",
  "The wrong password is refused; the account is off until the link is used; the link works once",
  async () => {
    t0 = Date.now();
    const p = n;
    await p.goto(IDN + "/account/delete");
    await pass(p, "Current password").fill("wrong-wrong-wrong");
    const go = async () => {
      await btn(p, "Delete my account").click();
      const y = btn(p, "Yes, delete my account");
      if (
        await y.waitFor({ timeout: 3000 }).then(
          () => 1,
          () => 0,
        )
      )
        await y.click();
    };
    await go();
    await see(p, /incorrect|wrong/i);
    await pass(p, "Current password").fill(S.noah);
    t0 = Date.now();
    await go();
    const mm = await f.otpFrom("noah.new@acme.test", t0);
    const l = mm.links.find((x) => /cancel|delet/.test(x));
    ok(l, "no link: " + mm.links.join());
    const v = await f.user("Fdel", { fresh: true });
    await login(v, "noah.lee", S.noah);
    const t = await see(v, /not active|deletion|scheduled/i);
    await v.goto(l);
    const b = btn(v, /Keep|Cancel/).first();
    await b.waitFor();
    await b.click();
    await see(v, /kept|cancel|restored|active/i);
    await v.waitForTimeout(1200);
    is(sql("select status from users where username='noah.lee'"), "active");
    await v.goto(l);
    await v.waitForTimeout(1200);
    if (await b.count()) await b.click();
    await see(v, /invalid|expired|used|no longer|not scheduled/i);
    await v.context().close();
    return t;
  },
);
A = "Erase a person";
await C(
  "ERS-01",
  A,
  "Erase a user as the administrator",
  "Use Erase on omar: wrong name, then the right one",
  "Asks for the exact name; the page shows the date of the erasure and a way to cancel it",
  async () => {
    await open(a, "/users/" + sql("select user_uuid from users where username='omar'"));
    await action(a, /Erase/);
    const d = dlg(a);
    const t = d.getByRole("textbox").last();
    await t.fill("oma");
    const b = d.getByRole("button", { name: /Schedule|Erase/ }).last();
    ok(!(await b.isEnabled()), "button on with a wrong name");
    await t.fill("omar");
    await b.click();
    await su(a);
    await W(1500);
    await btn(a, "Cancel erasure").waitFor();
    return see(a, /will be erased on/i);
  },
  a,
);
await a.keep();
await f.done();
