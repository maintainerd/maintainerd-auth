package authctx

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// UserContext is the cached/request auth context for an authenticated subject.
type UserContext struct {
	User     *AuthUser     `json:"user"`
	Tenant   *AuthTenant   `json:"tenant"`
	Provider *AuthProvider `json:"provider"`
	Client   *AuthClient   `json:"client"`
}

// AuthContext holds the authenticated principal and their associated tenant,
// identity provider, and client for request handling.
type AuthContext struct {
	User     *AuthUser
	Tenant   *AuthTenant
	Provider *AuthProvider
	Client   *AuthClient
}

// AuthProfile holds optional profile fields cached alongside the user context.
type AuthProfile struct {
	DisplayName *string `json:"display_name,omitempty"`
	FirstName   string  `json:"first_name,omitempty"`
	LastName    *string `json:"last_name,omitempty"`
	ProfileURL  *string `json:"profile_url,omitempty"`
	// The remaining OIDC standard claims (OAU-031): zoneinfo/locale come from
	// user_settings, the structured address from profiles.metadata.address.
	MiddleName *string        `json:"middle_name,omitempty"`
	Birthdate  *time.Time     `json:"birthdate,omitempty"`
	Gender     *string        `json:"gender,omitempty"`
	Zoneinfo   *string        `json:"zoneinfo,omitempty"`
	Locale     *string        `json:"locale,omitempty"`
	Address    map[string]any `json:"address,omitempty"`
}

// addressMembers are the OIDC address claim members (Core §5.1.1).
var addressMembers = []string{"formatted", "street_address", "locality", "region", "postal_code", "country"}

// ProfileAddress returns the OIDC address claim (Core §5.1.1) stored under
// profiles.metadata.address: an object keeps only its non-empty §5.1.1 string
// members, and a plain string becomes "formatted".
func ProfileAddress(metadata []byte) map[string]any {
	var m struct {
		Address any `json:"address"`
	}
	if len(metadata) == 0 || json.Unmarshal(metadata, &m) != nil {
		return nil
	}
	switch v := m.Address.(type) {
	case map[string]any:
		out := map[string]any{}
		for _, k := range addressMembers {
			if s, ok := v[k].(string); ok && s != "" {
				out[k] = s
			}
		}
		if len(out) > 0 {
			return out
		}
	case string:
		if v != "" {
			return map[string]any{"formatted": v}
		}
	}
	return nil
}

type AuthUser struct {
	UserID   int64     `json:"user_id"`
	UserUUID uuid.UUID `json:"user_uuid"`
	// TenantID is the account's home tenant. A context cached by an earlier
	// release has none.
	TenantID int64  `json:"tenant_id,omitempty"`
	Username string `json:"username,omitempty"`
	// Status is carried so every authenticated request can refuse a user who is
	// no longer active. Deactivating, suspending or soft-deleting an account has
	// to take effect on the next request — without this it only took effect when
	// the access token happened to expire, leaving a disabled account fully
	// usable for the remainder of its token lifetime.
	Status          string       `json:"status,omitempty"`
	Roles           []AuthRole   `json:"roles,omitempty"`
	Email           string       `json:"email,omitempty"`
	IsEmailVerified bool         `json:"is_email_verified,omitempty"`
	Phone           string       `json:"phone,omitempty"`
	IsPhoneVerified bool         `json:"is_phone_verified,omitempty"`
	Fullname        string       `json:"fullname,omitempty"`
	UpdatedAt       time.Time    `json:"updated_at,omitempty"`
	Profile         *AuthProfile `json:"profile,omitempty"`
}

type AuthRole struct {
	RoleID      int64            `json:"role_id"`
	RoleUUID    uuid.UUID        `json:"role_uuid"`
	Name        string           `json:"name"`
	Permissions []AuthPermission `json:"permissions,omitempty"`
}

type AuthPermission struct {
	PermissionID   int64     `json:"permission_id"`
	PermissionUUID uuid.UUID `json:"permission_uuid"`
	Name           string    `json:"name"`
}

type AuthTenant struct {
	TenantID    int64     `json:"tenant_id"`
	TenantUUID  uuid.UUID `json:"tenant_uuid"`
	Name        string    `json:"name"`
	DisplayName string    `json:"display_name"`
	Identifier  string    `json:"identifier"`
	// Status is the tenant's lifecycle status when the context was loaded.
	// UserContextMiddleware refuses a non-active tenant (MTN-003); a status
	// change bumps the tenant's cache generation, so a cached value is current.
	Status string `json:"status,omitempty"`
}

type AuthProvider struct {
	IdentityProviderID   int64     `json:"identity_provider_id"`
	IdentityProviderUUID uuid.UUID `json:"identity_provider_uuid"`
}

type AuthClient struct {
	ClientID   int64     `json:"client_id"`
	ClientUUID uuid.UUID `json:"client_uuid"`
	Identifier *string   `json:"identifier,omitempty"`
}
