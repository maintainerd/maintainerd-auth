package migration

// OneFormForPhoneNumbers rewrites numbers that sign-up and the account pages
// stored as they were typed, with spaces or dashes (IDP-055). A number that
// another account has already proven stays as it is: it is a duplicate that an
// administrator has to look at.
var OneFormForPhoneNumbers = Migration{`
UPDATE users u
SET phone = regexp_replace(u.phone, '[^0-9+]', '', 'g')
WHERE u.phone ~ '[^0-9+]'
  AND NOT EXISTS (
    SELECT 1 FROM users o
    WHERE o.tenant_id = u.tenant_id AND o.user_id <> u.user_id AND o.deleted_at IS NULL
      AND regexp_replace(o.phone, '[^0-9+]', '', 'g') = regexp_replace(u.phone, '[^0-9+]', '', 'g')
  );
`, `
UPDATE user_mfa_phones
SET phone = regexp_replace(phone, '[^0-9+]', '', 'g')
WHERE phone ~ '[^0-9+]';
`}
