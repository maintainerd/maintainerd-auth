package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database/migration"
	"gorm.io/gorm"
)

// advisoryLockKey is a fixed 32-bit integer used as a PostgreSQL session-level
// advisory lock key. This guarantees that only one pod runs migrations at a time
// when multiple instances start against the same database simultaneously.
const advisoryLockKey = 7316949

// migrationEntry pairs a unique version string with the SQL it executes.
// The version string is what gets written to schema_migrations — it must never
// be changed after a migration has been applied. The SQL's checksum is written
// beside it and checked on every boot.
type migrationEntry struct {
	Version string
	SQL     migration.Migration
}

// migrations is the ordered list of all migrations.
//
// Schema policy — see docs/contributing/database-migrations.md. Every entry up
// to v0.2.0 is frozen (testdata/frozen_migrations.txt): to change a table,
// append a new forward migration. The checksum guard in RunMigrations refuses to
// start on a database whose applied SQL differs.
var migrations = []migrationEntry{
	// Block 1: Tenant core
	{"001_create_tenants_table", migration.CreateTenantTable},
	{"002_create_branding_table", migration.CreateBrandingTable},
	{"003_create_tenant_settings_table", migration.CreateTenantSettingsTable},
	{"004_create_email_config_table", migration.CreateEmailConfigTable},
	{"005_create_sms_config_table", migration.CreateSMSConfigTable},
	{"006_create_services_table", migration.CreateServiceTable},
	{"007_create_tenant_services_table", migration.CreateTenantServicesTable},
	{"008_create_policies_table", migration.CreatePoliciesTable},
	{"009_create_service_policies_table", migration.CreateServicePoliciesTable},
	{"010_create_policy_version_history_table", migration.CreatePolicyVersionHistoryTable},
	{"011_create_apis_table", migration.CreateAPITable},
	{"012_create_permissions_table", migration.CreatePermissionTable},
	{"013_create_api_permissions_table", migration.CreateApiPermissionTable},
	{"014_create_roles_table", migration.CreateRoleTable},
	{"015_create_role_permissions_table", migration.CreateRolePermissionTable},
	{"016_create_identity_providers_table", migration.CreateIdentityProviderTable},
	{"017_create_identity_provider_email_domains_table", migration.CreateIdentityProviderEmailDomainsTable},
	{"018_create_identity_provider_allowed_audiences_table", migration.CreateIdentityProviderAllowedAudiencesTable},
	{"019_create_clients_table", migration.CreateClientTable},
	{"020_create_client_uris_table", migration.CreateClientURIsTable},
	{"021_create_client_apis_table", migration.CreateClientAPIsTable},
	{"022_create_client_permissions_table", migration.CreateClientPermissionTable},
	{"023_create_client_identity_providers_table", migration.CreateClientIdentityProvidersTable},
	{"024_create_client_roles_table", migration.CreateClientRolesTable},
	{"028_create_workload_identity_federations_table", migration.CreateWorkloadIdentityFederationsTable},
	{"029_create_users_table", migration.CreateUserTable},
	{"030_create_user_identities_table", migration.CreateUserIdentityTable},
	{"031_create_user_roles_table", migration.CreateUserRoleTable},
	{"032_create_user_tokens_table", migration.CreateUserTokenTable},
	{"033_create_user_otps_table", migration.CreateUserOTPsTable},
	{"034_create_user_settings_table", migration.CreateUserSettingsTable},
	{"035_create_profiles_table", migration.CreateProfileTable},
	{"036_create_profile_pictures_table", migration.CreateProfilePicturesTable},
	{"037_create_user_mfa_backup_codes_table", migration.CreateUserMFABackupCodesTable},
	{"038_create_user_mfa_totp_secrets_table", migration.CreateUserMFATOTPSecretsTable},
	{"039_create_user_mfa_webauthn_credentials_table", migration.CreateUserMFAWebAuthnCredentialsTable},
	{"040_create_webauthn_challenges_table", migration.CreateWebAuthnChallengesTable},
	{"041_create_user_mfa_phones_table", migration.CreateUserMFAPhonesTable},
	{"042_create_user_mfa_emails_table", migration.CreateUserMFAEmailsTable},
	{"043_create_user_password_history_table", migration.CreateUserPasswordHistoryTable},
	{"044_create_user_lockouts_table", migration.CreateUserLockoutsTable},
	{"045_create_user_consents_table", migration.CreateUserConsentsTable},
	{"046_create_user_trusted_devices_table", migration.CreateUserTrustedDevicesTable},
	{"047_create_user_sessions_table", migration.CreateUserSessionsTable},
	{"048_create_account_link_requests_table", migration.CreateAccountLinkRequestsTable},
	{"049_create_data_erasure_requests_table", migration.CreateDataErasureRequestsTable},
	{"050_create_tenant_members_table", migration.CreateTenantMembersTable},
	{"051_create_registration_flows_table", migration.CreateRegistrationFlowTable},
	{"052_create_registration_flow_roles_table", migration.CreateRegistrationFlowRoleTable},
	{"053_create_invites_table", migration.CreateInvitesTable},
	{"054_create_security_settings_table", migration.CreateSecuritySettingsTable},
	{"055_create_ip_restriction_rules_table", migration.CreateIPRestrictionRulesTable},
	{"056_create_security_settings_audit_table", migration.CreateSecuritySettingsAuditTable},
	{"057_create_management_audit_log_table", migration.CreateManagementAuditLogTable},
	{"058_create_email_templates_table", migration.CreateEmailTemplatesTable},
	{"059_create_sms_templates_table", migration.CreateSMSTemplatesTable},
	{"060_create_auth_events_table", migration.CreateAuthEventsTable},
	{"061_create_oauth_authorization_codes_table", migration.CreateOAuthAuthorizationCodesTable},
	{"062_create_oauth_refresh_tokens_table", migration.CreateOAuthRefreshTokensTable},
	{"063_create_oauth_consent_grants_table", migration.CreateOAuthConsentGrantsTable},
	{"064_create_oauth_consent_challenges_table", migration.CreateOAuthConsentChallengesTable},
	{"065_create_oauth_par_requests_table", migration.CreateOAuthPARRequestsTable},
	{"066_create_oauth_device_codes_table", migration.CreateOAuthDeviceCodesTable},
	{"067_create_oauth_ciba_requests_table", migration.CreateOAuthCIBARequestsTable},
	{"068_create_oauth_broker_sessions_table", migration.CreateOAuthBrokerSessionsTable},
	{"069_create_oauth_authorize_requests_table", migration.CreateOAuthAuthorizeRequestsTable},
	{"070_create_oauth_token_revocations_table", migration.CreateOAuthTokenRevocationsTable},
	{"071_create_oauth_token_exchanges_table", migration.CreateOAuthTokenExchangesTable},
	{"072_create_oauth_dpop_nonces_table", migration.CreateOAuthDPoPNoncesTable},
	{"073_create_signing_keys_table", migration.CreateSigningKeysTable},
	{"074_create_event_types_table", migration.CreateEventTypesTable},
	{"075_create_webhook_endpoints_table", migration.CreateWebhookEndpointsTable},
	{"076_create_webhook_delivery_history_table", migration.CreateWebhookDeliveryHistoryTable},
	{"077_create_webhook_endpoint_events_table", migration.CreateWebhookEndpointEventsTable},
	{"078_create_event_routes_table", migration.CreateEventRoutesTable},
	{"079_create_tenant_event_types_table", migration.CreateTenantEventTypesTable},
	{"080_create_integration_event_outbox_table", migration.CreateIntegrationEventOutboxTable},
	{"081_create_role_policies_table", migration.CreateRolePoliciesTable},
	{"082_create_tenant_slug_history_table", migration.CreateTenantSlugHistoryTable},
	{"083_allow_own_email_as_username", migration.AllowOwnEmailAsUsername},
	{"084_add_sms_config_region", migration.AddSMSConfigRegion},
	{"085_link_ciba_notification_email", migration.LinkCIBANotificationEmail},
	{"086_one_form_for_phone_numbers", migration.OneFormForPhoneNumbers},
	{"087_create_brand_images_table", migration.CreateBrandImagesTable},
	{"088_brand_colour_in_emails", migration.BrandColourInEmails},
	{"089_themes_hold_only_changes", migration.ThemesHoldOnlyChanges},
}

