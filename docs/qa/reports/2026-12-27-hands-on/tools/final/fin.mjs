// The final pass: every case checks itself and writes one line to final/results.jsonl
export * from "./qa.mjs";
import * as q from "./qa.mjs";
import { appendFileSync, readFileSync, writeFileSync, existsSync, mkdirSync } from "node:fs";
import { execSync } from "node:child_process";
const SF = "final/state.json";
export const S = existsSync(SF) ? JSON.parse(readFileSync(SF, "utf8")) : {};
export const save = () => writeFileSync(SF, JSON.stringify(S, null, 1));
export const sql = (s) =>
  execSync("psql -h 127.0.0.1 -p 5544 -U maintainerd final -At", { input: s }).toString().trim();
mkdirSync("final/shots", { recursive: true });
let bad = 0,
  good = 0;
const only = process.env.ONLY;
const clean = (t) =>
  String(t ?? "")
    .replace(/\s*\n+\s*/g, " / ")
    .replace(/\s+/g, " ")
    .slice(0, 400);
// C: one scenario. fn does the steps and returns what was seen; it throws when something is not as expected
export async function C(id, area, title, steps, expected, fn, p) {
  if (only && !id.startsWith(only)) return;
  const t = Date.now();
  let r;
  try {
    const seen = await fn();
    r = { status: "pass", actual: clean(seen ?? "As expected") };
    good++;
  } catch (e) {
    r = { status: "fail", actual: clean(e.message) };
    bad++;
  }
  const shot = p ? `final/shots/${id}.png` : "";
  if (p) await p.screenshot({ path: shot }).catch(() => {});
  appendFileSync(
    "final/results.jsonl",
    JSON.stringify({
      id,
      area,
      title,
      steps,
      expected,
      ...r,
      evidence: shot.replace("final/", ""),
      at: new Date().toISOString(),
      ms: Date.now() - t,
    }) + "\n",
  );
  console.log(
    `${r.status === "pass" ? "PASS" : "FAIL"} ${id} ${title}${r.status === "pass" ? "" : "\n     " + r.actual}`,
  );
}
export const done = async () => {
  console.log(`== ${good} passed, ${bad} failed`);
  save();
  await q.end();
};
// see: the text appears within the time; returns the sentence it was found in
export async function see(p, re, ms = 8000) {
  const end = Date.now() + ms;
  let t = "";
  while (Date.now() < end) {
    t = await p
      .locator("body")
      .innerText()
      .catch(() => "");
    const m = t.match(re);
    if (m) {
      const i = t.lastIndexOf("\n", m.index) + 1;
      const j = t.indexOf("\n", m.index + m[0].length);
      return t.slice(i, j < 0 ? undefined : j).trim();
    }
    await p.waitForTimeout(120);
  }
  throw new Error(`did not see ${re} on ${p.url()} :: ${clean(t).slice(0, 300)}`);
}
export async function not(p, re, ms = 700) {
  await p.waitForTimeout(ms);
  const t = await p.locator("body").innerText();
  const m = t.match(re);
  if (m) throw new Error(`unexpected ${m[0]} on ${p.url()}`);
}
export async function at(p, re, ms = 12000) {
  await p
    .waitForURL((u) => re.test(u.href), { timeout: ms })
    .catch(() => {
      throw new Error(`expected address ${re}, got ${p.url()} :: `);
    });
  return p.url().replace(/\?.*/, "");
}
export const is = (a, b, l = "") => {
  if (JSON.stringify(a) !== JSON.stringify(b))
    throw new Error(`${l} expected ${JSON.stringify(b)}, got ${JSON.stringify(a)}`);
  return a;
};
export const ok = (v, l) => {
  if (!v) throw new Error(l);
  return l;
};
export const dlg = (p) => p.locator("[role=dialog],[role=alertdialog]").last();
export const open = async (p, path, wait = /./) => {
  await p.goto(/^http/.test(path) ? path : q.CON + path);
  await p.locator("main").last().waitFor();
  await p.waitForTimeout(700);
};
export const su = (p, sec = S.alexSecret) => q.stepUp(p, sec);
export const fill = async (p, o) => {
  for (const [k, v] of Object.entries(o))
    await p
      .getByRole("textbox", { name: new RegExp("^" + k) })
      .first()
      .fill(v);
};
export const pass = (p, l) => p.getByLabel(new RegExp("^" + l)).first();
export const login = async (p, id, pw, url = q.IDN + "/login") => {
  await p.goto(url);
  const b = p.getByRole("button", { name: "Sign in" });
  await b.waitFor();
  if (!/identity/.test(p.url())) {
    await b.click();
    await p.waitForURL(/identity/);
  }
  await p.getByRole("textbox", { name: /Email/ }).fill(id);
  await pass(p, "Password").fill(pw);
  await p.getByRole("button", { name: "Sign in" }).click();
};
export const pin = async (p, c) => {
  const i = p.getByRole("main").last().getByRole("textbox").last();
  await i.fill(c);
};
export const menu = async (p, t, item) => {
  const r = p.getByRole("row").filter({ hasText: t }).first();
  await r.waitFor();
  await r.getByRole("button", { name: /menu/i }).click();
  await p.getByRole("menuitem", { name: item }).click();
  await p.waitForTimeout(300);
};
export const action = async (p, item) => {
  await p.getByRole("button", { name: /Open actions/ }).click();
  await p.getByRole("menuitem", { name: item }).click();
  await p.waitForTimeout(400);
};
export const btn = (p, n) => p.getByRole("button", { name: n });
export const profile = async (p, f, l) => {
  await p.waitForURL(/register\/profile/, { timeout: 12000 });
  await p.getByRole("textbox", { name: /First Name/ }).fill(f);
  await p.getByRole("textbox", { name: /Last Name/ }).fill(l);
  await p.pick(p.getByRole("combobox", { name: /Gender/ }), "Prefer not to say");
  await btn(p, /Create Profile/).click();
};
export const PW = { alex: "Passw0rd!Acme", maya: "Winter-Sun-42!", noah: "Winter-Sun-43!", ivy: "Quiet-River-31!" };
// signIn: a fresh sign-in with the second factor, so that a part does not depend on the age of a snapshot
export async function signIn(name, id, pw, secret, base = q.CON) {
  const p = await q.user(name, { fresh: true });
  p.keepAs = name;
  await login(p, id, pw, base);
  if (secret) {
    await p.getByText(/Two-step verification/).waitFor();
    await p
      .getByRole("radio", { name: /Authenticator/i })
      .or(p.getByRole("button", { name: /Authenticator/i }))
      .first()
      .click({ timeout: 1500 })
      .catch(() => {});
    const i = p.getByRole("textbox").last();
    await i.fill(await q.code(secret));
    await p
      .getByRole("button", { name: "Verify" })
      .last()
      .click({ timeout: 2500 })
      .catch(() => {});
  }
  await p.waitForURL((u) => u.host === new URL(base).host || /account\//.test(u.pathname), { timeout: 20000 });
  await p.waitForTimeout(1500);
  return p;
}
export const admin = () => signIn("Falex", "alex@acme.test", PW.alex, S.alexSecret);

// apiCall: a request with the cookies of the page, as the app itself sends it
export const apiCall = (p, m, u, b) =>
  p.evaluate(
    async ([m, u, b]) => {
      const c = document.cookie.split("; ").find((s) => /csrf/i.test(s));
      const r = await fetch("/api/v1" + u, {
        method: m,
        credentials: "include",
        headers: {
          "Content-Type": "application/json",
          ...(c ? { "X-CSRF-Token": decodeURIComponent(c.split("=").slice(1).join("=")) } : {}),
        },
        body: b ? JSON.stringify(b) : undefined,
      });
      return { s: r.status, t: (await r.text()).slice(0, 300) };
    },
    [m, u, b],
  );
