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
const PUB = ["login", "register", "forgot-password", "device", "magic-link", "reset-password", "verify-email", "sms-login"];
const short = (r) => r.replace(/0[0-9a-f-]{35}|[0-9a-f]{8}-[0-9a-f-]{27}/, "ID");
import { writeFileSync as wf } from "node:fs";
const M = () => {
  const vis = (e) => {
    const r = e.getBoundingClientRect(),
      s = getComputedStyle(e);
    return (
      r.width > 1 &&
      r.height > 1 &&
      s.visibility !== "hidden" &&
      +s.opacity > 0 &&
      !e.closest(".sr-only,[aria-hidden=true] [aria-hidden=true]")
    );
  };
  const o = [],
    px = (v) => Math.round(parseFloat(v) * 100) / 100;
  const kind = (e) => {
    const c = (s) => e.closest(s);
    if (c("[role=tab]")) return "tab";
    if (c("header") && !c("main")) return "top bar";
    if (c("nav,aside,[data-sidebar]") && !c("main")) return "menu";
    if (c("h1")) return "h1";
    if (c("h2")) return "h2";
    if (c("h3")) return "h3";
    if (c("h4,h5")) return "h4";
    if (c("th")) return "table head";
    if (c("[data-md-status-badge],[data-slot=badge]")) return "badge";
    if (c("td")) return "table cell";
    if (c("button,[role=button]")) return "button";
    if (c("label,[data-slot=field-label]")) return "label";
    if (c("[data-slot=field-description]")) return "field help";
    if (c("[data-slot=card-title]")) return "card title";
    if (c("[data-slot=card-description]")) return "card description";
    if (c("a")) return "link";
    if (c("code,pre,kbd")) return "code";
    return "text";
  };
  const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  while (w.nextNode()) {
    const t = w.currentNode.textContent.trim(),
      e = w.currentNode.parentElement;
    if (!t || !e || /SCRIPT|STYLE/.test(e.tagName) || !vis(e)) continue;
    const s = getComputedStyle(e),
      r = e.getBoundingClientRect();
    o.push(["T", kind(e), px(s.fontSize), s.fontWeight, px(s.lineHeight), t.slice(0, 50), Math.round(r.left), Math.round(r.top)]);
  }
  for (const e of document.querySelectorAll("button,input:not([type=hidden]),select,textarea,[role=combobox],[role=tab],a[href]")) {
    if (!vis(e)) continue;
    const r = e.getBoundingClientRect(),
      s = getComputedStyle(e);
    const k = e.getAttribute("role") || e.tagName.toLowerCase();
    o.push([
      "C",
      k + (e.type && k === "input" ? ":" + e.type : ""),
      Math.round(r.height * 10) / 10,
      Math.round(r.width * 10) / 10,
      px(s.fontSize),
      (e.getAttribute("aria-label") || e.innerText || e.placeholder || e.name || "").trim().replace(/\s+/g, " ").slice(0, 40),
      !!e.closest("main"),
      Math.round(r.left),
      Math.round(r.top),
    ]);
  }
  for (const e of document.querySelectorAll("main svg")) {
    if (!vis(e) || e.closest(".recharts-wrapper")) continue;
    const r = e.getBoundingClientRect(),
      p = e.parentElement;
    o.push(["I", kind(p), Math.round(r.width * 10) / 10, Math.round(r.height * 10) / 10, px(getComputedStyle(p).fontSize)]);
  }
  // clipped text and layout
  for (const e of document.querySelectorAll("main *")) {
    if (!vis(e) || !e.childNodes.length) continue;
    const s = getComputedStyle(e);
    if ([...e.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim())) {
      if (s.overflow !== "visible" && e.scrollWidth > e.clientWidth + 1)
        o.push(["X", "cut", e.innerText.slice(0, 60), e.clientWidth, e.scrollWidth]);
      const r = e.getBoundingClientRect(),
        n = e.innerText.length;
      if (n > 5 && r.width < 40 && r.height > 70)
        o.push(["X", "squeezed", e.innerText.slice(0, 40), Math.round(r.width), Math.round(r.height)]);
    }
  }
  for (const e of document.querySelectorAll("[role=tablist]")) {
    o.push([
      "X",
      "tabs",
      e.children.length,
      e.clientWidth,
      e.scrollWidth,
      Math.round([...e.children].reduce((a, c) => Math.max(a, c.getBoundingClientRect().right), 0) - e.getBoundingClientRect().left),
    ]);
  }
  const m = document.querySelector("main");
  const kids = m
    ? [...m.querySelectorAll("[data-slot=card],form,table")].filter(vis).map((e) => {
        const r = e.getBoundingClientRect();
        return [e.dataset.slot || e.tagName, Math.round(r.left), Math.round(r.top), Math.round(r.width), Math.round(r.height)];
      })
    : [];
  o.push(["L", document.documentElement.scrollWidth, innerWidth, document.documentElement.scrollHeight, kids.slice(0, 14)]);
  return o;
};

const U = "users/" + id("users", "user_uuid", "email='alex@acme.test'");
const cl = "clients/" + S.spaUuid,
  ro = "roles/" + id("roles", "role_uuid", "name='editor'");
R.push(
  U,
  ...["profiles", "roles", "identities", "mfa", "sessions", "activity", "consents", "devices", "metadata"].map((t) => U + "?tab=" + t),
);
const out = {};
const sizes = (process.env.VP || "1857x1070,1440x900,390x844").split(",");
for (const v of sizes) {
  const [w, ht] = v.split("x").map(Number);
  await a.setViewportSize({ width: w, height: ht });
  for (const [app, base, list] of [
    ["c", CON, R],
    ["i", IDN, ACC],
  ])
    for (const r of [...new Set(list)]) {
      if (process.env.ONLYP && !new RegExp(process.env.ONLYP).test(r)) continue;
      try {
        await a.goto(base + "/" + r);
        await a.locator("main").last().waitFor();
        await W(a, 1100);
        await a.evaluate(() => document.fonts.ready);
        out[v + " " + app + " " + r] = await a.evaluate(M);
        if ((w > 1400 && w < 1900) || w === 390)
          await a.screenshot({ path: "/tmp/film/size/" + v + "_" + app + "_" + short(r).replace(/[^\w]+/g, "-") + ".png", fullPage: true });
      } catch (e) {
        console.log("ERR", v, r, e.message.slice(0, 150));
      }
    }
  console.log(v, Object.keys(out).length);
}
{
  const x = await f.b.newContext({ viewport: { width: 1440, height: 900 }, ignoreHTTPSErrors: true, locale: "en-US" }),
    p = await x.newPage();
  for (const v of sizes) {
    const [w, ht] = v.split("x").map(Number);
    await p.setViewportSize({ width: w, height: ht });
    for (const r of PUB) {
      try {
        await p.goto(IDN + "/" + r);
        await W(p, 1400);
        out[v + " p " + r] = await p.evaluate(M);
        await p.screenshot({ path: "/tmp/film/size/" + v + "_p_" + r + ".png", fullPage: true });
      } catch (e) {
        console.log("ERR", r, e.message.slice(0, 100));
      }
    }
  }
}
wf("/tmp/film/size/out.json", JSON.stringify(out));
await f.b.close();
process.exit(0);