// RunMigrations bootstraps the schema_migrations tracking table, acquires a
// PostgreSQL session-level advisory lock so only one pod runs migrations at a
// time, checks every applied migration against the code (see
// validateApplied), then applies every unapplied migration in order.
// validate is config.MigrationsValidate: strict refuses to start on any
// problem, warn logs each one and carries on.
func RunMigrations(db *gorm.DB, validate string) (err error) {
	ctx := context.Background()

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("migration: get underlying sql.DB: %w", err)
	}

	// The advisory lock is session-scoped, so the lock, every migration and the
	// unlock must share one connection. Through the pool, a recycled connection
	// dropped the lock mid-run and the unlock could land on another session
	// (PLT-019).
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("migration: pin connection: %w", err)
	}
	defer conn.Close() //nolint:errcheck // returning it to the pool; nothing to recover

	// pg_advisory_lock blocks until the lock is free, so concurrent pods queue
	// up here rather than racing.
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", advisoryLockKey); err != nil {
		return fmt.Errorf("migration: acquire advisory lock: %w", err)
	}
	defer func() {
		var released bool
		uerr := conn.QueryRowContext(ctx, "SELECT pg_advisory_unlock($1)", advisoryLockKey).Scan(&released)
		if uerr == nil && !released {
			uerr = fmt.Errorf("lock was not held by this session")
		}
		if uerr != nil {
			slog.Error("migration: release advisory lock failed", "error", uerr)
			err = errors.Join(err, fmt.Errorf("migration: release advisory lock: %w", uerr))
		}
	}()

	db = db.Session(&gorm.Session{Context: ctx})
	db.Statement.ConnPool = conn

	slog.Info("migration: advisory lock acquired")

	// Under the lock: two sessions running CREATE TABLE IF NOT EXISTS at once
	// can both miss the table and one fails on pg_type's unique index (PLT-037).
	if err := bootstrapTrackingTable(db); err != nil {
		return err
	}

	applied, err := loadApplied(db)
	if err != nil {
		return err
	}
	if problems := validateApplied(migrations, applied); len(problems) > 0 {
		if validate != config.MigrationsValidateWarn {
			return fmt.Errorf("migration: refusing to start, schema_migrations does not match this build (MIGRATIONS_VALIDATE=%s):\n%w",
				validate, errors.Join(problems...))
		}
		for _, p := range problems {
			slog.Error("migration: MIGRATIONS_VALIDATE=warn, starting despite a schema_migrations problem", "problem", p.Error())
		}
	}

	for _, m := range migrations {
		if _, ok := applied[m.Version]; ok {
			slog.Debug("migration: already applied, skipping", "version", m.Version)
			continue
		}

		start := time.Now()
		if err := m.SQL.Apply(db); err != nil {
			return fmt.Errorf("migration: %s failed: %w", m.Version, err)
		}
		if err := recordMigration(db, m.Version, m.SQL.Checksum()); err != nil {
			return err
		}
		slog.Info("migration: applied", "version", m.Version, "duration_ms", time.Since(start).Milliseconds())
	}

	slog.Info("migration: all migrations complete")
	return nil
}

