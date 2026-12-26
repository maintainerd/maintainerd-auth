package authn

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterRequestDto_Validate(t *testing.T) {
	tests := []struct {
		name    string
		dto     RegisterRequestDTO
		wantErr bool
	}{
		{
			name:    "valid minimal",
			dto:     RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "SecurePass1!"},
			wantErr: false,
		},
		{
			name:    "valid with email",
			dto:     RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "SecurePass1!", Email: strPtr("john@example.com")},
			wantErr: false,
		},
		{
			name:    "missing username",
			dto:     RegisterRequestDTO{Fullname: "John Doe", Password: "SecurePass1!"},
			wantErr: true,
		},
		{
			name:    "missing fullname",
			dto:     RegisterRequestDTO{Username: "johndoe", Password: "SecurePass1!"},
			wantErr: false,
		},
		{
			name:    "missing password",
			dto:     RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe"},
			wantErr: true,
		},
		{
			name:    "password too short",
			dto:     RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "short"},
			wantErr: true,
		},
		{
			name:    "invalid email",
			dto:     RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "SecurePass1!", Email: strPtr("not-an-email")},
			wantErr: true,
		},
		{
			name:    "somebody else's email as the username is rejected",
			dto:     RegisterRequestDTO{Username: "alice@corp.com", Fullname: "Mallory", Password: "SecurePass1!", Email: strPtr("mallory@corp.com")},
			wantErr: true,
		},
		{
			name:    "an email as the username of an account with no email is rejected",
			dto:     RegisterRequestDTO{Username: "alice@corp.com", Fullname: "Mallory", Password: "SecurePass1!"},
			wantErr: true,
		},
		{
			name: "the account's own email as the username is allowed (IDP-051)",
			dto:  RegisterRequestDTO{Username: "Alice@corp.com", Fullname: "Alice", Password: "SecurePass1!", Email: strPtr("alice@corp.com")},
		},
		{
			name:    "username containing a bare @ rejected",
			dto:     RegisterRequestDTO{Username: "al@ice", Fullname: "Mallory", Password: "SecurePass1!"},
			wantErr: true,
		},
		{
			name:    "dot underscore and hyphen remain allowed",
			dto:     RegisterRequestDTO{Username: "john.doe_1-x", Fullname: "John Doe", Password: "SecurePass1!"},
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.dto
			err := d.Validate()
			if tc.wantErr {
				require.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestRegisterQueryDto_Validate(t *testing.T) {
	tests := []struct {
		name    string
		dto     RegisterQueryDTO
		wantErr bool
	}{
		{name: "valid", dto: RegisterQueryDTO{ClientID: "c1", TenantID: "p1"}, wantErr: false},
		{name: "empty client_id ok", dto: RegisterQueryDTO{TenantID: "p1"}, wantErr: false},
		{name: "empty tenant_id ok", dto: RegisterQueryDTO{ClientID: "c1"}, wantErr: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.dto
			err := d.Validate()
			if tc.wantErr {
				require.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestRegisterInviteQueryDto_Validate(t *testing.T) {
	valid := RegisterInviteQueryDTO{
		ClientID:    "c1",
		TenantID:    "p1",
		InviteToken: "token123",
		Expires:     "1700000000",
		Sig:         "abc123sig",
	}

	t.Run("valid", func(t *testing.T) {
		d := valid
		assert.NoError(t, d.Validate())
	})

	t.Run("missing client_id (now optional, ok)", func(t *testing.T) {
		d := valid
		d.ClientID = ""
		assert.NoError(t, d.Validate())
	})

	t.Run("missing tenant_id (optional, ok)", func(t *testing.T) {
		d := valid
		d.TenantID = ""
		assert.NoError(t, d.Validate())
	})

	t.Run("missing invite_token", func(t *testing.T) {
		d := valid
		d.InviteToken = ""
		require.Error(t, d.Validate())
	})

	t.Run("missing sig is rejected", func(t *testing.T) {
		d := valid
		d.Sig = ""
		require.Error(t, d.Validate())
	})
}

func TestRegisterRequestDto_Validate_WithPhone(t *testing.T) {
	t.Run("valid phone", func(t *testing.T) {
		d := RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "SecurePass1!", Phone: strPtr("+12125551234")}
		assert.NoError(t, d.Validate())
	})

	t.Run("invalid phone", func(t *testing.T) {
		d := RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "SecurePass1!", Phone: strPtr("not-a-phone")}
		require.Error(t, d.Validate())
	})
}

func TestRegisterRequestDto_ValidateForRegistration(t *testing.T) {
	t.Run("valid passes strength check", func(t *testing.T) {
		d := RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "SecurePass1!"}
		assert.NoError(t, d.ValidateForRegistration())
	})

	t.Run("base validation error propagates", func(t *testing.T) {
		d := RegisterRequestDTO{Username: "", Fullname: "John Doe", Password: "SecurePass1!"}
		require.Error(t, d.ValidateForRegistration())
	})

	// The DTO validates SHAPE only. Password strength is the tenant's policy, applied
	// in the service layer — the DTO used to apply a hardcoded composition policy
	// that silently overrode whatever the tenant had configured.
	t.Run("a weak but well-formed password passes the DTO", func(t *testing.T) {
		d := RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "password1"}
		require.NoError(t, d.ValidateForRegistration(),
			"strength belongs to the tenant policy in the service layer, not to the DTO")
	})

	t.Run("the DTO still enforces the absolute length bounds", func(t *testing.T) {
		short := RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "short"}
		require.Error(t, short.ValidateForRegistration())

		long := RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: strings.Repeat("a", 129)}
		require.Error(t, long.ValidateForRegistration())
	})
}

