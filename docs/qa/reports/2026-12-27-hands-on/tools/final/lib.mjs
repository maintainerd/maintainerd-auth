import { createHmac } from "node:crypto";
import { request } from "@playwright/test";
export const CON = "https://console.auth.maintainerd.local",
  IDN = "https://identity.auth.maintainerd.local";
let n = 0;
export const api = (b) =>
  request.newContext({
    baseURL: b,
    ignoreHTTPSErrors: true,
    extraHTTPHeaders: { "X-Forwarded-For": `203.0.113.${++n}` },
  });
export async function call(c, m, u, { token, body, headers } = {}) {
  const r = await c.fetch(u, {
    method: m,
    data: body,
    headers: { ...headers, ...(token && { Authorization: `Bearer ${token}` }) },
  });
  const t = await r.text();
  if (!r.ok()) throw new Error(`${m} ${u} ${r.status()} ${t}`);
  return t ? JSON.parse(t).data : undefined;
}
export function totp(s, step) {
  const a = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let b = "";
  for (const c of s.replace(/=+$/, "")) b += a.indexOf(c).toString(2).padStart(5, "0");
  const y = [];
  for (let i = 0; i + 8 <= b.length; i += 8) y.push(parseInt(b.slice(i, i + 8), 2));
  const k = Buffer.alloc(8);
  k.writeBigUInt64BE(BigInt(step));
  const m = createHmac("sha1", Buffer.from(y)).update(k).digest(),
    o = m[19] & 15;
  return String((m.readUInt32BE(o) & 0x7fffffff) % 1e6).padStart(6, "0");
}
export const step = () => Math.floor(Date.now() / 30000);
