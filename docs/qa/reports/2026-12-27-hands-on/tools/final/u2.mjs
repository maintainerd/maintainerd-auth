import * as f from "./fin.mjs";
const { C, see, ok } = f;
const W = process.env.WHAT,
  N = process.env.N;
await C("UPG-" + N, "Upgrade", W, "x", "x", async () => {
  const a = await f.admin();
  await a.goto(f.CON);
  const t = await see(a, /Alex Rivera/, 20000);
  await a.goto(f.CON + "/users");
  await see(a, /1-1 of 1 results/, 20000);
  await a.goto(f.CON + "/clients");
  await a.waitForTimeout(2500);
  const l = await a.locator("main").last().innerText();
  ok(/pinelog-old/.test(l), l.slice(0, 300));
  await a.goto(f.CON + "/messaging?tab=sms");
  await a.waitForTimeout(1500);
  return t + " " + a.url();
});
await f.done();