func TestRegisterRequestDto_Validate_MaxLengths(t *testing.T) {
	base := RegisterRequestDTO{Username: "johndoe", Fullname: "John Doe", Password: "SecurePass1!"}

	t.Run("username too long", func(t *testing.T) {
		d := base
		d.Username = strings.Repeat("x", 256)
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Username")
	})

	t.Run("fullname too long", func(t *testing.T) {
		d := base
		d.Fullname = strings.Repeat("x", 256)
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Fullname")
	})

	t.Run("password too long", func(t *testing.T) {
		d := base
		d.Password = strings.Repeat("x", 129)
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Password")
	})
}

func TestRegisterQueryDto_Validate_MaxLengths(t *testing.T) {
	t.Run("client_id too long", func(t *testing.T) {
		d := RegisterQueryDTO{ClientID: strings.Repeat("x", 256), TenantID: "p1"}
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Client ID")
	})

	t.Run("tenant_id too long", func(t *testing.T) {
		d := RegisterQueryDTO{ClientID: "c1", TenantID: strings.Repeat("x", 256)}
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Tenant ID")
	})
}

func TestRegisterInviteQueryDto_Validate_MaxLengths(t *testing.T) {
	valid := RegisterInviteQueryDTO{
		ClientID: "c1", TenantID: "p1", InviteToken: "token", Expires: "1", Sig: "sig",
	}

	t.Run("invite_token too long", func(t *testing.T) {
		d := valid
		d.InviteToken = strings.Repeat("x", 501)
		require.Error(t, d.Validate())
	})

	t.Run("expires too long", func(t *testing.T) {
		d := valid
		d.Expires = strings.Repeat("x", 51)
		require.Error(t, d.Validate())
	})

	t.Run("sig too long", func(t *testing.T) {
		d := valid
		d.Sig = strings.Repeat("x", 501)
		require.Error(t, d.Validate())
	})
}

// AUN-023: the username is optional when an email identifies the person, and
// may be that same email (IDP-051).
func TestRegisterRequestDto_Validate_UsernameOptionalWithEmail(t *testing.T) {
	d := RegisterRequestDTO{Password: "SecurePass1!", Email: strPtr("x@e2e.test")}
	assert.NoError(t, d.Validate())

	d = RegisterRequestDTO{Password: "SecurePass1!", Email: strPtr("")}
	assert.Error(t, d.Validate(), "neither a username nor an email")

	d = RegisterRequestDTO{Username: "x@e2e.test", Password: "SecurePass1!", Email: strPtr("x@e2e.test")}
	assert.NoError(t, d.Validate())
}

func TestRegisterInviteRequestDto_Validate(t *testing.T) {
	for name, tc := range map[string]struct {
		dto     RegisterInviteRequestDTO
		wantErr bool
	}{
		"no username":     {RegisterInviteRequestDTO{Password: "SecurePass1!"}, false},
		"valid username":  {RegisterInviteRequestDTO{Username: "jane.doe", Password: "SecurePass1!"}, false},
		"email username":  {RegisterInviteRequestDTO{Username: "jane@e2e.test", Password: "SecurePass1!"}, false},
		"long username":   {RegisterInviteRequestDTO{Username: strings.Repeat("a", 256), Password: "SecurePass1!"}, true},
		"missing passwd":  {RegisterInviteRequestDTO{Username: "jane"}, true},
		"too long passwd": {RegisterInviteRequestDTO{Password: strings.Repeat("a", 129)}, true},
	} {
		t.Run(name, func(t *testing.T) {
			err := tc.dto.Validate()
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
