// k6 load test for the OAuth token surface (TST-026 cases 1, 2, 4, 5, 8).
//
//   k6 run \
//     -e BASE_PUBLIC=https://identity-api.auth.maintainerd.local \
//     -e M2M_CLIENT_ID=<id> -e M2M_CLIENT_SECRET=<secret> \
//     -e SPA_CLIENT_ID=<public client with refresh_token> \
//     -e REFRESH_TOKENS=<comma-separated, one per VU, from a seeded login> \
//     -e SCENARIO=smoke|full|scale \
//     tests/load/oauth_load.js
//
// Checks are strict: every client_credentials response must be 200 with a
// three-part JWT, every refresh must rotate, and the rate-limit scenario must
// see 429 with Retry-After. See docs/operations/load-testing.md.

import http from 'k6/http';
import encoding from 'k6/encoding';
import { check, fail, sleep } from 'k6';
import exec from 'k6/execution';
import { expect, from } from './lib.js';

const BASE = __ENV.BASE_PUBLIC || 'http://localhost:8081';
const M2M_ID = __ENV.M2M_CLIENT_ID || '';
const M2M_SECRET = __ENV.M2M_CLIENT_SECRET || '';
const SPA_ID = __ENV.SPA_CLIENT_ID || '';
const REFRESH_TOKENS = (__ENV.REFRESH_TOKENS || '').split(',').filter((t) => t !== '');
const FULL = __ENV.SCENARIO === 'full';
// SCENARIO=scale (TST-030): the smoke shape at 10x the rate (RATE_MULT), with
// one refresh chain per 10x VU: seed.py's REFRESH_VUS must equal 5 * RATE_MULT.
const SCALE = __ENV.SCENARIO === 'scale';
const MULT = SCALE ? Number(__ENV.RATE_MULT || 10) : 1;
// SCENARIO=scale refresh: every chain's first refresh fires at once (the burst),
// then each chain refreshes once every REFRESH_TOKENS.length / REFRESH_RATE
// seconds on its own slot, so the paced refreshes arrive evenly at REFRESH_RATE
// a second: 5 x RATE_MULT, the client_credentials rate. Measured (TST-030, docs/operations/load-testing.md
// §8 "Refresh at 50 chains"): back-to-back chains are a closed loop, and on the
// 4 vCPU runner shared with Postgres, nginx and k6 a closed loop measures the
// queue, not the latency. A refresh costs about 8 ms of CPU (4.6 ms server,
// 2.8 ms Postgres), throughput saturates near 300-450 a second, and the median
// grew with the chain count (1, 5, 10, 20, 30, 50 chains: 7, 13, 28, 48, 78,
// 140 ms; locally, 5 refreshes each), so a p95 over 50 back-to-back chains was
// 50 / throughput whatever the latency: 886 ms and 787 ms in CI. The 300 ms
// target holds for a refresh at the scale rate (the paced name:refresh); the burst
// keeps more refreshes in flight than the 25-connection pool (the OAU-041 wedge
// held them for the 30 s client timeout) and is bounded by how long 50
// simultaneous refreshes take to drain (name:refresh_burst).
const REFRESH_RATE = 5 * MULT;

const form = { headers: { 'Content-Type': 'application/x-www-form-urlencoded' } };

// Case 2: one single-VU scenario per refresh chain, so chains run concurrently
// and no two VUs ever hold the same token. (__VU is numbered across every
// scenario, so mapping chains by __VU let two VUs share one chain: the second
// use was a genuine reuse, and the server revoked the family.)
const refreshScenarios = Object.fromEntries((REFRESH_TOKENS.length ? REFRESH_TOKENS : ['']).map((_, i) => [
  `refresh_rotation_${i}`,
  // Scale: the burst plus 4 paced refreshes per chain, the smoke's 5 in all.
  { executor: 'per-vu-iterations', exec: 'refreshRotation', vus: 1, iterations: FULL ? 50 : 5, startTime: '5s', env: { CHAIN: String(i) } },
]));

export const options = {
  scenarios: {
    ...refreshScenarios,
    // Smoke: 5 rps. One client may get 600 tokens a minute (router.go
    // OAuthTokenRateLimitMiddleware). Only a client's first secret check per
    // replica pays bcrypt; the rest hit the verified-secret cache (OAU-039).
    client_credentials: {
      executor: 'constant-arrival-rate',
      exec: 'clientCredentials',
      rate: FULL ? 500 : 5 * MULT,
      timeUnit: '1s',
      duration: FULL ? '5m' : '1m',
      preAllocatedVUs: FULL ? 200 : 20 * MULT,
    },
    metadata: {
      executor: 'constant-arrival-rate',
      exec: 'metadata',
      rate: FULL ? 2000 : 50 * MULT,
      timeUnit: '1s',
      duration: FULL ? '2m' : '30s',
      preAllocatedVUs: FULL ? 200 : 10 * MULT,
    },
    rate_limit: {
      executor: 'per-vu-iterations',
      exec: 'rateLimit',
      vus: 1,
      iterations: 1,
      startTime: FULL ? '5m10s' : '1m10s',
    },
  },
  thresholds: {
    'http_req_duration{name:client_credentials}': FULL ? ['p(95)<150', 'p(99)<400'] : ['p(95)<150'],
    'http_req_duration{name:refresh}': ['p(95)<300'],
    // 50 simultaneous refreshes drain in about N x 8 ms over the CPUs the server
    // gets (0.2-0.3 s; the slowest of a CI closed loop took 0.91 s, run
    // 51547577134). 2 s catches the OAU-041 wedge (30 s) and a doubled refresh cost.
    ...(SCALE ? { 'http_req_duration{name:refresh_burst}': ['p(95)<2000'] } : {}),
    'http_req_duration{name:metadata}': FULL ? ['p(95)<20'] : ['p(95)<100'],
    'checks{name:client_credentials}': ['rate>0.999'],
    'checks{name:refresh}': ['rate==1'],
    'checks{name:rate_limit}': ['rate==1'],
    http_req_failed: ['rate<0.01'],
  },
};

