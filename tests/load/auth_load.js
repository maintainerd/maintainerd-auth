// k6 load test for Maintainerd Auth hot paths.
//
// Validates that the Section-A scalability design (indexes, keyset pagination,
// auth_events partitioning) holds at scale. Run AFTER seeding the DB to
// millions of rows (tests/load/seed_load_data.sql; see docs/operations/load-testing.md).
//
//   k6 run \
//     -e BASE_PUBLIC=https://public-api.auth.maintainerd.local \
//     -e BASE_PRIVATE=https://private-api.auth.maintainerd.local \
//     -e CLIENT_ID=<client_id> -e ADMIN_TOKEN=<bearer> \
//     -e TEST_EMAIL=<seeded-user-email> -e TEST_PASSWORD=<password> \
//     tests/load/auth_load.js
//
// SCENARIO=smoke is the nightly smoke (TST-026 case 9): up to 20 VUs for 1
// minute against the CI stack (tests/load/stack), at a fixed 3 iterations a
// second (6 password checks, each an argon2id/bcrypt hash) so the run measures
// latency below saturation; a closed loop of 20 VUs only measures the queue.
//
// Thresholds encode the p95 targets from docs/operations/load-testing.md.
// OAuth token, refresh and metadata scenarios live in oauth_load.js.
// A failing threshold exits non-zero so this can gate a manual pre-release run.

import http from 'k6/http';
import { check, fail, group } from 'k6';
import { expect, from } from './lib.js';

const BASE_PUBLIC = __ENV.BASE_PUBLIC || 'http://localhost:8081';
const BASE_PRIVATE = __ENV.BASE_PRIVATE || 'http://localhost:8080';
const CLIENT_ID = __ENV.CLIENT_ID || '';
const ADMIN_TOKEN = __ENV.ADMIN_TOKEN || '';
const TEST_EMAIL = __ENV.TEST_EMAIL || '';
const TEST_PASSWORD = __ENV.TEST_PASSWORD || '';
const SMOKE = __ENV.SCENARIO === 'smoke';

export const options = {
  scenarios: {
    steady: SMOKE
      ? { executor: 'constant-arrival-rate', rate: 3, timeUnit: '1s', duration: '1m', preAllocatedVUs: 20 }
      : {
        executor: 'ramping-vus',
        startVUs: 0,
        stages: [
          { duration: '30s', target: 50 },
          { duration: '2m', target: 200 },
          { duration: '1m', target: 0 },
        ],
      },
  },
  thresholds: {
    // p95 targets at 1M+ rows. Tighten as needed; a breach fails the run.
    'http_req_duration{name:login}': ['p(95)<400'],
    'http_req_duration{name:login_failure}': ['p(95)<400'],
    // Exact statuses: a 401 must never pass as a successful login (TST-026 case 7).
    'checks{name:login}': ['rate==1'],
    'checks{name:admin}': ['rate==1'],
    'http_req_duration{name:user_list}': ['p(95)<300'],
    'http_req_duration{name:auth_events_list}': ['p(95)<300'],
    http_req_failed: ['rate<0.01'],
  },
};

function authHeaders() {
  return { headers: { Authorization: `Bearer ${ADMIN_TOKEN}`, 'Content-Type': 'application/json' } };
}

export function setup() {
  // A run with nothing configured would pass with zero requests.
  if (!CLIENT_ID || !TEST_EMAIL || !ADMIN_TOKEN) fail('CLIENT_ID, TEST_EMAIL and ADMIN_TOKEN are required');
}

export default function () {
  // Hot path 1: password login (public surface).
  group('login', () => {
    const res = http.post(
      `${BASE_PUBLIC}/api/v1/login?client_id=${CLIENT_ID}`,
      JSON.stringify({ username: TEST_EMAIL, password: TEST_PASSWORD }),
      from({ headers: { 'Content-Type': 'application/json' }, tags: { name: 'login' } }),
    );
    check(res, { 'login 200': (r) => r.status === 200 }, { name: 'login' });

    // Failure is measured separately and must be exactly 401. Lockout is per
    // account, so the wrong password goes to an identifier that does not exist.
    const bad = http.post(
      `${BASE_PUBLIC}/api/v1/login?client_id=${CLIENT_ID}`,
      JSON.stringify({ username: `nobody-${__VU}-${__ITER}@load.test`, password: 'wrong' }),
      from({ headers: { 'Content-Type': 'application/json' }, tags: { name: 'login_failure' }, responseCallback: expect(401) }),
    );
    check(bad, { 'login failure 401': (r) => r.status === 401 }, { name: 'login' });
  });

  // Hot path 2: deep-paginated user list (keyset pagination — must stay flat).
  group('user_list', () => {
    const res = http.get(`${BASE_PRIVATE}/api/v1/users?limit=50`, from({
      ...authHeaders(),
      tags: { name: 'user_list' },
    }));
    check(res, { 'user_list 200': (r) => r.status === 200 }, { name: 'admin' });
  });

  // Hot path 3: auth-events list (partitioned table + reltuples estimate).
  group('auth_events_list', () => {
    const res = http.get(`${BASE_PRIVATE}/api/v1/auth-events?limit=50`, from({
      ...authHeaders(),
      tags: { name: 'auth_events_list' },
    }));
    check(res, { 'auth_events 200': (r) => r.status === 200 }, { name: 'admin' });
  });
}
