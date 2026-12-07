// Shared k6 helpers for the load scripts (TST-026).
import http from 'k6/http';

// Only these statuses count as a successful request in http_req_failed; a
// request that expects an error status (a wrong password, a replayed code, a
// rate limit) passes its own `expect(...)`. Without this, k6 treats every
// status below 400 as success and a scripted 401 as failure, so the error-rate
// threshold meant nothing (TST-026 case 7).
http.setResponseCallback(http.expectedStatuses(200, 201, 204));

export function expect(...statuses) {
  return http.expectedStatuses(...statuses);
}

// Per-IP limits would otherwise throttle a whole run that comes from one
// generator. Each request carries its own client address from the RFC 2544
// benchmark range (198.18.0.0/15), as distributed users would; the CI stack
// trusts the generator's hop (TRUSTED_PROXY_CIDRS), a deployment that does not
// trust it ignores the header. The rate-limit scenario passes a fixed address.
export function clientIP() {
  const n = Math.floor(Math.random() * 131072);
  return `198.${18 + (n >> 16)}.${(n >> 8) & 255}.${n & 255}`;
}

export function from(params, ip) {
  const p = params || {};
  return { ...p, headers: { ...(p.headers || {}), 'X-Forwarded-For': ip || clientIP() } };
}
