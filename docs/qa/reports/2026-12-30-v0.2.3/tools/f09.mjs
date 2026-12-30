// What is new in v0.2.3
import * as f from "./fin.mjs";
import { execSync } from "node:child_process";
import { readdirSync, readFileSync, statSync } from "node:fs";
const { C, S, see, not, at, is, ok, open, btn, pass, fill, dlg, su, sql, PW, CON, IDN } = f;
const a = await f.admin();
const W = (p, ms) => p.waitForTimeout(ms);
const sh = (c) =>
  execSync(c, { shell: "/bin/bash", stdio: ["ignore", "pipe", "ignore"] })
    .toString()
    .trim();
const UA = {
  mac: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Safari/605.1.15",
  mac2: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.2 Safari/605.1.15",
  phone: "Mozilla/5.0 (Linux; Android 16; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36",
};
const noah = "noah.new@acme.test";
const enter = async (ua, id = noah, pw = S.noah ?? PW.noah) => {
  const p = await f.user("Fnd", { fresh: true, userAgent: ua });
  await f.login(p, id, pw);
  await p.waitForURL(/account\//, { timeout: 15000 });
  await W(p, 700);
  await p.context().close();
};
const mails = async (to, t) => {
  await new Promise((r) => setTimeout(r, 1800));
  return readdirSync(f.MAIL)
    .map((n) => f.MAIL + "/" + n)
    .filter((n) => statSync(n).mtimeMs >= t)
    .map((n) => readFileSync(n, "utf8"))
    .filter((m) => m.includes(to))
    .map((m) =>
      JSON.parse(m)
        .raw.replace(/=\r?\n/g, "")
        .replace(/=3D/g, "="),
    );
};
let A = "A sign-in from a new device";
await C(
  "NDV-01",
  A,
  "Tell the person about a new device",
  "Noah signs in with Safari on a Mac, then with Chrome on Android",
  "An email names the new browser, the system and the address, and says what to do if it was not you",
  async () => {
    await enter(UA.mac);
    const t = Date.now();
    await enter(UA.phone);
    const m = await mails(noah, t);
    is(m.length, 1, "emails");
    ok(/Chrome on Android/.test(m[0]), m[0].slice(-600));
    ok(/change your password/.test(m[0]), "no advice");
    return (m[0].match(/Somebody signed in[^<]*/) || [""])[0].replace(/\s+/g, " ").slice(0, 170);
  },
);
await C(
  "NDV-02",
  A,
  "No email for a device that is known",
  "Sign in again with both, and with the next version of Safari",
  "No email",
  async () => {
    const t = Date.now();
    await enter(UA.phone);
    await enter(UA.mac);
    await enter(UA.mac2);
    is((await mails(noah, t)).length, 0, "emails");
    return "Three sign-ins, no email";
  },
);
await C(
  "NDV-03",
  A,
  "The first sign-in of an account",
  "A person who never signed in before does it for the first time",
  "No email: there is nothing to compare it with; the sign-in log has the new device",
  async () => {
    const id = sql("select user_id from users where username='maya'");
    sh(`redis-cli -p 6399 --scan --pattern 'threat:devices:*:${id}' | xargs -r redis-cli -p 6399 del`);
    const n = +sql("select count(*) from auth_events where event_type='authn_new_device'");
    const t = Date.now();
    await enter(UA.mac, "maya@acme.test", S.maya ?? PW.maya);
    is((await mails("maya@acme.test", t)).length, 0, "emails");
    is(+sql("select count(*) from auth_events where event_type='authn_new_device'"), n + 1);
    return 'No email; one more "Sign-in from a new device" in the log';
  },
);
await C(
  "NDV-04",
  A,
  "Switched off",
  'Turn "New Device Notification" off and sign in from another browser',
  "No email and no entry in the log",
  async () => {
    await open(a, "/security/threat/configure");
    await W(a, 900);
    const s = a.getByRole("switch", { name: /New Device Notification/ });
    ok(await see(a, /Email people when somebody signs in to their account from a new device/), "the text");
    await s.click();
    await btn(a, /Save|Update/)
      .last()
      .click();
    await su(a);
    await see(a, /updated|saved/i);
    const n = sql("select count(*) from auth_events where event_type='authn_new_device'");
    const t = Date.now();
    await enter("Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0");
    is((await mails(noah, t)).length, 0, "emails");
    is(sql("select count(*) from auth_events where event_type='authn_new_device'"), n);
    await open(a, "/security/threat/configure");
    await W(a, 900);
    await a.getByRole("switch", { name: /New Device Notification/ }).click();
    await btn(a, /Save|Update/)
      .last()
      .click();
    await su(a);
    await see(a, /updated|saved/i);
    return "Nothing sent, nothing written";
  },
  a,
);
A = "Sizes";
const px = (p, sel) =>
  p.evaluate(
    (s) =>
      [...document.querySelectorAll(s)]
        .filter((e) => e.getClientRects().length)
        .map((e) => Math.round(parseFloat(getComputedStyle(e).fontSize) * 10) / 10),
    sel,
  );
const U = "/users/" + sql("select user_uuid from users where username='maya'"),
  CL = "/clients/" + S.spaUuid;
await C(
  "SIZ-01",
  A,
  "Tabs have one text size",
  "Pages with 2, 4, 8, 9 and 10 tabs, on windows of 1857, 1440, 1280 and 390 pixels",
  "The same text size everywhere; from 1280 pixels on every tab is in view",
  async () => {
    const s = new Set();
    const wide = [];
    for (const w of [1857, 1440, 1280, 390]) {
      await a.setViewportSize({ width: w, height: 900 });
      for (const r of ["/clients", "/events", "/security", U, CL]) {
        await open(a, r);
        await W(a, 900);
        for (const v of await px(a, "[role=tab]")) s.add(v);
        const l = await a.evaluate(() => {
          const e = document.querySelector("[role=tablist]");
          return e.scrollWidth - e.clientWidth;
        });
        if (w >= 1280) ok(l <= 1, `${r} at ${w}: ${l}px do not fit`);
      }
    }
    await a.setViewportSize({ width: 1440, height: 900 });
    is(s.size, 1, "sizes " + [...s]);
    return [...s] + " px on every page";
  },
  a,
);
await C(
  "SIZ-02",
  A,
  "Titles have one text size",
  "Lists, forms, the pages of a user, an application, a role, a webhook and the dashboard",
  "The same size",
  async () => {
    const s = {};
    for (const r of [
      "/dashboard",
      "/users",
      "/users/create",
      "/clients/create",
      U,
      CL,
      "/roles/" + sql("select role_uuid from roles where name='editor'"),
      "/webhooks/" + sql("select webhook_endpoint_uuid from webhook_endpoints limit 1"),
      "/security",
      "/tenants/create",
    ]) {
      await open(a, r);
      await W(a, 900);
      for (const v of await a.evaluate(() =>
        [...document.querySelectorAll("main h1")].map((e) => {
          let x = e;
          while (x.children.length === 1 && !x.childNodes[0].data) x = x.children[0];
          return Math.round(parseFloat(getComputedStyle(x).fontSize) * 10) / 10;
        }),
      ))
        (s[v] ??= []).push(r);
    }
    is(Object.keys(s).length, 1, JSON.stringify(s));
    return Object.keys(s)[0] + " px on 10 pages";
  },
  a,
);
await C(
  "SIZ-03",
  A,
  "Nothing is cut that has room",
  "Every list, on a window of 1857 and 1440 pixels",
  "Names are complete, and so is the hint in the search box",
  async () => {
    const bad = [];
    let n = 0;
    for (const w of [1857, 1440]) {
      await a.setViewportSize({ width: w, height: 900 });
      for (const r of [
        "/users",
        "/roles",
        "/services",
        "/apis",
        "/providers/identity",
        "/clients",
        "/events",
        "/events?tab=types",
        "/policies",
        "/registration-flows",
        "/tenants",
        "/invites",
        "/monitoring",
        "/monitoring?tab=audit",
        "/security?tab=ip-restrictions",
        "/branding?tab=email-templates",
        "/workload-identity",
      ]) {
        await open(a, r);
        await W(a, 900);
        const x = await a.evaluate(() => {
          const o = [];
          for (const e of document.querySelectorAll("main td .font-medium"))
            if (e.scrollWidth > e.clientWidth + 1 && getComputedStyle(e).overflow !== "visible")
              o.push("name: " + e.innerText.slice(0, 50));
          for (const i of document.querySelectorAll("main input[placeholder]")) {
            const c = document.createElement("canvas").getContext("2d"),
              s = getComputedStyle(i);
            c.font = `${s.fontWeight} ${s.fontSize} ${s.fontFamily}`;
            if (c.measureText(i.placeholder).width > i.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight) + 1)
              o.push("hint: " + i.placeholder);
          }
          return o;
        });
        n++;
        for (const y of x) if (!/onerror|x{20}|OR 1=/.test(y)) bad.push(w + r + " " + y);
      }
    }
    await a.setViewportSize({ width: 1440, height: 900 });
    is(bad, []);
    return n + " lists looked at";
  },
  a,
);
await C(
  "SIZ-04",
  A,
  "An iPhone does not zoom in on a field",
  "Sign-in, sign-up and forms of the console on a touch screen",
  "Every field has text of at least 16 pixels",
  async () => {
    const tab = async (st) =>
      (
        await f.b.newContext({
          viewport: { width: 390, height: 844 },
          hasTouch: true,
          isMobile: true,
          ignoreHTTPSErrors: true,
          locale: "en-US",
          ...(st ? { storageState: await a.context().storageState() } : {}),
        })
      ).newPage();
    const inside = await tab(true),
      outside = await tab(false);
    const small = [],
      per = {};
    let n = 0;
    for (const r of [
      IDN + "/login",
      IDN + "/register",
      IDN + "/forgot-password",
      CON + "/users/create",
      CON + "/users",
      CON + "/clients/create",
      CON + "/branding/templates/create",
      CON + "/providers/identity/create",
      CON + U + "/edit",
      CON + "/security/password/configure",
      IDN + "/account/security/password",
    ]) {
      const p = /login|register|forgot/.test(r) ? outside : inside;
      await p.goto(r);
      await W(p, 1800);
      for (const [v, l] of await p.evaluate(() =>
        [
          ...document.querySelectorAll(
            "input:not([type=checkbox]):not([type=radio]):not([type=file]):not([type=hidden]):not([type=color]),textarea,[data-slot=select-trigger]",
          ),
        ]
          .filter((e) => e.getClientRects().length && !e.closest("[aria-hidden=true]"))
          .map((e) => [parseFloat(getComputedStyle(e).fontSize), e.getAttribute("aria-label") || e.name || e.id]),
      )) {
        n++;
        per[r.replace(/^https:..[^/]+/, "")] = (per[r.replace(/^https:..[^/]+/, "")] || 0) + 1;
        if (v < 16) small.push(r + " " + l + " " + v);
      }
    }
    await inside.context().close();
    await outside.context().close();
    is(small, []);
    ok(n > 25 && per["/login"], "only " + JSON.stringify(per));
    return n + " fields, none below 16 px";
  },
);
await C(
  "SIZ-05",
  A,
  "A row with a long button",
  "The page of a user on windows from 1000 to 1100 pixels",
  '"Password" stays one word; the button goes to its own line when there is no room',
  async () => {
    for (const w of [1000, 1030, 1060, 1100]) {
      await a.setViewportSize({ width: w, height: 900 });
      await open(a, U);
      await W(a, 900);
      const h = await a.evaluate(
        () => [...document.querySelectorAll("main li p")].find((e) => e.innerText === "Password").getBoundingClientRect().height,
      );
      ok(h < 30, `at ${w}: ${h}px high`);
    }
    await a.setViewportSize({ width: 1440, height: 900 });
    return "One line at 1000, 1030, 1060 and 1100 pixels";
  },
  a,
);
await C(
  "SIZ-06",
  A,
  "Names on a phone",
  "Applications, sign-in providers and policies on a phone",
  "A long name takes a second line; it is not cut",
  async () => {
    await a.setViewportSize({ width: 390, height: 844 });
    const bad = [];
    for (const r of ["/clients", "/providers/identity", "/policies", "/registration-flows", "/roles"]) {
      await open(a, r);
      await W(a, 900);
      bad.push(
        ...(await a.evaluate(() =>
          [...document.querySelectorAll("main td .truncate")]
            .filter((e) => e.scrollWidth > e.clientWidth + 1)
            .map((e) => e.innerText.slice(0, 50)),
        )),
      );
      is(await a.evaluate(() => document.documentElement.scrollWidth), 390, r);
    }
    await a.setViewportSize({ width: 1440, height: 900 });
    is(bad, []);
    return "Five lists, nothing cut";
  },
  a,
);
A = "The encryption key";
await a.keep();
const KEY = "export APP_ENCRYPTION_KEY=";
const ready = () => {
  for (let i = 0; i < 60; i++) {
    try {
      if (/"ready"/.test(sh("curl -s --noproxy '*' http://127.0.0.1:8082/ready"))) return;
    } catch {}
    sh("sleep 0.5");
  }
  throw new Error("the server did not start");
};
const old = sh("cat keys/enc.key"),
  next = [...Array(32)].map(() => "abcdefghijklmnopqrstuvwxyz0123456789"[(Math.random() * 36) | 0]).join("");
