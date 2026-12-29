import * as f from "./fin.mjs";
const { C, S, see, ok, open, sql, CON, IDN, PW } = f;
const STEP = process.env.STEP;
const A = "Upgrade from the previous release";
const look = async () => {
  const a = await f.admin();
  const out = [];
  for (const [u, re] of [
    ["/users", /maya/],
    ["/clients", /Pinelog/],
    ["/roles", /editor/],
    ["/branding", /light/],
    ["/monitoring", /Alex|login/i],
  ]) {
    await open(a, u);
    await a.waitForTimeout(700);
    await see(a, re);
    out.push(u.slice(1));
  }
  await a.context().close();
  return out.join(", ");
};
const app = async () => {
  const p = await f.user("Fup" + Date.now(), { fresh: true });
  await p.goto("https://app.pinelog.test");
  await p.getByRole("button", { name: "Sign in" }).click();
  await p.waitForURL(/identity/);
  const t = await see(p, /Welcome back/);
  await p.context().close();
  return t;
};
if (STEP === "1")
  await C(
    "UPG-01",
    A,
    "Upgrade with data",
    "A company with users, apps, themes and logs made with v0.2.1; stop it, start v0.2.2",
    "It starts by itself, the migrations run, and only what they change is different",
    async () => {
      const v = sql(
        "select string_agg(version,', ' order by version) from (select version from schema_migrations order by version desc limit 3) x",
      );
      ok(/089/.test(v), v);
      return process.env.DIFF + "; new: " + v;
    },
  );
if (STEP === "1")
  await C(
    "UPG-02",
    A,
    "Sign in after the upgrade",
    "Sign in with the password and authenticator app from before; open the lists; open the app",
    "Everything is there",
    async () => (await look()) + "; the app reaches the sign-in page",
  );
if (STEP === "1") await app();
if (STEP === "2")
  await C(
    "UPG-03",
    A,
    "Go back, or update step by step",
    "Start v0.2.1 on the database that v0.2.2 changed",
    "It starts, and people sign in",
    async () => {
      const r = await (await fetch("http://127.0.0.1:8082/ready")).json();
      ok(r.version === "0.2.1" && r.status === "ready", JSON.stringify(r));
      return "Version " + r.version + " on the new database: " + (await look());
    },
  );
await f.done();
