package runner_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// TestMetadataAndConfigColumnsAreObjects: tenants/users/branding metadata and
// identity_providers.config only ever hold a JSON object (DAT-016), so a null,
// array or scalar written straight to the table is rejected with 23514 instead
// of decoding to silent defaults later.
func TestMetadataAndConfigColumnsAreObjects(t *testing.T) {
	db := freshMigratedDB(t)
	var tid int64
	if err := db.Raw(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), 't') RETURNING tenant_id`).Scan(&tid).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO users (user_uuid, tenant_id, username, email) VALUES (gen_random_uuid(), ?, 'u', 'u@example.com')`, tid).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO branding (branding_uuid, tenant_id, name) VALUES (gen_random_uuid(), ?, 'b')`, tid).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO identity_providers (identity_provider_uuid, tenant_id, name, display_name, provider, provider_type) VALUES (gen_random_uuid(), ?, 'i', 'I', 'google', 'social')`, tid).Error; err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ table, col string }{
		{"tenants", "metadata"}, {"users", "metadata"}, {"branding", "metadata"}, {"identity_providers", "config"},
	} {
		for _, bad := range []string{"null", "[]", `"x"`} {
			err := db.Exec(`UPDATE `+c.table+` SET `+c.col+` = ?::jsonb`, bad).Error
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
				t.Errorf("%s.%s = %s: got %v, want check violation 23514", c.table, c.col, bad, err)
			}
		}
		if err := db.Exec(`UPDATE ` + c.table + ` SET ` + c.col + ` = '{"k":"v"}'`).Error; err != nil {
			t.Errorf("%s.%s = object rejected: %v", c.table, c.col, err)
		}
	}
}
