import * as f from "./fin.mjs";
const { C, S, see, at, btn, pass, fill, PW, CON, IDN } = f;
const a = await f.user("Falex");
const A = "Upgrade";
await C(
  "UPG-01",
  A,
  "Set up v0.2.0",
  "x",
  "x",
  async () => {
    await a.goto(CON);
    await at(a, /setup/);
    await pass(a, "Setup token").fill(process.env.SETUP);
    await fill(a, { "Tenant name": "acme", "Display name": "Acme Inc" });
    await btn(a, "Create tenant").click();
    await at(a, /setup\/admin/);
    await fill(a, { Email: "alex@acme.test" });
    await pass(a, "Password").fill(PW.alex);
    await pass(a, "Confirm password").fill(PW.alex);
    await btn(a, "Complete setup").click();
    await a.waitForURL((u) => !/setup/.test(u.pathname), { timeout: 20000 });
    return a.url();
  },
  a,
);
await C(
  "UPG-02",
  A,
  "Sign in on v0.2.0",
  "x",
  "x",
  async () => {
    await a.goto(CON);
    await a.waitForTimeout(1500);
    if (await btn(a, "Sign in").count()) await btn(a, "Sign in").first().click();
    await at(a, /identity.*login/);
    await a.waitForTimeout(800);
    await a.getByRole("textbox", { name: /Email/ }).fill("alex@acme.test");
    await pass(a, "Password").fill(PW.alex);
    await btn(a, "Sign in").click();
    await at(a, /register\/profile/);
    await f.profile(a, "Alex", "Rivera");
    await a.waitForTimeout(4000);
    await a.goto(CON);
    return see(a, /Alex Rivera/, 20000);
  },
  a,
);
let sec;
await C(
  "UPG-03",
  A,
  "Authenticator on v0.2.0",
  "x",
  "x",
  async () => {
    await a.goto(IDN + "/account/mfa/totp");
    await btn(a, "Begin setup").click();
    await a.waitForTimeout(900);
    sec = (await a.locator("main").innerText()).match(/\b[A-Z2-7]{32}\b/)[0];
    await btn(a, /scanned the code/).click();
    await f.pin(a, await f.code(sec));
    await btn(a, /^(Verify|Confirm|Enable|Activate)/)
      .first()
      .click();
    S.alexSecret = sec;
    return see(a, /backup codes|Active/i);
  },
  a,
);
await a.keep();
await f.done();
