package authn

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestForgotPasswordService_SendPasswordResetEmail(t *testing.T) {
	cases := []struct {
		name         string
		setupClient  func(*mockClientRepo)
		expectCommit bool
		wantErr      bool
	}{
		{
			name: "client findDefault error - returns error",
			setupClient: func(c *mockClientRepo) {
				c.findSystemFn = func() (*Client, error) { return nil, errors.New("db error") }
			},
			expectCommit: false,
			wantErr:      true,
		},
		{
			name: "user not found - returns success (security masking)",
			setupClient: func(c *mockClientRepo) {
				c.findSystemFn = func() (*Client, error) { return buildActiveClient(), nil }
			},
			expectCommit: true,
			wantErr:      false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gormDB, mock := newMockGormDB(t)
			mock.ExpectBegin()
			if tc.expectCommit {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}

			clientRepo := &mockClientRepo{}
			tc.setupClient(clientRepo)

			svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: &mockUserRepo{}, UserTokenRepo: &mockUserTokenRepo{}, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: &mockEmailTemplateRepo{}, Mailer: nil})
			resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, false)

			if tc.wantErr {
				require.Error(t, err)
				assert.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.True(t, resp.Success)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestForgotPasswordService_SendPasswordResetEmail_ClientIDAndProviderID(t *testing.T) {
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientID := "my-client"
	providerID := "my-provider"
	clientRepo := &mockClientRepo{
		findByClientIDAndIdentityProviderFn: func(cid, pid string) (*Client, error) {
			assert.Equal(t, clientID, cid)
			assert.Equal(t, providerID, pid)
			return buildActiveClient(), nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: &mockUserRepo{}, UserTokenRepo: &mockUserTokenRepo{}, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: &mockEmailTemplateRepo{}, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", &clientID, &providerID, false)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestForgotPasswordService_SendPasswordResetEmail_FindByEmailError(t *testing.T) {
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) { return nil, errors.New("db err") },
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: &mockUserTokenRepo{}, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: &mockEmailTemplateRepo{}, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, false)
	// FindByEmail error returns nil (security masking), user stays nil so no email sent
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

// AUN-028: an account that is not active gets no credential mail and the
// caller is answered exactly as for an unknown address.
func TestForgotPasswordService_SendPasswordResetEmail_NotActiveSendsNothing(t *testing.T) {
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	for _, status := range []string{shared.StatusInactive, shared.StatusSuspended, shared.StatusPending} {
		t.Run(status, func(t *testing.T) {
			sent := 0
			origSendEmail := email.SendEmail
			defer func() { email.SendEmail = origSendEmail }()
			email.SendEmail = func(_ context.Context, _ *email.Mailer, _ email.SendEmailParams) error { sent++; return nil }

			gormDB, mock := newMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectCommit()

			tokens := &mockUserTokenRepo{}
			svc := NewForgotPasswordService(ForgotPasswordServiceDeps{
				DB: gormDB,
				UserRepo: &mockUserRepo{findByEmailFn: func(_ string) (*User, error) {
					return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: status}, nil
				}},
				UserTokenRepo: tokens,
				ClientRepo:    &mockClientRepo{findSystemFn: func() (*Client, error) { return buildActiveClient(), nil }},
				EmailTemplateRepo: &mockEmailTemplateRepo{findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
					return &branding.EmailTemplate{Subject: "Reset", BodyHTML: `<a href="{{.ResetURL}}">R</a>`}, nil
				}},
				Mailer: &email.Mailer{},
			})
			resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.True(t, resp.Success)
			assert.Zero(t, sent, "no reset mail for a %s account", status)
		})
	}
}

func TestForgotPasswordService_SendPasswordResetEmail_FindTokensError(t *testing.T) {
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
			return nil, errors.New("token db err")
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: &mockEmailTemplateRepo{}, Mailer: nil})
	_, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "find existing tokens")
}

func TestForgotPasswordService_SendPasswordResetEmail_RevokeTokenError(t *testing.T) {
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	tokenUUID := uuid.New()
	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
			return []UserToken{{UserTokenUUID: tokenUUID}}, nil
		},
		revokeByUUIDFn: func(_ uuid.UUID) error { return errors.New("revoke err") },
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: &mockEmailTemplateRepo{}, Mailer: nil})
	_, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "revoke existing token")
}

func TestForgotPasswordService_SendPasswordResetEmail_CreateTokenError(t *testing.T) {
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
			return nil, nil
		},
		createFn: func(_ *UserToken) (*UserToken, error) { return nil, errors.New("create err") },
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: &mockEmailTemplateRepo{}, Mailer: nil})
	_, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "create reset token")
}

