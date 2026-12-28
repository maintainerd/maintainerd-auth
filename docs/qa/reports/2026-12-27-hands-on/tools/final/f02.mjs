import * as f from "./fin.mjs";
const { C, S, see, not, at, is, ok, open, btn, pass, fill, login, menu, action, dlg, su, sql, PW, CON, IDN } = f;
const a = await f.user("Falex");
let A = "Email delivery";
await C(
  "EML-01",
  A,
  "Bad mail server settings",
  "Port 99999 and a sender that is no address",
  "Both fields say what is wrong; nothing is saved",
  async () => {
    await open(a, "/messaging/email/configure");
    await a.getByLabel(/^Port/).fill("99999");
    await fill(a, { "From Address": "nope" });
    await btn(a, "Save Changes").click();
    const t = await see(a, /valid email/i);
    await see(a, /65535|port/i);
    return t;
  },
  a,
);
A = "Roles";
const role = async (n, d) => {
  await open(a, "/roles/create");
  if (n !== null) {
    await fill(a, { Name: n });
    await fill(a, { Description: d });
  }
  await btn(a, "Create Role").click();
  await su(a);
};
await C(
  "ROL-01",
  A,
  "Role with nothing filled in",
  "Press Create Role on the empty form",
  "The name is asked for",
  async () => {
    await open(a, "/roles/create");
    await btn(a, "Create Role").click();
    return see(a, /required/i);
  },
  a,
);
await C(
  "ROL-02",
  A,
  "Create a role",
  'Name "editor" with a description',
  "The role is saved and listed",
  async () => {
    await role("editor", "Can edit content");
    const t = await see(a, /created successfully/i);
    await open(a, "/roles");
    await see(a, /editor/);
    return t;
  },
  a,
);
await C(
  "ROL-03",
  A,
  "The same name again",
  'Create another role "editor"',
  "Refused, with the message on the name field",
  async () => {
    await role("editor", "again");
    const t = await see(a, /already exists/i);
    is(sql("select count(*) from roles where name='editor'"), "1");
    return t;
  },
  a,
);
await C(
  "ROL-04",
  A,
  "Edit a role",
  "Change the description",
  "The new text is shown",
  async () => {
    await open(a, "/roles");
    await menu(a, "editor", /Edit/);
    await a.waitForTimeout(700);
    await fill(a, { Description: "Edits every page" });
    await btn(a, "Update Role").click();
    await su(a);
    await see(a, /updated/i);
    return see(a, /Edits every page/);
  },
  a,
);
A = "Users";
const mk = async (u, e, p) => {
  await open(a, "/users/create");
  if (u !== null) {
    await fill(a, { Username: u, Email: e });
    await pass(a, "Password").fill(p);
  }
  await btn(a, "Create User").click();
  await su(a);
};
await C(
  "USR-01",
  A,
  "User with nothing filled in",
  "Press Create User on the empty form",
  "Each missing field is named",
  async () => {
    await open(a, "/users/create");
    await btn(a, "Create User").click();
    return see(a, /fields? needs? attention|required/i);
  },
  a,
);
await C(
  "USR-02",
  A,
  "User with a weak password",
  'Password "short"',
  "Refused by the password rules",
  async () => {
    await open(a, "/users/create");
    await fill(a, { Username: "maya", Email: "maya@acme.test" });
    await pass(a, "Password").fill("short");
    await btn(a, "Create User").click();
    const t = await see(a, /at least \d+/i);
    is(sql("select count(*) from users where username='maya'"), "0");
    return t;
  },
  a,
);
await C(
  "USR-03",
  A,
  "Create users",
  "Three users with a valid address and password",
  "All are saved and listed",
  async () => {
    for (const [u, p] of [
      ["maya", PW.maya],
      ["noah", PW.noah],
      ["omar", "Summer-Leaf-99!"],
    ]) {
      await mk(u, u + "@acme.test", p);
      await see(a, /created successfully/i);
    }
    await open(a, "/users");
    for (const u of ["maya", "noah", "omar"]) await see(a, new RegExp(u));
    return "maya, noah and omar are listed";
  },
  a,
);
await C(
  "USR-04",
  A,
  "A user name or address that is taken",
  "Use the name of maya, then her address",
  "Refused on the field; no second account",
  async () => {
    await mk("maya", "other@acme.test", PW.maya);
    const t = await see(a, /already (exists|taken|in use)|taken/i);
    await mk("maya2", "maya@acme.test", PW.maya);
    await see(a, /already (exists|taken|in use)|taken/i);
    is(sql("select count(*) from users where username like 'maya%'"), "1");
    return t;
  },
  a,
);
await C(
  "USR-05",
  A,
  "Give a user a role and take it away",
  'Assign "editor" to maya, then remove it',
  "The role is listed, then gone",
  async () => {
    await open(a, "/users");
    await a.getByRole("row").filter({ hasText: "maya" }).getByText("maya", { exact: true }).first().click();
    await at(a, /users\/[0-9a-f-]{36}/);
    await a.getByRole("tab", { name: "Roles", exact: true }).click();
    await btn(a, "Assign Role").click();
    await dlg(a).getByText("editor").first().click();
    await btn(dlg(a), /^(Assign|Add|Save)/).click();
    await su(a);
    await see(a, /assigned/i);
    is(
      sql(
        "select count(*) from user_roles ur join roles r using(role_id) join users u using(user_id) where u.username='maya' and r.name='editor'",
      ),
      "1",
    );
    await a.waitForTimeout(500);
    await a
      .locator("main")
      .last()
      .getByText("editor", { exact: true })
      .locator("xpath=ancestor::*[.//button][1]")
      .getByRole("button", { name: /menu/i })
      .click();
    await a.getByRole("menuitem", { name: /Remove|Unassign/ }).click();
    await a.waitForTimeout(400);
    await btn(dlg(a), /Remove|Confirm|Unassign/).click();
    await su(a);
    const t = await see(a, /removed/i);
    is(
      sql(
        "select count(*) from user_roles ur join roles r using(role_id) join users u using(user_id) where u.username='maya' and r.name='editor'",
      ),
      "0",
    );
    return t;
  },
  a,
);
const maya = async () => {
  await open(a, "/users");
  await a.getByRole("row").filter({ hasText: "maya" }).getByText("maya", { exact: true }).first().click();
  await a.waitForTimeout(700);
};
const tries = async (id, pw) => {
  const p = await f.user("T" + Date.now(), { fresh: true });
  await login(p, id, pw);
  await p.waitForTimeout(1800);
  const t = (await p.locator("body").innerText()).replace(/\s+/g, " ");
  const u = p.url();
  await p.context().close();
  return { t, u };
};
await C(
  "USR-06",
  A,
  "Switch an account off and on",
  "Deactivate maya, let her sign in, activate her",
  'Off: "Account is not active". On again afterwards',
  async () => {
    await maya();
    await action(a, "Deactivate User");
    await btn(dlg(a), /Deactivate|Confirm/).click();
    await su(a);
    await see(a, /deactivated|updated|success/i);
    const r = await tries("maya@acme.test", PW.maya);
    ok(/not active/i.test(r.t), r.t);
    await a.waitForTimeout(500);
    await action(a, "Activate User");
    await btn(dlg(a), /Activate|Confirm/).click();
    await su(a);
    await a.waitForTimeout(900);
    is(sql("select status from users where username='maya'"), "active");
    return "Account is not active; active again";
  },
  a,
);
await C(
  "USR-07",
  A,
  "Suspend an account",
  "Suspend maya, let her sign in, activate her",
  "She cannot sign in while suspended",
  async () => {
    await maya();
    await action(a, "Suspend User");
    await btn(dlg(a), /Suspend|Confirm/).click();
    await su(a);
    await a.waitForTimeout(900);
    const r = await tries("maya@acme.test", PW.maya);
    ok(/not active|suspended/i.test(r.t), r.t);
    await action(a, "Activate User");
    await btn(dlg(a), /Activate|Confirm/).click();
    await su(a);
    await a.waitForTimeout(900);
    is(sql("select status from users where username='maya'"), "active");
    return "Refused while suspended";
  },
  a,
);
await C(
  "USR-08",
  A,
  "Mark an address as verified",
  "Use the action on maya",
  "Her address shows as verified",
  async () => {
    await maya();
    await action(a, "Mark Email as Verified");
    await btn(dlg(a), /Verif|Confirm/).click();
    await su(a);
    await a.waitForTimeout(900);
    is(sql("select is_email_verified from users where username='maya'"), "t");
    return "Verified";
  },
  a,
);
A = "Sign in";
const n = await f.user("Fnoah", { fresh: true });
let t0 = Date.now(),
  code;
