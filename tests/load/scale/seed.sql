-- Bulk seed of one chunk of users and everything that hangs off them
-- (TST-030). Run by tests/load/stack/scale-seed.sh, never through the API:
--
--   psql -v tenant_id=.. -v idp_id=.. -v client_id=.. -v prefix=scale -v lo=1 -v hi=500000 \
--        -v sessions=5 -v tokens=20 -v events=5 -v window_days=180 -f tests/load/scale/seed.sql
--
-- One statement (data-modifying CTEs) so every child row is keyed on the user
-- it was just inserted for, with the schema's own sequences, constraints and
-- indexes in place: the sizes and plans are the real ones. Deterministic: a
-- row's shape depends on (user_id, k) only, so scale-seed.sh can check the
-- counts and the shape fractions below.
--
-- Refresh tokens (the purge window is 7 days, the reuse window 24 h):
--   10 % expired at a point of the last 7 days            -> purgeable
--    5 % revoked at a point of the last 7 days            -> purgeable once older than 24 h (about 6 of 7 of them)
--   85 % live, expiring in 1-30 days                      -> kept
-- Sessions: 1 in 3 revoked. Events: spread evenly over :window_days, so
-- about window_days/30 monthly partitions hold rows.

\set ON_ERROR_STOP on

WITH u AS (
  INSERT INTO users (user_uuid, tenant_id, username, email, password, status, is_email_verified,
                     email_verified_at, login_count, created_at, updated_at)
  SELECT gen_random_uuid(), :tenant_id, :'prefix' || '_' || g, :'prefix' || '_' || g || '@scale.test',
         -- A bcrypt-shaped string of the real length; not a valid hash of anything.
         '$2a$10$' || substr(md5(g::text) || md5((g + 1)::text) || md5((g + 2)::text), 1, 53),
         CASE WHEN g % 20 = 0 THEN 'suspended' WHEN g % 20 = 1 THEN 'inactive' ELSE 'active' END,
         true, now() - make_interval(secs => g * 20), g % 40,
         now() - make_interval(secs => g * 20), now()
    FROM generate_series(:lo, :hi) g
  RETURNING user_id, user_uuid, tenant_id, created_at
), ident AS (
  INSERT INTO user_identities (user_identity_uuid, tenant_id, user_id, identity_provider_id, sub, provider)
  SELECT gen_random_uuid(), tenant_id, user_id, :idp_id, user_uuid::text, 'maintainerd' FROM u
), prof AS (
  -- 50 first names x 20 last names: a last name is a "common" search term (5 %).
  INSERT INTO profiles (profile_uuid, user_id, first_name, last_name, display_name, is_default)
  SELECT gen_random_uuid(), user_id, 'First' || (user_id % 50), 'Last' || (user_id % 20),
         'First' || (user_id % 50) || ' Last' || (user_id % 20), true
    FROM u
), sess AS (
  INSERT INTO user_sessions (user_session_uuid, user_id, tenant_id, client_id, identity_provider_id,
                             auth_time, expires_at, revoked_at, revoked_reason, last_active_at, created_at)
  SELECT md5('s' || u.user_id || '-' || k)::uuid, u.user_id, u.tenant_id, :client_id, :idp_id,
         now() - make_interval(secs => (u.user_id * 7 + k * 13) % 604800),
         now() + interval '1 day',
         CASE WHEN (u.user_id + k) % 3 = 0 THEN now() END,
         CASE WHEN (u.user_id + k) % 3 = 0 THEN 'logout' END,
         now() - make_interval(secs => (u.user_id * 11 + k) % 3600),
         now() - make_interval(secs => (u.user_id * 7 + k * 13) % 604800)
    FROM u CROSS JOIN generate_series(1, :sessions) k
), tok AS (
  INSERT INTO oauth_refresh_tokens (token_hash, family_id, client_id, user_id, tenant_id, scope, is_revoked, revoked_at,
                                    expires_at, last_used_at, user_session_uuid, absolute_expires_at, created_at)
  SELECT md5('rt' || u.user_id || '-' || k) || md5('ru' || u.user_id || '-' || k),
         md5('f' || u.user_id || '-' || k)::uuid, :client_id, u.user_id, u.tenant_id, '{openid,offline_access}',
         r BETWEEN 10 AND 14,
         CASE WHEN r BETWEEN 10 AND 14 THEN now() - make_interval(secs => x % 604800) END,
         CASE WHEN r < 10 THEN now() - make_interval(secs => 1 + x % 604800)
              WHEN r BETWEEN 10 AND 14 THEN now() + interval '20 days'
              ELSE now() + make_interval(secs => 86400 + x % 2592000) END,
         now() - make_interval(secs => x % 86400),
         CASE WHEN :sessions > 0 THEN md5('s' || u.user_id || '-' || (1 + k % :sessions))::uuid END,
         now() + interval '30 days',
         now() - make_interval(secs => x % 604800)
    FROM u CROSS JOIN generate_series(1, :tokens) k
         CROSS JOIN LATERAL (SELECT (u.user_id * 7919 + k * 104729) % 100 AS r,
                                    (u.user_id * 2654435761 + k * 40503) AS x) v
)
INSERT INTO auth_events (tenant_id, target_user_id, ip_address, category, event_type, severity, result, created_at)
SELECT u.tenant_id, u.user_id, '10.0.0.1', 'AUTHN',
       CASE WHEN k % 5 = 0 THEN 'authn_login_fail' ELSE 'authn_login_success' END, 'INFO',
       CASE WHEN k % 5 = 0 THEN 'failure' ELSE 'success' END,
       now() - make_interval(secs => ((u.user_id * 2654435761 + k * 40503) % (:window_days * 86400)))
  FROM u CROSS JOIN generate_series(1, :events) k;
