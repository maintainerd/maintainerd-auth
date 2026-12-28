// helpers for testing by hand: every page's errors are written down
import { chromium, expect } from "@playwright/test";
import { appendFileSync, readdirSync, readFileSync, statSync, existsSync } from "node:fs";
export { expect };
export const CON = "https://console.auth.maintainerd.local",
  IDN = "https://identity.auth.maintainerd.local",
  APP = "https://app.pinelog.test";
export const MAIL = "/tmp/all/web/e2e/.stack/mail";
let n = Number(process.env.N || 0);
const area = process.env.AREA || "x";
export const b = await chromium.launch();
export async function user(name = "u", opts = {}) {
  const x = await b.newContext({
    viewport: { width: 1280, height: 800 },
    ignoreHTTPSErrors: true,
    locale: "en-US",
    timezoneId: "Asia/Manila",
    ...(existsSync(`/tmp/film/qa/${name}.json`) && !opts.fresh ? { storageState: `/tmp/film/qa/${name}.json` } : {}),
    ...opts,
  });
  const p = await x.newPage();
  p.setDefaultTimeout(opts.timeout ?? 9000);
  const log = (...a) => {
    const l = `[${area}/${name}] ${a.join(" ")}`;
    console.log(l);
    appendFileSync("/tmp/film/qa/issues.log", l + "\n");
  };
  p.on("pageerror", (e) => log("PAGEERROR", e.message.slice(0, 300)));
  p.on("console", (m) => {
    if (["error", "warning"].includes(m.type()) && !/Failed to load resource/.test(m.text()))
      log("CONSOLE", m.type(), m.text().slice(0, 260));
  });
  p.on("response", async (r) => {
    if (r.status() >= 400) {
      let t = "";
      try {
        t = (await r.text()).replace(/\s+/g, " ").slice(0, 200);
      } catch {}
      log(
        "HTTP",
        r.status(),
        r.request().method(),
        r
          .url()
          .replace(/^https:\/\/[^/]+/, "")
          .slice(0, 130),
        t,
      );
    }
  });
  p.on("dialog", (d) => {
    log("DIALOG", d.message());
    d.accept();
  });
  p.s = async (label, o = {}) => {
    await p.waitForTimeout(o.wait ?? 450);
    const f = `/tmp/film/qa/${area}_${String(++n).padStart(2, "0")}_${label}.png`;
    await p.screenshot({ path: f, fullPage: !!o.full });
    return f;
  };
  p.keep = () => x.storageState({ path: `/tmp/film/qa/${name}.json` });
  if (!opts.fresh && existsSync(`/tmp/film/qa/${name}.json`)) kept.push(p.keep);
  p.btn = (t, o = {}) => p.getByRole("button", { name: t, ...o });
  p.box = (t, o = {}) => p.getByRole("textbox", { name: t, ...o });
  p.lnk = (t, o = {}) => p.getByRole("link", { name: t, ...o });
  p.step = async (label, fn) => {
    try {
      await fn();
      console.log("  ok  ", label);
    } catch (e) {
      log("STEP FAILED", label, "::", String(e.message).split("\n").slice(0, 3).join(" | ").slice(0, 400));
      await p.s("FAIL_" + label.replace(/\W+/g, "-").slice(0, 40)).catch(() => {});
    }
  };
  p.pick = async (combo, opt) => {
    await combo.click();
    await p.getByRole("option", { name: opt }).first().click();
  };
  return p;
}
export function mails(to) {
  return readdirSync(MAIL)
    .map((f) => MAIL + "/" + f)
    .sort((a, b) => statSync(b).mtimeMs - statSync(a).mtimeMs)
    .map((f) => readFileSync(f, "utf8"))
    .filter((m) => !to || m.includes(to));
}
export async function mail(to, since = 0, re) {
  for (let i = 0; i < 40; i++) {
    for (const f of readdirSync(MAIL).map((f) => MAIL + "/" + f)) {
      if (statSync(f).mtimeMs >= since) {
        const t = readFileSync(f, "utf8");
        if (t.includes(to) && (!re || re.test(t))) return t;
      }
    }
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error("no mail for " + to);
}
export const kept = [];
export const end = async () => {
  for (const k of kept) await k().catch(() => {});
  await b.close();
  process.exit(0);
};
export const T = async (p, k = 500) => (await p.locator("body").innerText()).replace(/\s*\n+\s*/g, " / ").slice(0, k);
export const show = async (p, l, k) =>
  console.log(
    `  [${l}] ${p
      .url()
      .replace(/^https:\/\//, "")
      .slice(0, 90)} :: ${await T(p, k)}`,
  );
import { totp as _t, step } from "./lib.mjs";
let lastStep = 0;
// a code whose 30 s window was not used yet
export async function code(secret) {
  let s = step();
  while (s <= lastStep) {
    await new Promise((r) => setTimeout(r, 1000));
    s = step();
  }
  lastStep = s;
  return _t(secret, s);
}
export const raw = (secret, off = 0) => _t(secret, step() + off);
export async function stepUp(p, secret, again = true) {
  const d = p.getByRole("dialog", { name: /Confirm it/ });
  try {
    await d.waitFor({ timeout: 4000 });
  } catch {
    return false;
  }
  const inp = d.getByRole("textbox");
  await inp.waitFor();
  await inp.fill(await code(secret));
  await d.getByRole("button", { name: "Verify" }).click();
  try {
    await d.waitFor({ state: "hidden", timeout: 5000 });
  } catch {
    await inp.fill(await code(secret));
    await d.getByRole("button", { name: "Verify" }).click();
    await d.waitFor({ state: "hidden" });
  }
  return true;
}
export const toast = async (p) =>
  console.log(
    "   toast:",
    (await p.locator(".Toastify__toast,[data-sonner-toast]").allInnerTexts()).join(" | ").slice(0, 300),
  );
import { readFileSync as _r } from "node:fs";
export const M = async (p, l, k = 700) =>
  console.log(
    `  [${l}] ${p
      .url()
      .replace(/^https:\/\/[^/]+/, "")
      .slice(0, 80)} :: ${(await p.locator("main").last().innerText()).replace(/\s*\n+\s*/g, " / ").slice(0, k)}`,
  );
export const D = async (p, l, k = 700) => {
  const d = p.locator("[role=dialog],[role=alertdialog]").last();
  console.log(
    `  [${l}] dialog: ${(await d.count()) ? (await d.innerText()).replace(/\s*\n+\s*/g, " / ").slice(0, k) : "none"}`,
  );
};
export const sec = () => _r("/tmp/film/qa/admin.secret", "utf8");
export const row = (p, t) => p.getByRole("row").filter({ hasText: t }).first();
export const menu = async (p, t) => {
  await row(p, t).getByRole("button", { name: /menu/i }).click();
  await p.waitForTimeout(250);
  console.log("   menu:", (await p.getByRole("menuitem").allInnerTexts()).join(" | "));
};
export const su = async (p) => {
  if (await stepUp(p, sec())) console.log("   (second factor)");
};
export const signin = async (p, id, pw, url = CON) => {
  await p.goto(url);
  const b = p.getByRole("button", { name: "Sign in" });
  await b.waitFor();
  if (!/identity/.test(p.url())) {
    await b.click();
    await p.waitForURL(/identity/);
    await p
      .getByLabel(/^Password/)
      .first()
      .waitFor();
  }
  await p.getByRole("textbox", { name: /Email/ }).fill(id);
  await p
    .getByLabel(/^Password/)
    .first()
    .fill(pw);
  await p.getByRole("button", { name: "Sign in" }).click();
  await p.waitForTimeout(3500);
};
export const act = async (p, item, confirm) => {
  await p.getByRole("button", { name: /Open actions/ }).click();
  await p.getByRole("menuitem", { name: item, exact: true }).click();
  await p.waitForTimeout(500);
  await D(p, item, 400);
  if (confirm) {
    const d = p.locator("[role=dialog],[role=alertdialog]").last();
    const typed = d.getByRole("textbox");
    if (await typed.count()) await typed.first().fill(confirm.type ?? "");
    await d.getByRole("button", { name: confirm.btn }).last().click();
    await su(p);
    await p.waitForTimeout(1100);
    await toast(p);
  }
};
export const otpFrom = async (to, t, re = /\b\d{6}\b/) => {
  const m = await mail(to, t);
  const raw = JSON.parse(m)
    .raw.replace(/=\r?\n/g, "")
    .replace(/=3D/g, "=")
    .replace(/&amp;/g, "&");
  return {
    raw,
    code: (raw.match(re) || [])[0],
    links: [...raw.matchAll(/https:\/\/[^\s"<>]+/g)].map((x) => x[0]),
    subject: (raw.match(/^Subject: (.*)$/m) || [])[1],
  };
};
