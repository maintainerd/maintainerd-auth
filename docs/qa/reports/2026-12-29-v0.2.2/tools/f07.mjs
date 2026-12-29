import * as f from "./fin.mjs";
import { audit } from "./aud.mjs";
const { C, S, see, ok, is, open, btn, dlg, su, sql, PW, CON, IDN } = f;
const PART = process.env.PART || "look";
const a = await f.admin();
const W = (p, ms) => p.waitForTimeout(ms);
const id = (t, c, w) => sql(`select ${c} from ${t} where ${w} order by 1 limit 1`);
const R = [
  "dashboard",
  "monitoring",
  "monitoring?tab=audit",
  "security",
  "security?tab=mfa",
  "security?tab=lockout",
  "security?tab=sessions",
  "security?tab=tokens",
  "security?tab=registration",
  "security?tab=threat",
  "security?tab=ip-restrictions",
  "security?tab=signing-keys",
  "settings",
  "settings?tab=rate-limit",
  "settings?tab=audit",
  "settings?tab=maintenance",
  "tenants",
  "tenants/create",
  "users",
  "users/create",
  "invites",
  "invites/create",
  "roles",
  "roles/create",
  "services",
  "services/create",
  "apis",
  "apis/create",
  "providers/identity",
  "providers/identity/create",
  "clients",
  "clients/create",
  "events",
  "events?tab=routes",
  "events?tab=types",
  "webhooks/create",
  "event-routes/create",
  "workload-identity",
  "workload-identity/create",
  "policies",
  "policies/create",
  "registration-flows",
  "registration-flows/create",
  "branding",
  "branding?tab=email-templates",
  "branding?tab=sms-templates",
  "branding/templates/create",
  "messaging",
  "messaging?tab=sms",
  "messaging/email/configure",
  "messaging/sms/configure",
  "security/mfa/configure",
  "security/password/configure",
  "security/session/configure",
  "security/token/configure",
  "security/lockout/configure",
  "security/registration/configure",
  "security/threat/configure",
  "no-such-page",
  ...["", "/edit"].flatMap((e) =>
    [
      "branding/templates/" + id("branding", "branding_uuid", "name='dark'"),
      "users/" + id("users", "user_uuid", "username='maya'"),
      "roles/" + id("roles", "role_uuid", "name='editor'"),
      "clients/" + S.spaUuid,
      "services/" + id("services", "service_uuid", "name='notes'"),
      "apis/" + id("apis", "api_uuid", "name='notes-api'"),
    ].map((x) => x + e),
  ),
  "policies/" + id("policies", "policy_uuid", "true"),
  "tenants/" + id("tenants", "tenant_uuid", "name='acme'"),
  "registration-flows/" + id("registration_flows", "registration_flow_uuid", "name='beta-testers'"),
  "webhooks/" + id("webhook_endpoints", "webhook_endpoint_uuid", "true"),
];
const ACC = [
  "account/profile",
  "account/profile/new",
  "account/security",
  "account/security/email",
  "account/security/username",
  "account/security/password",
  "account/sessions",
  "account/devices",
  "account/settings",
  "account/data",
  "account/mfa",
  "account/mfa/totp",
  "account/mfa/passkeys",
  "account/mfa/sms",
  "account/mfa/email-otp",
  "account/mfa/backup-codes",
  "account/identities",
  "account/phone",
  "account/delete",
  "oauth/grants",
];
const PUB = [
  "login",
  "register",
  "forgot-password",
  "device",
  "magic-link",
  "reset-password",
  "verify-email",
  "sms-login",
];
const short = (r) => r.replace(/0[0-9a-f-]{35}|[0-9a-f]{8}-[0-9a-f-]{27}/, "ID");
const theme = async (n) => {
  await open(a, "/branding");
  await W(a, 900);
  const c = a.locator("main").last().getByText(n, { exact: true }).locator("xpath=ancestor::*[.//button][1]");
  await c.getByRole("button").last().click();
  const i = a.getByRole("menuitem", { name: /Activate|Set as active/i });
  if ((await i.count()) && (await i.first().isEnabled())) {
    await i.first().click();
    const d = dlg(a);
    if (await d.count())
      await d
        .getByRole("button")
        .filter({ hasNotText: /Cancel|Close/ })
        .last()
        .click();
    await su(a);
    await W(a, 1200);
  } else await a.keyboard.press("Escape");
};
const look = async (p, base, list, w, h, tag) => {
  await p.setViewportSize({ width: w, height: h });
  const bad = [];
  let n = 0;
  for (const r of list) {
    await p.goto(base + "/" + r);
    await W(p, 1000);
    n++;
    const l = await audit(p, tag + " " + r).catch((e) => ["axe critical audit failed " + e.message.slice(0, 80)]);
    for (const x of l)
      if (/axe (serious|critical)|WIDER|OVERFLOW|scroll/i.test(x)) bad.push(short(r) + ": " + x.trim().slice(0, 160));
  }
  ok(!bad.length, bad.length + " findings: " + bad.slice(0, 5).join(" || "));
  return n + " pages";
};
const SIZES = [
  ["desktop", 1440, 900],
  ["tablet", 820, 1180],
  ["phone", 390, 844],
];
const E =
  "No text without contrast, no serious accessibility fault (axe, WCAG 2.2 A and AA), no page wider than the screen";
