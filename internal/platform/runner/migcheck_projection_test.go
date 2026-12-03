package runner_test

import (
	"reflect"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/federation"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/maintainerd/maintainerd-auth/internal/invite"
	"github.com/maintainerd/maintainerd-auth/internal/mfa"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
)

// projectionDebt lists projections that still fail the checks below, each owned
// by an open ticket. Remove an entry when its fix lands; never add one to
// silence a new failure.
var projectionDebt = map[string]string{}

// TestProjectionsMatchSchema maps every struct with a TableName() against the
// migrated schema (DAT-019, DAT-004): every mapped column must exist, and a
// struct on a soft-delete table must declare DeletedAt or GORM drops the
// deleted_at scope and soft-deleted rows leak back into live flows.
func TestProjectionsMatchSchema(t *testing.T) {
	db := freshMigratedDB(t)
	models := projectionModels()
	deletedAtType := reflect.TypeOf(gorm.DeletedAt{})
	for _, m := range models {
		name := strings.TrimPrefix(reflect.TypeOf(m).String(), "*")
		s, err := schema.Parse(m, &sync.Map{}, db.NamingStrategy)
		if err != nil {
			if projectionDebt[name+".parse"] == "" {
				t.Errorf("parse %s: %v", name, err)
			}
			continue
		}
		var cols []string
		if err := db.Raw(`SELECT column_name FROM information_schema.columns WHERE table_schema = 'public' AND table_name = ?`, s.Table).
			Scan(&cols).Error; err != nil || len(cols) == 0 {
			t.Errorf("%s: table %q not found (%v)", name, s.Table, err)
			continue
		}
		have := map[string]bool{}
		for _, c := range cols {
			have[c] = true
		}
		for _, f := range s.Fields {
			// Read-only (`->`) fields are filled by a join, not stored here.
			if f.DBName == "" || (!f.Creatable && !f.Updatable) {
				continue
			}
			if !have[f.DBName] && projectionDebt[name+"."+f.DBName] == "" {
				t.Errorf("%s maps %s.%s, which does not exist", name, s.Table, f.DBName)
			}
		}
		if have["deleted_at"] && projectionDebt[name+".DeletedAt"] == "" {
			ok := false
			for _, f := range s.Fields {
				ok = ok || f.FieldType == deletedAtType
			}
			if !ok {
				t.Errorf("%s maps soft-delete table %s without DeletedAt", name, s.Table)
			}
		}
	}
}

// projectionModels is every struct with a TableName() outside tests.
func projectionModels() []any {
	return []any{
		&auditlog.ManagementAuditLog{},
		&authevent.AuthEvent{},
		&authn.AccountLinkRequest{},
		&authn.Client{},
		&authn.ClientIdentityProvider{},
		&authn.IdentityProvider{},
		&authn.Invite{},
		&authn.Role{},
		&authn.Tenant{},
		&authn.User{},
		&authn.UserIdentity{},
		&authn.UserLockout{},
		&authn.UserRole{},
		&authn.UserSession{},
		&authn.UserToken{},
		&branding.Branding{},
		&branding.EmailTemplate{},
		&branding.SMSTemplate{},
		&client.API{},
		&client.Branding{},
		&client.Client{},
		&client.ClientAPI{},
		&client.ClientIdentityProvider{},
		&client.ClientPermission{},
		&client.ClientRole{},
		&client.ClientURI{},
		&client.IdentityProvider{},
		&client.Permission{},
		&client.Role{},
		&client.Tenant{},
		&client.User{},
		&client.UserIdentity{},
		&event.EventRoute{},
		&event.EventType{},
		&event.Outbox{},
		&event.TenantEventType{},
		&federation.Client{},
		&federation.WorkloadIdentityFederation{},
		&iam.API{},
		&iam.Client{},
		&iam.Permission{},
		&iam.Policy{},
		&iam.PolicyVersionHistory{},
		&iam.Role{},
		&iam.RolePermission{},
		&iam.Service{},
		&iam.ServicePolicy{},
		&iam.Tenant{},
		&iam.User{},
		&iam.UserIdentity{},
		&iam.UserRole{},
		&iam.UserToken{},
		&idp.Branding{},
		&idp.Client{},
		&idp.ClientURI{},
		&idp.IdentityProvider{},
		&idp.IdentityProviderAllowedAudience{},
		&idp.IdentityProviderEmailDomain{},
		&idp.RegistrationFlow{},
		&idp.RegistrationFlowRole{},
		&idp.Role{},
		&idp.Tenant{},
		&idp.User{},
		&idp.UserIdentity{},
		&idp.UserRole{},
		&invite.Client{},
		&invite.IdentityProvider{},
		&invite.Invite{},
		&invite.RegistrationFlow{},
		&invite.Role{},
		&invite.TenantRecord{},
		&mfa.User{},
		&mfa.UserMFABackupCode{},
		&mfa.UserMFAEmail{},
		&mfa.UserMFAPhone{},
		&mfa.UserMFATOTPSecret{},
		&mfa.UserMFAWebAuthnCredential{},
		&mfa.WebAuthnChallenge{},
		&notifier.EmailConfig{},
		&notifier.SMSConfig{},
		&notifier.UserOTP{},
		&oauth.API{},
		&oauth.Client{},
		&oauth.ClientAPI{},
		&oauth.ClientIdentityProvider{},
		&oauth.ClientURI{},
		&oauth.IdentityProvider{},
		&oauth.OAuthAuthorizationCode{},
		&oauth.OAuthAuthorizeRequest{},
		&oauth.OAuthBrokerSession{},
		&oauth.OAuthCIBARequest{},
		&oauth.OAuthConsentChallenge{},
		&oauth.OAuthConsentGrant{},
		&oauth.OAuthDPoPNonce{},
		&oauth.OAuthDeviceCode{},
		&oauth.OAuthPARRequest{},
		&oauth.OAuthRefreshToken{},
		&oauth.OAuthTokenExchange{},
		&oauth.OAuthTokenRevocation{},
		&oauth.Service{},
		&oauth.SigningKey{},
		&oauth.Tenant{},
		&oauth.UserIdentity{},
		&secpolicy.IPRestrictionRule{},
		&secpolicy.SecuritySetting{},
		&secpolicy.SecuritySettingsAudit{},
		&seeder.Branding{},
		&tenant.Tenant{},
		&tenant.TenantMember{},
		&tenant.TenantSetting{},
		&user.Client{},
		&user.DataErasureRequest{},
		&user.IdentityProvider{},
		&user.Permission{},
		&user.Profile{},
		&user.ProfilePictureRecord{},
		&user.Role{},
		&user.RolePermission{},
		&user.Tenant{},
		&user.User{},
		&user.UserConsent{},
		&user.UserIdentity{},
		&user.UserMFABackupCode{},
		&user.UserPasswordHistory{},
		&user.UserRole{},
		&user.UserSetting{},
		&user.UserToken{},
		&user.UserTrustedDevice{},
		&webhook.DeliveryHistory{},
		&webhook.WebhookEndpoint{},
		&webhook.WebhookEndpointEvent{},
	}
}