await C(
  "LOG-09",
  A,
  "First sign-in of an account made by an administrator",
  "Sign in as noah; ask for the code",
  "The person has to confirm the address first; a code arrives by email",
  async () => {
    t0 = Date.now();
    await login(n, "noah", PW.noah, CON);
    await n.getByRole("textbox", { name: /Email/ }).last().waitFor();
    await see(n, /Verify|verification/i);
    await n.getByRole("textbox", { name: /Email/ }).fill("noah@acme.test");
    await btn(n, "Send code").click();
    code = (await f.otpFrom("noah@acme.test", t0)).code;
    ok(code, "no code in the mail");
    return "Code received by email";
  },
  n,
);
await C(
  "LOG-10",
  A,
  "Confirm the address: wrong code, then the right one",
  "Type 000000, then the code from the email",
  "The wrong code is refused, the right one accepted",
  async () => {
    await n.getByLabel(/Verification code/).fill("000000");
    await btn(n, "Verify email").click();
    const t = await see(n, /invalid|incorrect|wrong|expired/i);
    await n.getByLabel(/Verification code/).fill(code);
    await btn(n, "Verify email").click();
    await see(n, /verified/i);
    return t;
  },
  n,
);
await C(
  "LOG-11",
  A,
  "Choose an own password",
  "Sign in with the password from the administrator; try different, weak and the same password first",
  "Each bad choice is refused with a reason; a new one is accepted",
  async () => {
    await login(n, "noah", PW.noah, CON);
    const N = pass(n, "New password"),
      c = pass(n, "Confirm password"),
      g = btn(n, "Set new password");
    await N.waitFor();
    await N.fill("abc");
    await c.fill("abd");
    await g.click();
    await see(n, /match|at least/i);
    await N.fill(PW.noah);
    await c.fill(PW.noah);
    await g.click();
    const t = await see(n, /different|same|recent|reuse|used/i);
    await N.fill("Autumn-Moon-77!");
    await c.fill("Autumn-Moon-77!");
    await g.click();
    await f.profile(n, "Noah", "Lee");
    return t;
  },
  n,
);
await C(
  "PRM-01",
  "Permissions",
  "A person without rights in the console",
  "Open the users page as noah, who has no role with rights",
  '"You don\'t have access"; no data is shown',
  async () => {
    await n.waitForTimeout(3500);
    await n.goto(CON + "/users");
    const t = await see(n, /don't have access/i, 15000);
    await not(n, /maya@acme/);
    return t;
  },
  n,
);
await n.keep();
A = "Forgotten password";
const g = await f.user("Ffp", { fresh: true });
let link;
await C(
  "FPW-01",
  A,
  "Ask for a link",
  "Press Forgot password, first without an address, then with one",
  "The address is asked for; then a link arrives by email",
  async () => {
    await g.goto(IDN + "/forgot-password");
    await btn(g, /Send|Reset/)
      .first()
      .click();
    await see(g, /required|Enter/i);
    t0 = Date.now();
    await g.getByRole("textbox", { name: /Email/ }).fill("noah@acme.test");
    await btn(g, /Send|Reset/)
      .first()
      .click();
    const m = await f.otpFrom("noah@acme.test", t0);
    link = m.links.find((x) => /reset/.test(x));
    ok(link, "no link");
    S.fpText = await see(g, /if .*account|check your|sent/i);
    return S.fpText;
  },
  g,
);
await C(
  "FPW-02",
  A,
  "Use the link",
  "Choose a new password",
  "Accepted; the person signs in with it",
  async () => {
    await g.goto(link);
    await pass(g, "New password").fill("Spring-Rain-88!");
    await pass(g, "Confirm").fill("Spring-Rain-88!");
    await btn(g, /Reset|Set|Update/)
      .first()
      .click();
    const t = await see(g, /has been|success|updated|changed/i);
    const r = await tries("noah", "Spring-Rain-88!");
    ok(!/incorrect|invalid/i.test(r.t), r.t);
    S.noah = "Spring-Rain-88!";
    return t;
  },
  g,
);
await C(
  "FPW-03",
  A,
  "Use the same link again",
  "Open the used link and choose another password",
  "Refused; the password stays",
  async () => {
    await g.goto(link);
    await g.waitForTimeout(1200);
    const N = pass(g, "New password");
    if (await N.count()) {
      await N.fill("Spring-Rain-99!");
      await pass(g, "Confirm").fill("Spring-Rain-99!");
      await btn(g, /Reset|Set|Update/)
        .first()
        .click();
    }
    const t = await see(g, /invalid|expired|used/i);
    const r = await tries("noah", "Spring-Rain-99!");
    ok(/incorrect|invalid/i.test(r.t), r.t);
    return t;
  },
  g,
);
await C(
  "FPW-04",
  A,
  "An address without an account",
  "Ask for a link for an unknown address",
  "The same answer as for a known one; no email is sent",
  async () => {
    await g.goto(IDN + "/forgot-password");
    t0 = Date.now();
    await g.getByRole("textbox", { name: /Email/ }).fill("ghost@acme.test");
    await btn(g, /Send|Reset/)
      .first()
      .click();
    const t = await see(g, /if .*account|check your|sent/i);
    is(t, S.fpText);
    is(f.mails("ghost@acme.test").length ? 1 : 0, 0);
    return t;
  },
  g,
);
await a.keep();
await f.done();
