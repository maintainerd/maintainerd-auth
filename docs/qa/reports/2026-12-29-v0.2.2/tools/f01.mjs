import * as f from "./fin.mjs";
const { C, S, see, at, is, ok, open, btn, pass, fill, login, PW, CON, IDN } = f;
const a = await f.user("Falex");
const A = "Setup";
const tok = () => pass(a, "Setup token");
await C(
  "SET-01",
  A,
  "A new installation opens the setup",
  "Open the console of an empty installation",
  "The setup page opens, no sign-in is possible yet",
  async () => {
    await a.goto(CON);
    await at(a, /setup/);
    return see(a, /Create|Set up/i);
  },
  a,
);
await C(
  "SET-02",
  A,
  "Setup with nothing filled in",
  "Press Create tenant on the empty form",
  "Every missing field is named; nothing is saved",
  async () => {
    await a.goto(CON + "/setup/tenant");
    await btn(a, "Create tenant").click();
    const t = await see(a, /required/i);
    is(f.sql("select count(*) from tenants where not is_system"), "0");
    return t;
  },
  a,
);
await C(
  "SET-03",
  A,
  "Setup with a wrong setup token",
  "Fill in the form with a wrong setup token",
  "Refused; nothing is created",
  async () => {
    await tok().fill("not-the-token");
    await fill(a, { "Tenant name": "acme", "Display name": "Acme Inc" });
    await btn(a, "Create tenant").click();
    return see(a, /not the setup token/i);
  },
  a,
);
await C(
  "SET-04",
  A,
  "Setup with a bad company name",
  "Use capitals, a space and an exclamation mark in the name",
  "The field says which characters are allowed",
  async () => {
    await tok().fill(process.env.SETUP);
    await fill(a, { "Tenant name": "Acme Corp!" });
    await btn(a, "Create tenant").click();
    return see(a, /lowercase|letters|only contain/i);
  },
  a,
);
await C(
  "SET-05",
  A,
  "Create the company",
  "Fill in the right token, a name and a display name",
  "The company is created and the step for the administrator opens",
  async () => {
    await fill(a, { "Tenant name": "acme" });
    await btn(a, "Create tenant").click();
    return at(a, /setup\/admin/);
  },
  a,
);
await C(
  "SET-06",
  A,
  "Leave the setup halfway and come back",
  "Open the console again before the administrator exists",
  "The setup goes on at the administrator step",
  async () => {
    await a.goto(CON);
    return at(a, /setup\/admin/);
  },
  a,
);
await C(
  "SET-07",
  A,
  "Administrator with a weak password",
  'Use "password" and another confirmation',
  "Both fields say what is wrong; no account is created",
  async () => {
    await tok().fill(process.env.SETUP);
    await fill(a, { Email: "alex@acme.test" });
    await pass(a, "Password").fill("password");
    await pass(a, "Confirm password").fill("passwor");
    await btn(a, "Complete setup").click();
    const t = await see(a, /match|at least|characters/i);
    is(f.sql("select count(*) from users where email='alex@acme.test'"), "0");
    return t;
  },
  a,
);
await C(
  "SET-08",
  A,
  "Create the administrator",
  "Fill in a strong password twice",
  "The setup is complete and the console asks to sign in",
  async () => {
    await pass(a, "Password").fill(PW.alex);
    await pass(a, "Confirm password").fill(PW.alex);
    await btn(a, "Complete setup").click();
    await a.waitForURL((u) => !/setup/.test(u.pathname), { timeout: 20000 });
    return see(a, /Sign in/);
  },
  a,
);
await C(
  "SET-09",
  A,
  "The setup is closed afterwards",
  "Open both setup pages again",
  "Neither opens; the sign-in shows",
  async () => {
    for (const s of ["admin", "tenant"]) {
      await a.goto(CON + "/setup/" + s);
      await a.waitForURL((u) => !/setup/.test(u.pathname));
    }
    return "Both lead to " + a.url().replace(/\?.*/, "");
  },
  a,
);
const L = "Sign in";
const toLogin = async (p) => {
  await p.goto(CON);
  await btn(p, "Sign in").click();
  await at(p, /identity.*login/);
  await p.waitForTimeout(500);
};
await C(
  "LOG-01",
  L,
  "Sign in with nothing filled in",
  "Press Sign in on the empty form",
  "Both fields ask for a value; no request is sent",
  async () => {
    await toLogin(a);
    await btn(a, "Sign in").click();
    return see(a, /required|Enter your/i);
  },
  a,
);
let m1, m2;
await C(
  "LOG-02",
  L,
  "Sign in with an unknown account",
  "Use an address that has no account",
  "Refused with a general message",
  async () => {
    await a.getByRole("textbox", { name: /Email/ }).fill("nobody@acme.test");
    await pass(a, "Password").fill("Whatever-123!");
    await btn(a, "Sign in").click();
    return (m1 = await see(a, /incorrect|invalid|wrong/i));
  },
  a,
);
await C(
  "LOG-03",
  L,
  "Sign in with a wrong password",
  "Use the address of the administrator with a wrong password",
  "The same message as for an unknown account, so nobody learns which addresses exist",
  async () => {
    await a.reload();
    await a.getByRole("textbox", { name: /Email/ }).fill("alex@acme.test");
    await pass(a, "Password").fill("Whatever-123!");
    await btn(a, "Sign in").click();
    m2 = await see(a, /incorrect|invalid|wrong/i);
    is(m2, m1);
    return m2;
  },
  a,
);
await C(
  "LOG-04",
  L,
  "First sign-in asks for a profile",
  "Sign in with the right password",
  "The profile step opens",
  async () => {
    await pass(a, "Password").fill(PW.alex);
    await btn(a, "Sign in").click();
    return at(a, /register\/profile/);
  },
  a,
);
await C(
  "LOG-05",
  L,
  "Profile step with nothing filled in",
  "Press Create Profile on the empty form",
  "The missing names are named",
  async () => {
    await btn(a, /Create Profile/).click();
    return see(a, /required/i);
  },
  a,
);
await C(
  "LOG-06",
  L,
  "Complete the profile and reach the console",
  "Fill in first name, last name and gender",
  "The dashboard opens with the name of the person",
  async () => {
    await f.profile(a, "Alex", "Rivera");
    await at(a, /console.*dashboard/, 20000);
    return see(a, /Alex Rivera/);
  },
  a,
);
await C(
  "LOG-07",
  L,
  "Stay signed in after a reload",
  "Reload the dashboard and open another page by its address",
  "Both open without a new sign-in",
  async () => {
    await a.reload();
    await see(a, /Alex Rivera/);
    await open(a, "/roles");
    return see(a, /User Management|Roles/);
  },
  a,
);
await C(
  "LOG-08",
  L,
  "Silent renewal",
  "Remove the session of the console, keep the one of the login app, open a page",
  "The person is signed in again without a question",
  async () => {
    await a.context().clearCookies({ domain: "console.auth.maintainerd.local" });
    await a.goto(CON + "/roles");
    return see(a, /Alex Rivera/, 20000);
  },
  a,
);
const M = "Two-factor authentication";
const mailForm = async () => {
  await open(a, "/messaging/email/configure");
  await fill(a, { Host: "127.0.0.1", "From Address": "no-reply@acme.test", "From Name": "Acme" });
  await a.getByLabel(/^Port/).fill("4025");
  await a.pick(a.getByRole("combobox", { name: /Encryption/ }), /None/i);
  await btn(a, "Save Changes").click();
};
await C(
  "MFA-01",
  M,
  "A sensitive change asks for a second factor",
  "Save the email settings before any second factor is set up",
  "The dialog says that a second factor is needed and links to its setup; nothing is saved",
  async () => {
    await mailForm();
    await f.dlg(a).waitFor();
    const t = await f.dlg(a).innerText();
    ok(/second factor/i.test(t), t);
    await btn(f.dlg(a), "Cancel").click();
    return t;
  },
  a,
);
let sec;
await C(
  "MFA-02",
  M,
  "Set up an authenticator app: wrong code",
  "Start the setup and type a wrong code",
  "Refused; the app is not active",
  async () => {
    await a.goto(IDN + "/account/mfa/totp");
    await btn(a, "Begin setup").click();
    await a.waitForTimeout(900);
    sec = (await a.locator("main").innerText()).match(/\b[A-Z2-7]{32}\b/)[0];
    await btn(a, /scanned the code/).click();
    await f.pin(a, "000000");
    await btn(a, /^(Verify|Confirm|Enable|Activate)/)
      .first()
      .click();
    return see(a, /invalid|incorrect|wrong/i);
  },
  a,
);
await C(
  "MFA-03",
  M,
  "Set up an authenticator app: right code",
  "Type the code that the app shows",
  "The authenticator app is active and backup codes are offered",
  async () => {
    await f.pin(a, await f.code(sec));
    await btn(a, /^(Verify|Confirm|Enable|Activate)/)
      .first()
      .click();
    const t = await see(a, /Save your backup codes/);
    S.alexSecret = sec;
    await btn(a, "Reveal codes").click();
    await a.waitForTimeout(700);
    const dt = await f.dlg(a).innerText();
    S.alexCodes = dt.split(/\s+/).filter((x) => /^[a-z0-9]{5}-[a-z0-9]{5}$/.test(x));
    if (S.alexCodes.length !== 10)
      throw new Error(S.alexCodes.length + " codes in: " + dt.replace(/[A-Za-z0-9]/g, "x").replace(/\s+/g, " "));
    await btn(a, "Done").click();
    await see(a, /Active/);
    return t + " (10 codes); the app shows as active";
  },
  a,
);
await C(
  "MFA-04",
  M,
  "The sensitive change goes through with the code",
  "Save the email settings again and confirm with a code",
  "The settings are saved",
  async () => {
    await mailForm();
    ok(await f.su(a), "no question for the second factor");
    return see(a, /saved|updated/i);
  },
  a,
);
await a.keep();
await f.done();
