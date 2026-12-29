// What is new in v0.2.2
import * as f from "./fin.mjs";
import { readFileSync } from "node:fs";
const { C, S, see, not, at, is, ok, open, btn, pass, fill, dlg, su, sql, PW, CON, IDN, APP } = f;
const a = await f.admin();
const W = (ms) => a.waitForTimeout(ms);
const m = a.locator("main").last();
let t0;
const next = async () => {
  await a.getByRole("button", { name: "Next", exact: true }).click();
  await W(400);
};
const pick = async (n) => {
  await a.getByRole("radio", { name: new RegExp("^" + n) }).check({ force: true });
};
const field = (n) => a.locator('[data-slot="image-field"]').filter({ has: a.getByText(n, { exact: true }) });
const sect = async (id) => {
  const t = a.locator(`#branding-${id}-toggle`);
  if ((await t.getAttribute("aria-expanded")) !== "true") await t.click();
  await W(300);
};
const upload = async (n, file) => {
  const x = field(n);
  await x.getByRole("button", { name: "Change" }).click();
  await x.locator("input[type=file]").setInputFiles(file);
  await x.locator('img[src*="/public/branding/images/"]').first().waitFor();
};
const visitor = async () => {
  const p = await f.user("Fvb", { fresh: true });
  return p;
};
let A = "The look of the company (branding)";
await C(
  "BRN-01",
  A,
  "A theme with the own name, color and pictures",
  'Create "harbor": company name, main color, logo, dark logo and tab icon as uploads; watch the preview',
  "The preview follows while typing; nothing changes for visitors until the theme is active",
  async () => {
    await open(a, "/branding/templates/create");
    await W(900);
    await a.locator("#name").fill("harbor");
    await a.locator("#company-name").fill("Harbor Books");
    await sect("images");
    for (const n of ["Logo", "Logo on dark backgrounds", "Browser tab icon"]) await upload(n, "final/logo.png");
    await a.locator("#theme-colors-toggle").click();
    await W(400);
    const c = a.getByRole("textbox", { name: "Colors: Main color", exact: true });
    await c.fill("#0f766e");
    await c.press("Tab");
    await W(700);
    const pv = m.locator('figure,[aria-label*="review"]').first();
    const seen = await a.evaluate(() =>
      [...document.querySelectorAll("main *")].some(
        (e) =>
          getComputedStyle(e).backgroundColor === "rgb(15, 118, 110)" &&
          /Add person|Sign in/.test(e.textContent) &&
          e.textContent.length < 30,
      ),
    );
    ok(seen, "the button in the preview has another color");
    const t = await m.innerText();
    ok(/Harbor Books/.test(t), "no company name in the preview");
    await a.screenshot({ path: "final/shots/BRN-01-form.png" });
    await m.getByRole("button", { name: "Create Template" }).click();
    await su(a);
    await see(a, /Branding created/i);
    const v = await visitor();
    await v.goto(IDN + "/login");
    await see(v, /Welcome back/);
    await not(v, /Harbor/);
    await v.context().close();
    const s = JSON.parse(sql("select coalesce(metadata::text,'{}') from branding where name='harbor'"));
    return "Saved; it holds " + JSON.stringify(s.colors ?? s).slice(0, 120);
  },
  a,
);
await C(
  "BRN-02",
  A,
  "Switch the theme on",
  'Set "harbor" as active and open the sign-in page as a visitor',
  "Name, logo, tab icon and color of the company; the name Maintainerd is nowhere",
  async () => {
    await open(a, "/branding");
    await W(700);
    const card = a.getByRole("link", { name: /^harbor/ }).locator("xpath=ancestor::div[.//button][1]");
    await card.getByRole("button").last().click();
    await a.getByRole("menuitem", { name: /active/i }).click();
    const d = dlg(a);
    if (await d.count())
      await d
        .getByRole("button")
        .filter({ hasNotText: /Cancel|Close/ })
        .last()
        .click();
    await su(a);
    await W(1500);
    const v = await visitor();
    await v.goto(IDN + "/login");
    await see(v, /Welcome back/);
    await v.waitForTimeout(800);
    const x = await v.evaluate(() => ({
      b: getComputedStyle([...document.querySelectorAll("button")].find((b) => b.innerText.trim() === "Sign in"))
        .backgroundColor,
      i: [...document.images].map((i) => [i.src, i.naturalWidth]),
      f: document.querySelector("link[rel~=icon]")?.href,
      t: document.body.innerText + " " + document.title,
    }));
    is(x.b, "rgb(15, 118, 110)");
    ok(
      x.i.some(([s, w]) => /branding\/images/.test(s) && w > 0),
      "logo: " + JSON.stringify(x.i),
    );
    ok(/branding\/images/.test(x.f), "icon " + x.f);
    ok(/Harbor Books/.test(x.t), x.t);
    ok(!/Maintainerd/.test(x.t), x.t.match(/.{30}Maintainerd.{30}/s)?.[0]);
    await v.screenshot({ path: "final/shots/BRN-02-login.png" });
    await v.context().close();
    await open(a, "/dashboard");
    await see(a, /Harbor Books/);
    return "Harbor Books, its logo and rgb(15, 118, 110)";
  },
  a,
);
await C(
  "BRN-03",
  A,
  "Emails look like the company",
  "Ask for a new password as noah and read the email",
  "Logo and color of the company in the email, for everyone to load; the link works",
  async () => {
    const v = await visitor();
    await v.goto(IDN + "/forgot-password");
    t0 = Date.now();
    await v.getByRole("textbox", { name: /Email/ }).fill("noah.new@acme.test");
    await btn(v, /Send|Reset/)
      .first()
      .click();
    const r = await f.otpFrom("noah.new@acme.test", t0);
    ok(/#0f766e/i.test(r.raw), "no color");
    const img = r.raw.match(/<img[^>]+src="([^"]+)"/)?.[1];
    ok(/^https:\/\/.*branding\/images/.test(img), "logo " + img);
    const g = await v.request.get(img);
    is(g.status(), 200);
    ok(/image/.test(g.headers()["content-type"]), "type");
    const l = r.links.find((x) => /reset/.test(x));
    await v.goto(l);
    await pass(v, "New password")
      .or(v.getByLabel(/password/i).first())
      .first()
      .waitFor();
    await v.context().close();
    return r.subject + "; logo loads from " + new URL(img).host;
  },
);
await C(
  "BRN-04",
  A,
  "A theme holds only what it changes",
  "Look at what is stored; put the color back to the default in the form",
  "Only the changed value is stored; after putting it back nothing is",
  async () => {
    const get = () => sql("select coalesce(metadata::text,'{}') from branding where name='harbor'");
    const b = get();
    ok(/0f766e/i.test(b), b);
    const n = (b.match(/#[0-9a-f]{6}/gi) || []).length;
    ok(n <= 3, n + " colors stored");
    await open(a, "/branding/templates/" + sql("select branding_uuid from branding where name='harbor'") + "/edit");
    await W(1000);
    const tg = a.locator("#theme-colors-toggle");
    if ((await tg.getAttribute("aria-expanded")) !== "true") await tg.click();
    await W(400);
    await a.getByRole("button", { name: "Colors: Main color, Back to the default" }).click();
    await W(400);
    await m.getByRole("button", { name: "Update Template" }).click();
    await su(a);
    await see(a, /updated/i);
    await W(500);
    const e = get();
    ok(!/0f766e/i.test(e), e.slice(0, 200));
    return n + " color stored before, none after";
  },
  a,
);
await C(
  "BRN-05",
  A,
  "Pictures that are refused",
  "A text file named .png, a file over 2 MB and an SVG",
  "Each is refused with the reason",
  async () => {
    const { writeFileSync } = await import("node:fs");
    writeFileSync("fake.png", '<svg onload="alert(1)"/>');
    writeFileSync("huge.png", Buffer.alloc(2 * 1024 * 1024 + 1, 1));
    writeFileSync("bad.svg", '<svg xmlns="http://www.w3.org/2000/svg"/>');
    await open(a, "/branding/templates/create");
    await W(800);
    await sect("images");
    const x = field("Logo");
    await x.getByRole("button", { name: "Change" }).click();
    const out = [];
    for (const n of ["fake.png", "huge.png", "bad.svg"]) {
      await x.locator("input[type=file]").setInputFiles(n);
      await W(1200);
      const w = (await a.locator("main [role=alert],.Toastify__toast").allInnerTexts()).join(" | ");
      ok(w, n + " accepted");
      out.push(w.slice(0, 70));
    }
    ok(!(await x.locator('img[src*="/public/branding/images/"]').count()), "picture shown");
    return out.join(" / ");
  },
  a,
);
await C(
  "BRN-06",
  A,
  "Back to the default look",
  "Switch the built-in light theme on again",
  "The sign-in page has the default name and logo again",
  async () => {
    await open(a, "/branding");
    await W(700);
    const card = a.getByRole("link", { name: /^light/ }).locator("xpath=ancestor::div[.//button][1]");
    await card.getByRole("button").last().click();
    await a.getByRole("menuitem", { name: /active/i }).click();
    const d = dlg(a);
    if (await d.count())
      await d
        .getByRole("button")
        .filter({ hasNotText: /Cancel|Close/ })
        .last()
        .click();
    await su(a);
    await W(1500);
    const v = await visitor();
    await v.goto(IDN + "/login");
    await see(v, /Welcome back/);
    const t = await see(v, /Maintainerd/);
    await not(v, /Harbor/);
    await v.context().close();
    return t;
  },
  a,
);
A = "Step by step";
await C(
  "STP-01",
  A,
  "A new application with its own logo",
  "Website with a server: go back and forth, then create it with a logo; open it from the last screen",
  "What was typed stays when going back; the page of the application shows the values to paste and the logo; the consent page shows the logo",
  async () => {
    await open(a, "/clients/create");
    await pick("Website with a server");
    await next();
    await fill(a, { "Display Name": "Harbor Shop" });
    await next();
    await a.getByRole("textbox", { name: "Address after sign-in 1" }).waitFor();
    await a.getByRole("button", { name: "Back", exact: true }).click();
    is(await a.getByRole("textbox", { name: /^Display Name/ }).inputValue(), "Harbor Shop");
    const nm = await a.getByRole("textbox", { name: /^Name/ }).inputValue();
    is(nm, "harbor-shop");
    await a.getByRole("button", { name: "Change", exact: true }).click();
    await a.locator("main input[type=file]").first().setInputFiles("final/logo.png");
    await a.locator('main img[src*="images"],main img[src^="blob:"],main img[src^="data:"]').first().waitFor();
    await next();
    await a.getByRole("textbox", { name: "Address after sign-in 1" }).fill("https://app.pinelog.test/callback");
    await next();
    await btn(a, "Create application").click();
    await su(a);
    await see(a, /Harbor Shop is ready/);
    const paste = await a.getByRole("region", { name: "Paste into your app" }).innerText();
    ok(/AUTH_CLIENT_SECRET=\S{30,}/.test(paste), "no secret");
    await btn(a, /Open Harbor Shop/).click();
    await see(a, /Harbor Shop/);
    await W(1200);
    ok(await a.locator('main img[src*="images"]').count(), "no logo on the page");
    ok(!(await m.innerText()).includes(paste.match(/AUTH_CLIENT_SECRET=(\S+)/)[1]), "secret shown again");
    S.shop = sql("select identifier from clients where name='harbor-shop'");
    const v = await f.signIn("Fshop", "maya@acme.test", S.maya ?? PW.maya, null, IDN + "/login").catch((e) => {
      throw new Error("sign-in of maya: " + e.message);
    });
    await v.goto(
      IDN +
        "/oauth/authorize?" +
        new URLSearchParams({
          response_type: "code",
          client_id: S.shop,
          redirect_uri: "https://app.pinelog.test/callback",
          scope: "openid profile",
          state: "s",
          code_challenge: "x".repeat(43),
          code_challenge_method: "S256",
        }),
    );
    await btn(v, "Allow").waitFor();
    ok(await v.getByRole("img", { name: /Harbor Shop/ }).evaluate((i) => i.naturalWidth > 0), "logo on consent");
    await v.screenshot({ path: "final/shots/STP-01-consent.png" });
    await v.context().close();
    return "Values kept; logo on its page and on the consent page";
  },
  a,
);
await C(
  "STP-02",
  A,
  "Leave in the middle",
  'Type a name in the steps of a new application, then leave with "Back to Clients"',
  'A question first; "keep editing" keeps the text; nothing is saved',
  async () => {
    const n = sql("select count(*) from clients");
    await open(a, "/clients/create");
    await next();
    await fill(a, { "Display Name": "Half done" });
    await btn(a, "Back to Clients").click();
    const d = dlg(a);
    await d.waitFor();
    const t = (await d.innerText()).replace(/\s+/g, " ");
    await d.getByRole("button", { name: /Keep|Stay/ }).click();
    await W(300);
    is(await a.getByRole("textbox", { name: /^Display Name/ }).inputValue(), "Half done");
    await btn(a, "Back to Clients").click();
    await dlg(a)
      .getByRole("button", { name: /Discard|Leave/ })
      .click();
    await at(a, /clients$|clients\?/);
    is(sql("select count(*) from clients"), n);
    return t.slice(0, 120);
  },
  a,
);
await C(
  "STP-03",
  A,
  "A new sign-in provider",
  "GitLab: the address to give to it, keys, the app that may use it, test, turn on",
  'It is off until the last step; then its button is on the sign-in page of the chosen app only, and "Try it" opens that page',
  async () => {
    await open(a, "/providers/identity/create");
    await pick("GitLab");
    await next();
    await see(a, /Connect GitLab/);
    const cb = (await m.innerText()).match(/https:\/\/\S+callback\/\S+/)?.[0];
    ok(cb, "no address");
    await a.getByRole("textbox", { name: /Client ID/ }).fill("gl-id");
    await a.getByRole("textbox", { name: /Client Secret/ }).fill("gl-secret-value");
    await next();
    await see(a, /Who can use it/);
    await a.getByRole("checkbox", { name: /Pinelog/ }).click();
    await next();
    await see(a, /Test it/);
    is(sql("select status from identity_providers where provider='gitlab'"), "inactive");
    const v = await visitor();
    const has = async (id) => {
      await v.goto(
        IDN +
          "/oauth/authorize?" +
          new URLSearchParams({
            response_type: "code",
            client_id: id,
            redirect_uri: "https://app.pinelog.test/callback",
            scope: "openid",
            state: "s",
            code_challenge: "x".repeat(43),
            code_challenge_method: "S256",
          }),
      );
      await see(v, /Welcome back/);
      await v.waitForTimeout(900);
      return v
        .getByRole("button", { name: /GitLab/ })
        .or(v.getByRole("link", { name: /GitLab/ }))
        .count();
    };
    is(await has(S.spa), 0);
    await btn(a, "Turn on").click();
    await su(a);
    await see(a, /GitLab is on/);
    is(await has(S.spa), 1);
    is(await has(S.shop), 0, "other app");
    await v.goto(await a.getByRole("link", { name: /Try it/ }).getAttribute("href"));
    await v.getByRole("button", { name: /GitLab/ }).waitFor();
    await v.context().close();
    return "Address " + new URL(cb).pathname.slice(0, 40) + "…; button on Pinelog only";
  },
  a,
);
await C(
  "STP-04",
  A,
  "A new company with its owner",
  "Name it initech and invite its first owner by email; a bad address first",
  "The bad address is refused; the company is made once and its owner gets the invitation",
  async () => {
    await open(a, "/tenants/create");
    await fill(a, { "Display Name": "Initech" });
    await a.getByLabel(/Tenant Name/).fill("initech");
    await a.getByLabel(/Description/).fill("Third company");
    await next();
    await see(a, /Who will run it/);
    await pick("Invite by email");
    const e = a.getByRole("textbox", { name: "Email of the first owner" });
    await e.fill("not an address");
    await btn(a, /^Create and invite/).click();
    const t = await see(a, /valid email/i);
    is(sql("select count(*) from tenants where name='initech'"), "0");
    t0 = Date.now();
    await e.fill("bill@initech.test");
    await btn(a, /^Create and invite/).dblclick();
    await su(a);
    await see(a, /Initech is created/);
    const r = await f.otpFrom("bill@initech.test", t0);
    ok(
      r.links.some((l) => /invite|register/.test(l)),
      "no link",
    );
    is(sql("select count(*) from tenants where name like 'initech%'"), "1");
    return t + "; then: " + r.subject;
  },
  a,
);
A = "Pages that show what they are for";
await C(
  "PGE-01",
  A,
  "The page of a user",
  "Open maya",
  "Who it is, roles, sessions and the last events at a glance, each with a way to its details",
  async () => {
    await open(a, "/users/" + sql("select user_uuid from users where username='maya'"));
    await W(1500);
    const t = await m.innerText();
    for (const x of [/maya@acme\.test/, /Active/, /Roles/i, /Sessions|signed in/i]) ok(x.test(t), x + " is missing");
    const tabs = await a.getByRole("tab").allInnerTexts();
    for (const n of tabs) {
      await a.getByRole("tab", { name: n.trim() }).click();
      await W(500);
      await not(a, /went wrong|\bundefined\b|\[object/i, 50);
    }
    return tabs.length + " tabs: " + tabs.map((x) => x.trim()).join(", ");
  },
  a,
);
await C(
  "PGE-02",
  A,
  "What a role can do",
  'Open "editor" as a table and as a list',
  "Both name the same permission",
  async () => {
    await open(a, "/roles/" + sql("select role_uuid from roles where name='editor'"));
    await see(a, /1 permission in 1 API/);
    const c = await m.getByRole("table").innerText();
    ok(/Notes API/.test(c), c);
    await a.getByText("List", { exact: true }).click();
    await see(a, /notes:read/);
    return "Table: Notes API / Read; list: notes:read";
  },
  a,
);
await C(
  "PGE-03",
  A,
  "Permissions belong to their API",
  "Look for Permissions in the menu and open the old address",
  "Not in the menu; the old address leads to the APIs, where they are managed",
  async () => {
    await open(a, "/permissions");
    await W(900);
    ok(/\/apis/.test(a.url()), a.url());
    const n = (await a.locator("nav,aside").allInnerTexts()).join(" ");
    ok(!/^\s*Permissions\s*$/m.test(n), "in the menu");
    return a
      .url()
      .replace(/^https:\/\/[^/]+/, "")
      .replace(/\?.*/, "");
  },
  a,
);
await C(
  "PGE-04",
  A,
  "What a change changed",
  "Change the description of a role and open the entry of the change",
  "Who, when, and the value before and after, in words",
  async () => {
    const id = sql("select role_uuid from roles where name='editor'");
    await open(a, "/roles/" + id + "/edit");
    await fill(a, { Description: "Edits every page and note" });
    await btn(a, "Update Role").click();
    await su(a);
    await see(a, /updated/i);
    await open(a, "/monitoring?tab=audit");
    await W(1200);
    await a.getByRole("row").nth(1).click();
    await W(900);
    const d = a.locator("[role=dialog]").last();
    const t = ((await d.count()) ? await d.innerText() : await m.innerText()).replace(/\s+/g, " ");
    ok(/Edits every page and note/.test(t) && /Alex/.test(t), t.slice(0, 300));
    return t.slice(0, 200);
  },
  a,
);
await C(
  "PGE-05",
  A,
  "The page of an application",
  "Open Pinelog",
  "Every tab opens; the credentials have the values to paste into the app",
  async () => {
    await open(a, "/clients/" + S.spaUuid);
    await W(1000);
    const t = await m.innerText();
    const tabs = await a.getByRole("tab").allInnerTexts();
    for (const n of tabs) {
      await a.getByRole("tab", { name: n.trim(), exact: true }).click();
      await W(500);
      await not(a, /went wrong|\bundefined\b|\[object/i, 50);
    }
    await a.getByRole("tab", { name: "Credentials" }).click();
    await W(500);
    const p = await a.getByRole("region", { name: "Paste into your app" }).innerText();
    ok(p.includes("AUTH_CLIENT_ID=" + S.spa), p);
    return tabs.map((x) => x.trim()).join(", ");
  },
  a,
);
await a.keep();
await f.done();