// nullabilityAllowed lists the deliberate mismatches between a column's
// nullability and its Go field (DAT-017). A non-pointer string on a nullable
// column must carry `serializer:nullempty` (absent is NULL) or the column must
// be NOT NULL DEFAULT ”. Never add an entry to silence a new mismatch.
var nullabilityAllowed = map[string]string{
	// Tri-state request flags: nil means "use the column default" on create
	// (client/model_client.go documents each); the column itself is NOT NULL.
	"authn.Client.RequirePKCE":                       "tri-state create flag",
	"oauth.Client.RequirePKCE":                       "tri-state create flag",
	"client.Client.AllowRegistration":                "tri-state create flag",
	"client.Client.AllowMagicLink":                   "tri-state create flag",
	"client.Client.RequireConsent":                   "tri-state create flag",
	"client.Client.RequirePKCE":                      "tri-state create flag",
	"client.ClientIdentityProvider.Enabled":          "tri-state create flag",
	"federation.WorkloadIdentityFederation.IsActive": "tri-state create flag",
	// autoUpdateTime fills it on every write; the pointer is never written nil.
	"authn.UserToken.UpdatedAt": "autoUpdateTime",
	"user.UserToken.UpdatedAt":  "autoUpdateTime",
	// default:'' tag: nil inserts the column default and leaves it unchanged on
	// a struct Updates; the API carries an optional description.
	"iam.Policy.Description": "optional on update, default '' on create",
}

// TestProjectionNullabilityMatchesSchema fails when a nullable column is
// mapped to a non-pointer string (absent is written as ” by some paths and
// NULL by others), or a NOT NULL column to a pointer (DAT-017).
func TestProjectionNullabilityMatchesSchema(t *testing.T) {
	db := freshMigratedDB(t)
	for _, m := range projectionModels() {
		name := strings.TrimPrefix(reflect.TypeOf(m).String(), "*")
		s, err := schema.Parse(m, &sync.Map{}, db.NamingStrategy)
		if err != nil {
			continue // TestProjectionsMatchSchema reports parse failures
		}
		var rows []struct {
			ColumnName string
			IsNullable string
		}
		if err := db.Raw(`SELECT column_name, is_nullable FROM information_schema.columns WHERE table_schema = 'public' AND table_name = ?`, s.Table).
			Scan(&rows).Error; err != nil {
			t.Fatal(err)
		}
		nullable := map[string]bool{}
		for _, r := range rows {
			nullable[r.ColumnName] = r.IsNullable == "YES"
		}
		for _, f := range s.Fields {
			if f.DBName == "" || (!f.Creatable && !f.Updatable) {
				continue
			}
			isNullable, ok := nullable[f.DBName]
			if !ok {
				continue
			}
			key := name + "." + f.Name
			if nullabilityAllowed[key] != "" {
				continue
			}
			switch {
			case isNullable && f.FieldType.Kind() == reflect.String && f.TagSettings["SERIALIZER"] != "nullempty":
				t.Errorf("%s: nullable %s.%s mapped to a non-pointer string", key, s.Table, f.DBName)
			case !isNullable && f.FieldType.Kind() == reflect.Pointer:
				t.Errorf("%s: NOT NULL %s.%s mapped to a pointer", key, s.Table, f.DBName)
			}
		}
	}
}
