package migration

// AllowOwnEmailAsUsername lets an account use its own email as its username
// (IDP-051). Any other username with an '@' stays refused: it would be somebody
// else's address (IDP-013). The coalesce matters: a CHECK that evaluates to NULL
// passes, so without it an account with no email could take any address.
var AllowOwnEmailAsUsername = Migration{`
ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_users_username_no_at;
ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_users_username_own_email;
ALTER TABLE users ADD CONSTRAINT chk_users_username_own_email
    CHECK (position('@' in username) = 0 OR lower(username) = lower(coalesce(email, '')));
`}
