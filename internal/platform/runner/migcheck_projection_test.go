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
var projectionDebt = map[string]string{
	"authn.Client.identity_provider_id":  "DAT-019 (authn fixer): clients has no identity_provider_id",
	"authn.Client.parse":                 "DAT-019 (authn fixer): ConnectedProviders relation has no valid foreign key",
	"authn.ClientIdentityProvider.parse": "DAT-019 (authn fixer): IdentityProvider relation has no valid foreign key",
	// Soft-delete scope missing (DAT-004). The oauth.ClientURI entry was fixed;
	// the rest sit in packages other fixers own or need their readers checked.
	"authn.IdentityProvider.DeletedAt":  "DAT-004 open",
	"authn.Invite.DeletedAt":            "DAT-004 open",
	"authn.Tenant.DeletedAt":            "DAT-004 open",
	"authn.User.DeletedAt":              "DAT-004 open",
	"client.API.DeletedAt":              "DAT-004 open",
	"client.Branding.DeletedAt":         "DAT-004 open",
	"client.IdentityProvider.DeletedAt": "DAT-004 open",
	"client.Tenant.DeletedAt":           "DAT-004 open",
	"client.User.DeletedAt":             "DAT-004 open",
	"iam.Client.DeletedAt":              "DAT-004 open",
	"iam.Tenant.DeletedAt":              "DAT-004 open",
	"iam.User.DeletedAt":                "DAT-004 open",
	"idp.Branding.DeletedAt":            "DAT-004 open",
	"idp.Client.DeletedAt":              "DAT-004 open",
	"idp.ClientURI.DeletedAt":           "DAT-004 open",
	"idp.Tenant.DeletedAt":              "DAT-004 open",
	"idp.User.DeletedAt":                "DAT-004 open",
	"invite.Client.DeletedAt":           "DAT-004 open",
	"invite.IdentityProvider.DeletedAt": "DAT-004 open",
	"invite.RegistrationFlow.DeletedAt": "DAT-004 open",
	"invite.TenantRecord.DeletedAt":     "DAT-004 open",
	"mfa.User.DeletedAt":                "DAT-004 open",
	"oauth.IdentityProvider.DeletedAt":  "DAT-004 open",
	"oauth.Service.DeletedAt":           "DAT-004 open",
	"oauth.Tenant.DeletedAt":            "DAT-004 open",
	"seeder.Branding.DeletedAt":         "DAT-004 open",
	"user.Client.DeletedAt":             "DAT-004 open",
	"user.IdentityProvider.DeletedAt":   "DAT-004 open",
	"user.Tenant.DeletedAt":             "DAT-004 open",
}

// TestProjectionsMatchSchema maps every struct with a TableName() against the
// migrated schema (DAT-019, DAT-004): every mapped column must exist, and a
// struct on a soft-delete table must declare DeletedAt or GORM drops the
// deleted_at scope and soft-deleted rows leak back into live flows.
func TestProjectionsMatchSchema(t *testing.T) {
	db := freshMigratedDB(t)
	models := []any{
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