func TestForgotPasswordService_SendPasswordResetEmail_FullPath(t *testing.T) {
	// Full success path: user found, active, tokens revoked, new token created, email sent
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	// Save original values and restore
	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	origAccountHostname := config.AppFrontendIdentityHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
		config.AppFrontendIdentityHostname = origAccountHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"
	config.AppFrontendIdentityHostname = "https://account.example.com"

	// Mock SendEmail to capture the call
	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()
	var emailSent bool
	email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error {
		emailSent = true
		assert.Equal(t, "user@example.com", p.To)
		assert.Contains(t, p.BodyHTML, "https://auth.example.com/reset-password")
		return nil
	}

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
			return nil, nil
		},
	}
	bodyPlain := "Reset: {{.ResetURL}}"
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:   "Password Reset",
				BodyHTML:  `<a href="{{.ResetURL}}">Reset</a> <img src="{{.LogoURL}}"/>`,
				BodyPlain: &bodyPlain,
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
	assert.True(t, emailSent)
}

func TestForgotPasswordService_SendPasswordResetEmail_ExternalURL(t *testing.T) {
	// Test the isInternal=false path → uses AppFrontendIdentityHostname
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAccountHostname := config.AppFrontendIdentityHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendIdentityHostname = origAccountHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendIdentityHostname = "https://account.example.com"

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()
	email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error {
		assert.Contains(t, p.BodyHTML, "https://account.example.com/reset-password")
		return nil
	}

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
	}
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:  "Password Reset",
				BodyHTML: `<a href="{{.ResetURL}}">Reset</a>`,
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, false)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestForgotPasswordService_SendPasswordResetEmail_EmailSendError(t *testing.T) {
	// Email send failure is logged but doesn't cause error response
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()
	email.SendEmail = func(_ context.Context, _ *email.Mailer, _ email.SendEmailParams) error {
		return errors.New("smtp failure")
	}

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
	}
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:  "Password Reset",
				BodyHTML: `<a href="{{.ResetURL}}">Reset</a>`,
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err) // email failure is silently logged
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestForgotPasswordService_SendPasswordResetEmail_TemplateError(t *testing.T) {
	// Template fetch error from sendPasswordResetEmail is logged silently
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()
	email.SendEmail = func(_ context.Context, _ *email.Mailer, _ email.SendEmailParams) error { return nil }

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
	}
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return nil, errors.New("template not found")
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err) // template error is logged silently
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestForgotPasswordService_SendPasswordResetEmail_HTMLParseError(t *testing.T) {
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
	}
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:  "Reset",
				BodyHTML: `{{.InvalidSyntax`, // bad template
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err) // error is logged silently
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestForgotPasswordService_SendPasswordResetEmail_PlainParseError(t *testing.T) {
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
	}
	badPlain := `{{.InvalidSyntax`
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:   "Reset",
				BodyHTML:  `<a href="{{.ResetURL}}">Reset</a>`,
				BodyPlain: &badPlain,
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err) // error is logged silently
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestForgotPasswordService_SendPasswordResetEmail_HTMLExecuteError(t *testing.T) {
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
	}
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:  "Reset",
				BodyHTML: `{{call .ResetURL}}`, // parses ok, fails on Execute
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err) // error is logged silently
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestForgotPasswordService_SendPasswordResetEmail_PlainExecuteError(t *testing.T) {
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
	}
	badPlain := `{{call .ResetURL}}` // parses ok, fails on Execute
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:   "Reset",
				BodyHTML:  `<a href="{{.ResetURL}}">Reset</a>`,
				BodyPlain: &badPlain,
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err) // error is logged silently
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestGenerateSecureToken(t *testing.T) {
	token := generateSecureToken(32)
	assert.Len(t, token, 64) // hex encoding doubles the length
	token2 := generateSecureToken(32)
	assert.NotEqual(t, token, token2)
}

func TestForgotPasswordService_SendPasswordResetEmail_WithExistingTokens(t *testing.T) {
	// Tests the path where existing tokens are found and revoked
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()
	email.SendEmail = func(_ context.Context, _ *email.Mailer, _ email.SendEmailParams) error { return nil }

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	token1UUID := uuid.New()
	token2UUID := uuid.New()
	var revokedUUIDs []uuid.UUID
	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
			return []UserToken{
				{UserTokenUUID: token1UUID},
				{UserTokenUUID: token2UUID},
			}, nil
		},
		revokeByUUIDFn: func(id uuid.UUID) error {
			revokedUUIDs = append(revokedUUIDs, id)
			return nil
		},
	}
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:  "Reset",
				BodyHTML: `<a href="{{.ResetURL}}">Reset</a>`,
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
	assert.Equal(t, 2, len(revokedUUIDs))
	assert.Contains(t, revokedUUIDs, token1UUID)
	assert.Contains(t, revokedUUIDs, token2UUID)
}