const start = (cur, prev) => {
  sh("bash stopit.sh");
  sh(
    `sed "s|^\\(.*exec .*\\)|${KEY}'${cur}' APP_ENCRYPTION_KEYS_PREVIOUS='${prev}'\\n\\1|" run-final.sh > run-key.sh; setsid nohup bash run-key.sh > server.log 2>&1 < /dev/null & sleep 1`,
  );
  ready();
};
const run = (cur, prev) => {
  sh(`sed "s|^.*exec .*|${KEY}'${cur}' APP_ENCRYPTION_KEYS_PREVIOUS='${prev}'\\nexec /tmp/film/auth reencrypt|" run-final.sh > run-re.sh`);
  try {
    return sh("bash run-re.sh 2>&1");
  } catch (e) {
    return e.stdout.toString() + "\nEXIT " + e.status;
  }
};
const under = () =>
  sql(
    "select string_agg(distinct split_part(v,':',2),',') from (select secret v from user_mfa_totp_secrets union all select secret_encrypted from clients where secret_encrypted<>'' union all select secret_encrypted from webhook_endpoints union all select provider_client_secret_encrypted from identity_providers where provider_client_secret_encrypted<>'' union all select password_encrypted from email_config where password_encrypted<>'') x",
  );
const kids = () => sql("select count(*) from signing_keys where length(private_key_encrypted)>0");
await C(
  "ENC-01",
  A,
  "Replace the encryption key",
  'Set a new key and the old one as "previous", restart, run "auth reencrypt", remove the old key, restart',
  "Every secret and signing key is under the new key; signing in with the authenticator app works without the old key",
  async () => {
    const before = under();
    start(next, old);
    const out = run(next, old);
    const m = out.match(/"msg":"reencrypt: done"[^}]*/)?.[0];
    ok(m && /"failed":0/.test(m), out.slice(-500));
    const after = under();
    ok(!after.includes(",") && after !== before.split(",")[0], before + " -> " + after);
    start(next, "");
    const p = await f.signIn("Fkey", "alex@acme.test", PW.alex, S.alexSecret);
    await open(p, "/users");
    await see(p, /maya/);
    await p.context().close();
    return m.replace(/"/g, "") + "; signed in with the authenticator app; " + kids() + " signing keys";
  },
);
await C(
  "ENC-02",
  A,
  "Run it again, and with a key that is missing",
  'Run "auth reencrypt" a second time; then once with a key that opens nothing',
  "The second time there is nothing to do; without the right key it changes nothing, names the rows and ends with an error",
  async () => {
    const x = run(next, "");
    ok(/"sealed":0,"failed":0/.test(x), x.slice(-300));
    const b = under();
    const y = run("0123456789abcdef0123456789abcdeZ", "");
    ok(/EXIT 1/.test(y) && /cannot be read with any configured key/.test(y), y.slice(-400));
    is(under(), b);
    return (y.match(/\d+ values cannot be read[^"]*/) || [""])[0].slice(0, 150);
  },
);
start(next, old);
run(old, next);
sh("bash stopit.sh; setsid nohup bash run-final.sh > server.log 2>&1 < /dev/null & sleep 1");
ready();
sh("rm -f run-key.sh run-re.sh");
await f.done();
