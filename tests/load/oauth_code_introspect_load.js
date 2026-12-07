// k6 load test for the authorization-code + PKCE flow and the token readers
// (TST-026 cases 3 and 5).
//
//   tests/load/seed_jti_denylist.sh 100000            # case 5: populate the denylist first
//   k6 run \
//     -e BASE_PUBLIC=https://identity-api.auth.maintainerd.local \
//     -e SPA_CLIENT_ID=<public client, authorization_code, consent off> \
//     -e REDIRECT_URI=<a registered redirect uri of that client> \
//     -e USERNAME=<login user> -e PASSWORD=<password> \
//     -e LOGIN_CLIENT_ID=<the hosted-login client> \
//     -e M2M_CLIENT_ID=<id> -e M2M_CLIENT_SECRET=<secret> \
//     -e SCENARIO=smoke|full \
//     tests/load/oauth_code_introspect_load.js
//
// Case 3 scripts the flow a browser would run: sign in once per VU, then per
// iteration authorize (the API answers with the redirect URI, as the hosted
// login uses it), redeem the code with its PKCE verifier, and replay a sample
// of codes: a replay must be invalid_grant, so no code is redeemed twice.
// Case 5 introspects and calls userinfo with fresh access tokens while the JTI
// denylist holds the seeded entries; p95 must stay under 50 ms.

import http from 'k6/http';
import crypto from 'k6/crypto';
import encoding from 'k6/encoding';
import { check, fail } from 'k6';
import { expect, from } from './lib.js';

const BASE = __ENV.BASE_PUBLIC || 'http://localhost:8081';
const SPA_ID = __ENV.SPA_CLIENT_ID || '';
const REDIRECT_URI = __ENV.REDIRECT_URI || '';
const LOGIN_CLIENT_ID = __ENV.LOGIN_CLIENT_ID || '';
const M2M_ID = __ENV.M2M_CLIENT_ID || '';
const M2M_SECRET = __ENV.M2M_CLIENT_SECRET || '';
const FULL = __ENV.SCENARIO === 'full';

const form = { headers: { 'Content-Type': 'application/x-www-form-urlencoded' } };

export const options = {
  scenarios: {
    // Smoke: 5 flows a second. The token endpoint gives one client 600
    // successful exchanges a minute (OAuthTokenRateLimitMiddleware).
    code_pkce: FULL
      ? { executor: 'constant-vus', exec: 'codeFlow', vus: 50, duration: '5m' }
      : { executor: 'constant-arrival-rate', exec: 'codeFlow', rate: 5, timeUnit: '1s', duration: '1m', preAllocatedVUs: 5 },
    readers: {
      executor: 'constant-arrival-rate',
      exec: 'readers',
      rate: FULL ? 300 : 5, // smoke: each iteration verifies the client secret twice (bcrypt)
      timeUnit: '1s',
      duration: FULL ? '5m' : '1m',
      preAllocatedVUs: FULL ? 100 : 10,
    },
  },
  thresholds: {
    'http_req_duration{name:authorize}': ['p(95)<300'],
    'http_req_duration{name:code_token}': ['p(95)<300'],
    'checks{name:code_flow}': ['rate==1'],
    'checks{name:code_replay}': ['rate==1'],
    // Smoke: introspection authenticates the client with a bcrypt-12 secret
    // (~300 ms of CPU), so < 50 ms cannot hold until that changes (finding in
    // TST-026 Fix 2026-12-07); the smoke guards against a further regression.
    'http_req_duration{name:introspect}': FULL ? ['p(95)<50'] : ['p(95)<600'],
    'http_req_duration{name:userinfo}': ['p(95)<50'],
    'checks{name:readers}': ['rate>0.999'],
    http_req_failed: ['rate<0.01'],
  },
};

function b64url(bytes) {
  return encoding.b64encode(bytes, 'rawurl');
}