func TestForgotPasswordService_SendPasswordResetEmail_NonSystemTenantURL(t *testing.T) {
	// Verifies that a non-system (regular) tenant gets a subdomain-based URL,
	// NOT the bare system host. This mirrors the magic-link URL pattern.
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")

	origAppPublicHostname := config.AppPublicHostname
	origConsoleHostname := config.AppFrontendConsoleHostname
	origIdentityHostname := config.AppFrontendIdentityHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origConsoleHostname
		config.AppFrontendIdentityHostname = origIdentityHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://console.auth.example.com"
	config.AppFrontendIdentityHostname = "https://identity.auth.example.com"

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()

	nonSystemTenant := &Tenant{TenantID: 2, Name: "acme", IsSystem: false}
	nonSystemIDP := &IdentityProvider{
		IdentityProviderID: 2,
		TenantID:           2,
		Name:               "acme-idp",
		Provider:           shared.IDPProviderMaintainerd,
		ProviderType:       shared.IDPTypeSystem,
		Identifier:         "acme-idp",
		Status:             shared.StatusActive,
		Tenant:             nonSystemTenant,
	}
	nonSystemClient := &Client{
		ClientID:         2,
		TenantID:         2,
		Name:             "acme-client",
		Domain:           strPtr("https://acme.example.com"),
		Identifier:       strPtr("acme-client"),
		Status:           shared.StatusActive,
		IdentityProvider: nonSystemIDP,
	}

	t.Run("internal console URL includes tenant subdomain", func(t *testing.T) {
		email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error {
			assert.Contains(t, p.BodyHTML, "https://acme.console.auth.example.com/reset-password")
			return nil
		}

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		clientRepo := &mockClientRepo{
			findSystemFn: func() (*Client, error) { return nonSystemClient, nil },
		}
		userRepo := &mockUserRepo{
			findByEmailFn: func(_ string) (*User, error) {
				return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@acme.com", Status: shared.StatusActive}, nil
			},
		}
		tokenRepo := &mockUserTokenRepo{
			findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
		}
		emailTemplateRepo := &mockEmailTemplateRepo{
			findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
				return &branding.EmailTemplate{Subject: "Reset", BodyHTML: `<a href="{{.ResetURL}}">R</a>`}, nil
			},
		}

		svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
		resp, err := svc.SendPasswordResetEmail(context.Background(), "user@acme.com", nil, nil, true)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.Success)
	})

	t.Run("external identity URL includes tenant subdomain", func(t *testing.T) {
		email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error {
			assert.Contains(t, p.BodyHTML, "https://acme.identity.auth.example.com/reset-password")
			return nil
		}

		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		clientRepo := &mockClientRepo{
			findSystemFn: func() (*Client, error) { return nonSystemClient, nil },
		}
		userRepo := &mockUserRepo{
			findByEmailFn: func(_ string) (*User, error) {
				return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@acme.com", Status: shared.StatusActive}, nil
			},
		}
		tokenRepo := &mockUserTokenRepo{
			findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
		}
		emailTemplateRepo := &mockEmailTemplateRepo{
			findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
				return &branding.EmailTemplate{Subject: "Reset", BodyHTML: `<a href="{{.ResetURL}}">R</a>`}, nil
			},
		}

		svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
		resp, err := svc.SendPasswordResetEmail(context.Background(), "user@acme.com", nil, nil, false)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.Success)
	})
}

func TestForgotPasswordService_SendPasswordResetEmail_GenerateSignedURLError(t *testing.T) {
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	origGenerateSignedURL := signedurl.GenerateSignedURL
	defer func() { signedurl.GenerateSignedURL = origGenerateSignedURL }()
	signedurl.GenerateSignedURL = func(_, _ string, _ map[string]string, _ time.Duration) (string, error) {
		return "", errors.New("signed url failure")
	}

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
	}
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:  "Password Reset",
				BodyHTML: `<a href="{{.ResetURL}}">Reset</a>`,
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}

func TestForgotPasswordService_SendPasswordResetEmail_ConvertToFrontendURLError(t *testing.T) {
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")
	// cleanup handled by TestMain

	origAppPublicHostname := config.AppPublicHostname
	origAuthHostname := config.AppFrontendConsoleHostname
	defer func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origAuthHostname
	}()
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	origConvertToFrontendURL := signedurl.ConvertToFrontendURL
	defer func() { signedurl.ConvertToFrontendURL = origConvertToFrontendURL }()
	signedurl.ConvertToFrontendURL = func(_, _ string) (string, error) {
		return "", errors.New("frontend url failure")
	}

	origSendEmail := email.SendEmail
	defer func() { email.SendEmail = origSendEmail }()
	email.SendEmail = func(_ context.Context, _ *email.Mailer, _ email.SendEmailParams) error { return nil }

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	clientRepo := &mockClientRepo{
		findSystemFn: func() (*Client, error) { return buildActiveClient(), nil },
	}
	userRepo := &mockUserRepo{
		findByEmailFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
		},
	}
	tokenRepo := &mockUserTokenRepo{
		findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) { return nil, nil },
	}
	emailTemplateRepo := &mockEmailTemplateRepo{
		findByNameFn: func(_ string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{
				Subject:  "Password Reset",
				BodyHTML: `<a href="{{.ResetURL}}">Reset</a>`,
			}, nil
		},
	}

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: userRepo, UserTokenRepo: tokenRepo, ClientRepo: clientRepo, Tenants: nil, EmailTemplateRepo: emailTemplateRepo, Mailer: nil})
	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}