if (PART === "look") {
  const T = process.env.THEME;
  const p = await f.user("Fpub", { fresh: true });
  await theme(T);
  for (const [n, w, h] of SIZES) {
    const I = (T === "light" ? 1 : 4) + SIZES.findIndex((s) => s[0] === n);
    await C(
      "LOK-0" + I,
      "Look of every page",
      `Console, ${T} theme, ${n}`,
      `Open all ${R.length} pages at ${w} × ${h} pixels; check each with axe and measure it`,
      E,
      () => look(a, CON, R, w, h, T + n),
      a,
    );
    await C(
      "LOK-1" + I,
      "Look of every page",
      `Login app, ${T} theme, ${n}`,
      `Open ${PUB.length} public and ${ACC.length} account pages at ${w} × ${h} pixels; check each with axe and measure it`,
      E,
      async () => {
        const x = await look(p, IDN, PUB, w, h, "pub");
        const y = await look(a, IDN, ACC, w, h, "acc");
        return x + " and " + y;
      },
      a,
    );
  }
  await a.setViewportSize({ width: 1280, height: 800 });
  await theme("light");
}
if (PART === "tabs") {
  const one = (t, c, w) => id(t, c, w);
  const TB = [
    [
      "users/" + one("users", "user_uuid", "username='maya'"),
      ["overview", "profiles", "roles", "sessions", "devices", "mfa", "identities", "consents", "activity", "metadata"],
    ],
    [
      "clients/" + S.spaUuid,
      ["overview", "credentials", "uris", "config", "apis", "roles", "identity-providers", "metadata"],
    ],
    ["roles/" + one("roles", "role_uuid", "name='editor'"), ["permissions", "users", "policies"]],
    ["services/" + one("services", "service_uuid", "name='notes'"), ["apis", "policies"]],
    ["policies/" + one("policies", "policy_uuid", "true"), ["statements", "roles", "services", "history"]],
    [
      "registration-flows/" + one("registration_flows", "registration_flow_uuid", "name='beta-testers'"),
      ["config", "roles"],
    ],
    ["webhooks/" + one("webhook_endpoints", "webhook_endpoint_uuid", "true"), ["overview", "deliveries", "events"]],
    [
      "workload-identity/" + one("workload_identity_federations", "workload_identity_federation_uuid", "true"),
      ["trust", "issued-token"],
    ],
    [
      "providers/identity/" + one("identity_providers", "identity_provider_uuid", "is_system"),
      ["connection", "configuration", "connected-clients"],
    ],
    ["branding/templates/" + one("branding", "branding_uuid", "name='dark'"), ["overview", "theme", "clients"]],
    ["branding/email-templates/" + one("email_templates", "email_template_uuid", "true"), ["preview", "content"]],
    ["branding/sms-templates/" + one("sms_templates", "sms_template_uuid", "true"), ["preview", "content"]],
  ].flatMap(([r, t]) => t.map((x) => r + "?tab=" + x));
  for (const [i, [n, w, h]] of SIZES.entries())
    await C(
      "LOK-2" + (i + 1),
      "Look of every page",
      "Every tab of every record, " + n,
      `Open ${TB.length} tabs of 12 kinds of records at ${w} × ${h} pixels; check each with axe and measure it`,
      E,
      () => look(a, CON, TB, w, h, "tab" + n),
      a,
    );
}
if (PART === "zoom")
  for (const [z, w, h] of [
    ["200 %", 640, 400],
    ["400 %", 320, 256],
  ])
    for (const [k, app, base, list] of [
      [1, "Console", CON, R],
      [2, "Login app", IDN, ACC],
    ])
      await C(
        "ZOM-0" + ((z === "200 %" ? 0 : 2) + k),
        "Accessibility: zoom",
        app + " at " + z,
        "Open all " + list.length + " pages at " + z + " zoom",
        "Nothing is wider than the screen, no button is out of reach (WCAG 1.4.10)",
        async () => {
          await a.setViewportSize({ width: w, height: h });
          const bad = [];
          for (const r of list) {
            await a.goto(base + "/" + r);
            await W(a, 850);
            const d = await a.evaluate(() => {
              const o = [],
                W = innerWidth;
              if (document.documentElement.scrollWidth > W + 1) o.push("page " + document.documentElement.scrollWidth);
              const sc = (e) => {
                for (let x = e.parentElement; x; x = x.parentElement) {
                  const s = getComputedStyle(x);
                  if (/auto|scroll/.test(s.overflowX) && x.scrollWidth > x.clientWidth) return true;
                }
                return false;
              };
              for (const e of document.querySelectorAll(
                "main button,main a,main input,main h1,main h2,main p,main label,header button",
              )) {
                const r = e.getBoundingClientRect();
                if (!r.width || e.closest(".sr-only") || getComputedStyle(e).position === "fixed") continue;
                if ((r.right > W + 2 || r.left < -2) && !sc(e))
                  o.push("out: " + (e.innerText || e.ariaLabel || "").slice(0, 25));
              }
              return o.slice(0, 3);
            });
            if (d.length) bad.push(short(r) + " " + d.join(", "));
          }
          await a.setViewportSize({ width: 1280, height: 800 });
          ok(!bad.length, bad.slice(0, 5).join(" || "));
          return list.length + " pages";
        },
        a,
      );