// CheckMigrations is what a replica started with MIGRATE_ON_BOOT=false does
// instead of RunMigrations (PLT-037): it writes nothing and takes no lock, so
// a rolling update never queues pods behind a migration. It refuses to start
// when this build has migrations the database has not applied (run
// `auth migrate` first), or when an applied migration's checksum differs, as
// RunMigrations does. A version this build does not know is only logged: under
// the expand/contract rule the previous release keeps running on the next
// release's schema, which is what a rollout or a rollback does.
// validate is config.MigrationsValidate: warn logs the refusals and starts.
func CheckMigrations(ctx context.Context, db *gorm.DB, validate string) error {
	applied, err := loadApplied(db.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("%w (has `auth migrate` run against this database?)", err)
	}
	known := make(map[string]bool, len(migrations))
	var problems []error
	for _, m := range migrations {
		known[m.Version] = true
		if _, ok := applied[m.Version]; !ok {
			problems = append(problems, fmt.Errorf("migration %s is not applied: run `auth migrate` before starting replicas with MIGRATE_ON_BOOT=false", m.Version))
		}
	}
	for v := range applied {
		if !known[v] {
			slog.WarnContext(ctx, "migration: the database has a migration this build does not know; starting, as the expand/contract rule allows an older release on a newer schema", "version", v)
			delete(applied, v)
		}
	}
	problems = append(problems, validateApplied(migrations, applied)...)
	if len(problems) == 0 {
		slog.InfoContext(ctx, "migration: schema is current; MIGRATE_ON_BOOT=false, nothing applied")
		return nil
	}
	if validate != config.MigrationsValidateWarn {
		return fmt.Errorf("migration: refusing to start, the schema does not match this build (MIGRATE_ON_BOOT=false, MIGRATIONS_VALIDATE=%s):\n%w",
			validate, errors.Join(problems...))
	}
	for _, p := range problems {
		slog.ErrorContext(ctx, "migration: MIGRATIONS_VALIDATE=warn, starting despite a schema problem", "problem", p.Error())
	}
	return nil
}