function isJWT(s) {
  return typeof s === 'string' && s.split('.').length === 3;
}

// Case 1: every response is 200 with a JWT; sample-decode the claims.
export function clientCredentials() {
  if (!M2M_ID) fail('M2M_CLIENT_ID is required');
  const res = http.post(`${BASE}/api/v1/oauth/token`, { grant_type: 'client_credentials' }, from({
    ...form,
    headers: { ...form.headers, Authorization: `Basic ${encoding.b64encode(`${M2M_ID}:${M2M_SECRET}`)}` },
    tags: { name: 'client_credentials' },
  }));
  check(res, {
    'cc status 200': (r) => r.status === 200,
    'cc returns a JWT': (r) => r.status === 200 && isJWT(r.json('access_token')),
    'cc sub is the client': (r) => {
      if (r.status !== 200 || Math.random() > 0.05) return true;
      const claims = JSON.parse(encoding.b64decode(r.json('access_token').split('.')[1], 'rawurl', 's'));
      return claims.client_id === M2M_ID;
    },
  }, { name: 'client_credentials' });
}

// Case 2: each VU walks its own refresh chain; a race-induced reuse detection
// would surface as invalid_grant on a credential the VU just received.
let chain = '';
export function refreshRotation() {
  if (!SPA_ID || REFRESH_TOKENS.length === 0) return;
  const current = chain || REFRESH_TOKENS[Number(__ENV.CHAIN)];
  // Scale: the first refresh is the burst, the rest are paced (see REFRESH_RATE).
  const burst = SCALE && exec.vu.iterationInScenario === 0;
  if (SCALE && !burst) {
    // Refresh k of chain i is due at k + 1 paces after the scenario started,
    // plus i / chains of a pace: the chains stay evenly spread over each pace,
    // at REFRESH_RATE a second, instead of bunched as the burst released them
    // (that bunching sent the 50 within about 300 ms of each other).
    const pace = REFRESH_TOKENS.length / REFRESH_RATE;
    const due = exec.scenario.startTime
      + (exec.vu.iterationInScenario + 1 + Number(__ENV.CHAIN) / REFRESH_TOKENS.length) * pace * 1000;
    sleep(Math.max(0, (due - Date.now()) / 1000));
  }
  const res = http.post(`${BASE}/api/v1/oauth/token`,
    { grant_type: 'refresh_token', refresh_token: current, client_id: SPA_ID },
    from({ ...form, tags: { name: burst ? 'refresh_burst' : 'refresh' } }));
  const ok = check(res, {
    'refresh 200': (r) => r.status === 200,
    'refresh rotates': (r) => r.status === 200 && r.json('refresh_token') && r.json('refresh_token') !== current,
  }, { name: 'refresh' });
  if (ok) chain = res.json('refresh_token');
}

// Case 4: discovery and JWKS are cheap and cacheable.
export function metadata() {
  for (const path of ['/.well-known/openid-configuration', '/.well-known/jwks.json']) {
    const res = http.get(`${BASE}${path}`, from({ tags: { name: 'metadata' } }));
    check(res, {
      'metadata 200': (r) => r.status === 200,
      'metadata cacheable': (r) => /max-age=\d+/.test(r.headers['Cache-Control'] || ''),
    }, { name: 'metadata' });
  }
}

// Case 8: one IP over the credential budget gets 429 with Retry-After. The
// failed logins before the limit (401) and the 429 itself are expected.
export function rateLimit() {
  let limited = null;
  for (let i = 0; i < 30 && !limited; i++) {
    const res = http.post(`${BASE}/api/v1/login?client_id=${M2M_ID}`,
      JSON.stringify({ username: `nobody-${i}`, password: 'x' }),
      from({ headers: { 'Content-Type': 'application/json' }, tags: { name: 'rate_limit' },
        responseCallback: expect(400, 401, 429) }, '198.19.255.254'));
    if (res.status === 429) limited = res;
  }
  check(limited, {
    'limit reached with 429': (r) => r !== null,
    'Retry-After present': (r) => r !== null && !!r.headers['Retry-After'],
  }, { name: 'rate_limit' });
}