if (PART === "keys") {
  await a.addInitScript(() => {
    window.__f = () => {
      const e = document.activeElement;
      if (!e || e === document.body) return null;
      const r = e.getBoundingClientRect();
      const lab =
        e.getAttribute("aria-label") ||
        (e.getAttribute("aria-labelledby") || "")
          .split(" ")
          .map((i) => document.getElementById(i)?.innerText || "")
          .join(" ")
          .trim() ||
        (e.labels && [...e.labels].map((l) => l.innerText).join(" ")) ||
        e.innerText ||
        e.title ||
        e.getAttribute("placeholder") ||
        "";
      const ring = (x) => {
        const c = getComputedStyle(x);
        return (
          (c.outlineStyle !== "none" &&
            parseFloat(c.outlineWidth) > 0 &&
            !/rgba\(\d+, \d+, \d+, 0\)|transparent/.test(c.outlineColor)) ||
          (/rgb/.test(c.boxShadow) &&
            c.boxShadow
              .split(/,(?![^(]*\))/)
              .some(
                (s) =>
                  !/rgba\(0, 0, 0, 0\)/.test(s) &&
                  / [1-9][\d.]*px( inset)?$/.test(s.trim()) &&
                  !/rgba\(15, 23, 42/.test(s),
              ))
        );
      };
      return {
        n: lab.trim().slice(0, 40),
        t: e.tagName,
        off: r.bottom <= 0 || r.top >= innerHeight || r.right <= 0 || r.left >= innerWidth,
        ring:
          ring(e) ||
          (/date|time/.test(e.type || "") && !e.matches(":focus-visible")) ||
          /rgb\((37, 99, 235|30, 75, 200)\)/.test(getComputedStyle(e, "::after").boxShadow) ||
          [1, 2, 3, 4].some((n) => {
            let x = e;
            for (let i = 0; i < n && x; i++) x = x.parentElement;
            return x && /rgb\((37, 99, 235|30, 75, 200)\) 0px 0px 0px [1-9]/.test(getComputedStyle(x).boxShadow);
          }) ||
          (e.parentElement && ring(e.parentElement)) ||
          (e.nextElementSibling && ring(e.nextElementSibling)),
        k:
          e.tagName +
          e.id +
          "|" +
          Math.round(r.left) +
          "," +
          Math.round(r.top + (document.querySelector("main")?.scrollTop || 0) + scrollY),
      };
    };
  });
  let stops = 0;
  for (const [k, app, base, list] of [
    [1, "Console", CON, R.filter((r) => !/edit$/.test(r))],
    [2, "Login app", IDN, ACC],
  ])
    await C(
      "KBD-0" + k,
      "Accessibility: keyboard",
      app + " with the Tab key only",
      "Walk through all " + list.length + " pages with Tab",
      "Every stop has a name and a visible ring and is on the screen; nothing traps the focus (WCAG 2.1.1, 2.4.7)",
      async () => {
        stops = 0;
        const bad = [];
        for (const r of list) {
          await a.goto(base + "/" + r);
          await W(a, 900);
          const ks = [];
          let last = "",
            same = 0;
          for (let i = 0; i < 130; i++) {
            await a.keyboard.press("Tab");
            await W(a, 170);
            const s = await a.evaluate(() => window.__f());
            if (!s) break;
            if (s.k === last) {
              if (++same > 8) {
                bad.push(short(r) + " trap at " + s.n);
                break;
              }
            } else same = 0;
            last = s.k;
            if (i > 6 && ks[0] === s.k) break;
            ks.push(s.k);
            stops++;
            if (!s.n) bad.push(short(r) + " no name " + s.t);
            if (s.off) bad.push(short(r) + " off screen " + s.n);
            if (!s.ring) bad.push(short(r) + " no ring " + s.n);
          }
        }
        ok(!bad.length, [...new Set(bad)].slice(0, 6).join(" || "));
        return list.length + " pages, " + stops + " stops";
      },
      a,
    );
  await C(
    "KBD-03",
    "Accessibility: keyboard",
    "Labels and descriptions",
    "On every page of both apps, compare all ids and what refers to them",
    "No id is used twice; every label and description points at something",
    async () => {
      const bad = [];
      for (const [base, list] of [
        [CON, R],
        [IDN, ACC],
      ])
        for (const r of list) {
          await a.goto(base + "/" + r);
          await W(a, 750);
          const d = await a.evaluate(() => {
            const c = {};
            document.querySelectorAll("[id]").forEach((e) => (c[e.id] = (c[e.id] || 0) + 1));
            return [
              ...Object.entries(c)
                .filter(([, v]) => v > 1)
                .map(([k]) => "twice " + k),
              ...[...document.querySelectorAll("label[for]")]
                .filter((l) => !document.getElementById(l.htmlFor))
                .map((l) => "label " + l.htmlFor),
              ...[...document.querySelectorAll("[aria-describedby],[aria-labelledby]")].flatMap((e) =>
                ["aria-describedby", "aria-labelledby"].flatMap((x) =>
                  (e.getAttribute(x) || "").split(" ").filter((i) => i && !document.getElementById(i)),
                ),
              ),
            ];
          });
          if (d.length) bad.push(short(r) + " " + d.slice(0, 3).join(", "));
        }
      ok(!bad.length, bad.slice(0, 5).join(" || "));
      return R.length + ACC.length + " pages";
    },
    a,
  );
}
if (PART === "records") {
  const N = "00000000-0000-4000-8000-00000000dead";
  const B = [
    "apis",
    "clients",
    "policies",
    "roles",
    "services",
    "users",
    "webhooks",
    "tenants",
    "providers/identity",
    "registration-flows",
    "workload-identity",
    "branding/email-templates",
    "branding/sms-templates",
  ];
  const P = [
    ...B.flatMap((b) => [b + "/" + N, b + "/" + N + "/edit"]),
    "event-routes/" + N + "/edit",
    "logs/" + N,
    "audit-log/" + N,
    "invites/" + N,
  ];
  let mode;
  await a.route(
    (u) => u.href.includes(N) && u.pathname.includes("/api/"),
    (r) =>
      mode === "404"
        ? r.continue()
        : mode === "cut"
          ? r.abort()
          : r.fulfill({ status: +mode, contentType: "application/json", body: '{"success":false,"error":"x"}' }),
  );
  for (const [i, [mo, t, re]] of [
    ["404", "that does not exist", /not found/i],
    ["503", "while the server is down", /Couldn't load this page/],
    ["403", "that the role may not see", /don't have access/],
    ["cut", "with the connection cut", /Couldn't load this page/],
  ].entries())
    await C(
      "REC-0" + (i + 1),
      "Records",
      "A record " + t,
      "Open " + P.length + " record pages and edit forms",
      "The page says which it is; no form opens; one message, not two",
      async () => {
        mode = mo;
        for (const r of P) {
          await a.goto(CON + "/" + r);
          await see(a, re, 9000);
          is(await a.locator(".Toastify__toast").count(), 0, r + " pop-up");
          is(await a.getByRole("button", { name: /^(Update|Save)/ }).count(), 0, r + " form");
        }
        return P.length + " pages";
      },
      a,
    );
  mode = "404";
  let m2;
  await a.route(
    (u) => /\/clients\/[^/]+\/config$|registration_flows\/[^/]+\/roles/.test(u.pathname),
    async (r) =>
      r.request().method() !== "GET" || !m2
        ? r.continue()
        : r.fulfill({ status: m2, contentType: "application/json", body: '{"success":false}' }),
  );
  await C(
    "REC-05",
    "Records",
    "Half of a record does not load",
    "Let the settings of an app and the roles of a flow fail with 503 and 403 while the edit page opens",
    "The form does not open, so a save cannot wipe what the person did not see",
    async () => {
      const h = () =>
        sql(
          "select md5((select string_agg(config::text,'' order by client_id) from clients)||(select count(*) from registration_flow_roles))",
        );
      const b = h();
      for (const s of [503, 403])
        for (const u of [
          "/clients/" + S.spaUuid + "/edit",
          "/registration-flows/" + id("registration_flows", "registration_flow_uuid", "name='beta-testers'") + "/edit",
        ]) {
          m2 = s;
          await a.goto(CON + u);
          await see(a, s === 503 ? /Couldn't load this page/ : /don't have access/, 9000);
          is(await a.getByRole("button", { name: /^Update/ }).count(), 0);
        }
      m2 = 0;
      is(h(), b);
      return "4 tries, nothing changed";
    },
    a,
  );
  await C(
    "NAV-01",
    "Navigation",
    "Back right after a save",
    "Create a policy, press Back in the first instant; five times",
    "An empty form each time; one policy each",
    async () => {
      const n0 = +sql("select count(*) from policies");
      for (let i = 0; i < 5; i++) {
        await a.goto(CON + "/policies/create");
        const nm = a.getByRole("textbox", { name: "Policy Name" });
        await nm.waitFor();
        await W(a, 300);
        await nm.fill("p:back" + (Date.now() % 1e7));
        await a.getByRole("textbox", { name: "Version" }).fill("v1");
        await a.getByRole("textbox", { name: "Description" }).fill("Back test");
        await a.getByPlaceholder("e.g., auth:users, auth:*, *").fill("notes:*");
        await a.getByPlaceholder("e.g., users:read, users:write, users:*").fill("notes:read");
        await btn(a, "Create Policy").click();
        const t = a.getByText("Policy created successfully").first();
        if (!i) await su(a);
        await t.waitFor();
        await a.goBack();
        await W(a, 1200);
        is(await nm.inputValue(), "", "try " + (i + 1));
      }
      is(+sql("select count(*) from policies"), n0 + 5);
      return "5 of 5";
    },
    a,
  );
}
await a.keep();
await f.done();