// bootstrapTrackingTable creates the schema_migrations table if it does not
// already exist, and adds the checksum column to a table created before it
// existed. It runs under the advisory lock: IF NOT EXISTS alone does not make
// concurrent DDL safe. checksum stays nullable: a NULL is how validateApplied
// recognises a v0.1.0-era row.
func bootstrapTrackingTable(db *gorm.DB) error {
	sql := `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    VARCHAR(255) PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE schema_migrations ADD COLUMN IF NOT EXISTS checksum CHAR(64);`
	if err := db.Exec(sql).Error; err != nil {
		return fmt.Errorf("migration: bootstrap schema_migrations table: %w", err)
	}
	return nil
}

// loadApplied returns every recorded version and its stored checksum (nil
// for a row written before checksums existed).
func loadApplied(db *gorm.DB) (map[string]*string, error) {
	var rows []struct {
		Version  string
		Checksum *string
	}
	if err := db.Raw("SELECT version, checksum FROM schema_migrations ORDER BY version").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("migration: read schema_migrations: %w", err)
	}
	applied := make(map[string]*string, len(rows))
	for _, r := range rows {
		applied[r.Version] = r.Checksum
	}
	return applied, nil
}

// upgradeNotes is where an operator with a v0.1.0-era database is sent.
const upgradeNotes = "docs/operations/operator-runbook.md#upgrading-from-v010-to-v020"

// validateApplied compares what the database says ran with what this build
// would run. Every applied version must be known to the code and carry the
// checksum of the code's SQL; anything else means the schema is not the one
// the code expects, and the runner — which skips applied versions — would
// never notice on its own.
func validateApplied(registry []migrationEntry, applied map[string]*string) []error {
	known := make(map[string]migration.Migration, len(registry))
	for _, m := range registry {
		known[m.Version] = m.SQL
	}
	versions := make([]string, 0, len(applied))
	for v := range applied {
		versions = append(versions, v)
	}
	sort.Strings(versions)

	var problems []error
	var legacy []string
	for _, v := range versions {
		stored := applied[v]
		m, ok := known[v]
		switch {
		case !ok:
			problems = append(problems, fmt.Errorf(
				"migration %s is recorded as applied but this build does not know it: the database was migrated by a newer or different build; run that build, or point this one at a database it created", v))
		case stored == nil:
			legacy = append(legacy, v)
		case *stored != m.Checksum():
			problems = append(problems, fmt.Errorf(
				"migration %s was applied with different SQL (stored checksum %s, code %s): its migration file was edited after it ran. In development, reset the database. Once migrations are frozen (from v0.2.0), revert the edit and ship the change as a new forward migration", v, *stored, m.Checksum()))
		}
	}
	if len(legacy) > 0 {
		// One message, not one per row: every row of such a database is NULL.
		problems = append(problems, fmt.Errorf(
			"%d applied migration(s) have no checksum (first: %s): this database was created by v0.1.0 or an earlier build of main, whose migrations were since edited in place. v0.2.0 requires a fresh database; see %s", len(legacy), legacy[0], upgradeNotes))
	}
	return problems
}

func recordMigration(db *gorm.DB, version, checksum string) error {
	if err := db.Exec("INSERT INTO schema_migrations (version, checksum) VALUES (?, ?)", version, checksum).Error; err != nil {
		return fmt.Errorf("migration: record %s in schema_migrations: %w", version, err)
	}
	return nil
}