// One signed-in session per VU, reused across its iterations.
let session = '';
function signIn() {
  if (session) return session;
  if (!SPA_ID || !REDIRECT_URI || !LOGIN_CLIENT_ID) fail('SPA_CLIENT_ID, REDIRECT_URI and LOGIN_CLIENT_ID are required');
  const res = http.post(`${BASE}/api/v1/login?client_id=${encodeURIComponent(LOGIN_CLIENT_ID)}`,
    JSON.stringify({ username: __ENV.USERNAME, password: __ENV.PASSWORD }),
    from({ headers: { 'Content-Type': 'application/json' }, tags: { name: 'login' } }));
  if (res.status !== 200) fail(`login failed: ${res.status}`);
  session = res.json('data.access_token');
  return session;
}

// Case 3.
export function codeFlow() {
  const token = signIn();
  const verifier = b64url(crypto.randomBytes(32));
  const challenge = crypto.sha256(verifier, 'base64rawurl');
  const q = [
    'response_type=code', `client_id=${encodeURIComponent(SPA_ID)}`, `redirect_uri=${encodeURIComponent(REDIRECT_URI)}`,
    'scope=openid', `state=${b64url(crypto.randomBytes(8))}`, `code_challenge=${challenge}`, 'code_challenge_method=S256',
  ].join('&');
  const authz = http.get(`${BASE}/api/v1/oauth/authorize?${q}`, from({
    headers: { Authorization: `Bearer ${token}` }, tags: { name: 'authorize' },
  }));
  const redirect = authz.status === 200 ? (authz.json('data.redirect_uri') || '') : '';
  const m = /[?&]code=([^&]+)/.exec(redirect);
  const code = m ? decodeURIComponent(m[1]) : '';
  const redeem = (params) => http.post(`${BASE}/api/v1/oauth/token`, {
    grant_type: 'authorization_code', code, redirect_uri: REDIRECT_URI, client_id: SPA_ID, code_verifier: verifier,
  }, from({ ...form, ...params }));
  const res = redeem({ tags: { name: 'code_token' } });
  check(res, {
    'authorize returned a code (consent must be off for this client)': () => code !== '',
    'code redeemed': (r) => r.status === 200 && !!r.json('access_token'),
  }, { name: 'code_flow' });
  // Case 5: userinfo with the user's fresh token while the denylist is full.
  if (res.status === 200) {
    const ui = http.get(`${BASE}/api/v1/oauth/userinfo`, from({
      headers: { Authorization: `Bearer ${res.json('access_token')}` }, tags: { name: 'userinfo' },
    }));
    check(ui, { 'userinfo 200 with a sub': (r) => r.status === 200 && !!r.json('sub') }, { name: 'readers' });
  }
  // A 5 % sample proves no code is redeemable twice under load.
  if (code && Math.random() < 0.05) {
    const replay = redeem({ tags: { name: 'code_replay' }, responseCallback: expect(400) });
    check(replay, { 'replay is invalid_grant': (r) => r.status === 400 && r.json('error') === 'invalid_grant' }, { name: 'code_replay' });
  }
}

// Case 5: introspect a fresh client_credentials token per iteration.
export function readers() {
  if (!M2M_ID) fail('M2M_CLIENT_ID is required');
  const basic = `Basic ${encoding.b64encode(`${M2M_ID}:${M2M_SECRET}`)}`;
  const tok = http.post(`${BASE}/api/v1/oauth/token`, { grant_type: 'client_credentials' },
    from({ ...form, headers: { ...form.headers, Authorization: basic }, tags: { name: 'reader_token' } }));
  if (tok.status !== 200) {
    check(tok, { 'reader token issued': () => false }, { name: 'readers' });
    return;
  }
  const access = tok.json('access_token');
  const intro = http.post(`${BASE}/api/v1/oauth/introspect`, { token: access },
    from({ ...form, headers: { ...form.headers, Authorization: basic }, tags: { name: 'introspect' } }));
  check(intro, { 'introspect: active': (r) => r.status === 200 && r.json('active') === true }, { name: 'readers' });
}
