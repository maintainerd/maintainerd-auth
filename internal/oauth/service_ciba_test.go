package oauth

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// cibaMailSource answers with a template that shows only the link.
type cibaMailSource struct{}

func (cibaMailSource) ActiveConfig(context.Context, int64) (*email.Config, error) { return nil, nil }
func (cibaMailSource) SystemConfig(context.Context) (*email.Config, error)        { return nil, nil }
func (cibaMailSource) ActiveTemplate(context.Context, int64, string) (*email.StoredTemplate, error) {
	return &email.StoredTemplate{Subject: "s", BodyHTML: "{{.ApproveURL}}", BodyPlain: ptr.Ptr("{{.ApproveURL}}")}, nil
}

func newOAuthCIBASvc(
	db *gorm.DB,
	cibaRepo *mockOAuthCIBARepo,
	userRepo *mockUserRepo,
	authEventSvc *mockAuthEventService,
) OAuthCIBAService {
	return &oauthCIBAService{
		minter:           jwt.Minter{},
		db:               db,
		clientRepo:       &mockClientRepo{},
		audiences:        sqlAudiences{db: db},
		cibaRepo:         cibaRepo,
		userRepo:         userRepo,
		userIdentityRepo: reachableIdentityRepo(),
		authEventService: authEventSvc,
	}
}

type mockOAuthCIBARepo struct {
	unanswered          int64
	findCIBAReqByHashFn func(string) (*OAuthCIBARequest, error)
	createFn            func(*OAuthCIBARequest) (*OAuthCIBARequest, error)
	updateStatusFn      func(int64, string) error
	updateApprovalFn    func(int64, int64) error
	updateApprovalCtxFn func(int64, int64, string, []string) error
	updateLastPollAtFn  func(int64) error
	consumeApprovedFn   func(int64) error
}

func (m *mockOAuthCIBARepo) ConsumeApproved(_ context.Context, id int64) error {
	if m.consumeApprovedFn != nil {
		return m.consumeApprovedFn(id)
	}
	return nil
}

func (m *mockOAuthCIBARepo) FindByAuthReqIDHash(_ context.Context, hash string) (*OAuthCIBARequest, error) {
	if m.findCIBAReqByHashFn != nil {
		return m.findCIBAReqByHashFn(hash)
	}
	return nil, nil
}
func (m *mockOAuthCIBARepo) UpdateStatus(_ context.Context, id int64, status string) error {
	if m.updateStatusFn != nil {
		return m.updateStatusFn(id, status)
	}
	return nil
}
func (m *mockOAuthCIBARepo) UpdateApproval(_ context.Context, id int64, userID int64) error {
	if m.updateApprovalFn != nil {
		return m.updateApprovalFn(id, userID)
	}
	return nil
}
func (m *mockOAuthCIBARepo) UpdateApprovalContext(ctx context.Context, id int64, userID int64, acr string, amr []string) error {
	if m.updateApprovalCtxFn != nil {
		return m.updateApprovalCtxFn(id, userID, acr, amr)
	}
	return m.UpdateApproval(ctx, id, userID)
}
func (m *mockOAuthCIBARepo) CountUnanswered(context.Context, int64, int64, time.Time) (int64, error) {
	return m.unanswered, nil
}

func (m *mockOAuthCIBARepo) UpdateLastPollAt(_ context.Context, id int64) error {
	if m.updateLastPollAtFn != nil {
		return m.updateLastPollAtFn(id)
	}
	return nil
}
func (m *mockOAuthCIBARepo) MarkNotificationSent(_ context.Context, _ int64) error { return nil }
func (m *mockOAuthCIBARepo) DeleteExpired(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}
func (m *mockOAuthCIBARepo) Create(_ context.Context, e *OAuthCIBARequest) (*OAuthCIBARequest, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockOAuthCIBARepo) CreateOrUpdate(_ context.Context, e *OAuthCIBARequest) (*OAuthCIBARequest, error) {
	return e, nil
}
func (m *mockOAuthCIBARepo) FindAll(_ ...string) ([]OAuthCIBARequest, error) { return nil, nil }
func (m *mockOAuthCIBARepo) FindByUUID(_ any, _ ...string) (*OAuthCIBARequest, error) {
	return nil, nil
}
func (m *mockOAuthCIBARepo) FindByUUIDs(_ []string, _ ...string) ([]OAuthCIBARequest, error) {
	return nil, nil
}
func (m *mockOAuthCIBARepo) FindByID(_ any, _ ...string) (*OAuthCIBARequest, error) { return nil, nil }
func (m *mockOAuthCIBARepo) UpdateByUUID(_, _ any) (*OAuthCIBARequest, error)       { return nil, nil }
func (m *mockOAuthCIBARepo) UpdateByID(_, _ any) (*OAuthCIBARequest, error)         { return nil, nil }
func (m *mockOAuthCIBARepo) DeleteByUUID(_ any) error                               { return nil }
func (m *mockOAuthCIBARepo) DeleteByID(_ any) error                                 { return nil }
func (m *mockOAuthCIBARepo) Paginate(_ map[string]any, _, _ int, _ ...string) (*PaginationResult[OAuthCIBARequest], error) {
	return nil, nil
}

// expectCIBAClientLookup finds a client that authenticates with testM2MSecret: a
// public one may not start a backchannel request.
func expectCIBAClientLookup(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	rows := sqlmock.NewRows([]string{
		"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
		"client_type", "domain", "identifier", "secret_hash", "status",
		"is_default", "is_system", "token_endpoint_auth_method",
		"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
		"require_consent", "created_at", "updated_at",
	}).AddRow(
		10, uuid.New(), 1, int64(100), "test-client", "Test Client",
		"traditional", nil, "my-client", testM2MSecretHash(t), "active",
		false, false, TokenAuthMethodSecretBasic,
		pq.StringArray{"urn:openid:params:grant-type:ciba"}, pq.StringArray{ResponseTypeCode}, nil, nil,
		false, time.Now(), time.Now(),
	)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows(nil))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows(nil))
}

func expectCIBAClientNotFound(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnError(gorm.ErrRecordNotFound)
}

// ── TestOAuthCIBAService_Initiate ───────────────────────────────────────────

func TestOAuthCIBAService_Initiate(t *testing.T) {
	ctx := context.Background()

	t.Run("client not found", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientNotFound(mock)

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{}, &mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com"}, OAuthClientCredentials{ClientID: "unknown"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_client", oerr.Code)
	})

	t.Run("grant not allowed", func(t *testing.T) {
		db, mock := newMockDB(t)
		rows := sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
			"client_type", "domain", "identifier", "secret", "status",
			"is_default", "is_system", "token_endpoint_auth_method",
			"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
			"require_consent", "created_at", "updated_at",
		}).AddRow(
			10, uuid.New(), 1, int64(100), "test-client", "Test Client",
			"spa", nil, "my-client", nil, "active",
			false, false, "none",
			pq.StringArray{GrantTypeAuthorizationCode}, pq.StringArray{ResponseTypeCode}, nil, nil,
			false, time.Now(), time.Now(),
		)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows(nil))
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows(nil))

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{}, &mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "unauthorized_client", oerr.Code)
	})

	t.Run("empty login_hint", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{}, &mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Contains(t, oerr.Description, "login_hint")
	})

	t.Run("user repo error on login_hint lookup", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{},
			&mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) {
					return nil, errors.New("db error")
				},
			},
			&mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("user not found by login_hint", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{},
			&mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) {
					return nil, nil
				},
			},
			&mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		// OAU-009: CIBA Core 1.0 §13 error code.
		assert.Equal(t, "unknown_user_id", oerr.Code)
		assert.Equal(t, 400, oerr.StatusCode)
		assert.Contains(t, oerr.Description, "no user found")
	})

	t.Run("scope not allowed", func(t *testing.T) {
		db, mock := newMockDB(t)
		rows := sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
			"client_type", "domain", "identifier", "secret_hash", "status",
			"is_default", "is_system", "token_endpoint_auth_method",
			"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
			"require_consent", "allowed_scopes", "created_at", "updated_at",
		}).AddRow(
			10, uuid.New(), 1, int64(100), "test-client", "Test Client",
			"traditional", nil, "my-client", testM2MSecretHash(t), "active",
			false, false, TokenAuthMethodSecretBasic,
			pq.StringArray{"urn:openid:params:grant-type:ciba"}, pq.StringArray{ResponseTypeCode}, nil, nil,
			false, pq.StringArray{"openid"}, time.Now(), time.Now(),
		)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows(nil))
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows(nil))

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{},
			&mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) {
					return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com", Scope: "profile admin"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_scope", oerr.Code)
	})

	t.Run("repo create error", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				createFn: func(_ *OAuthCIBARequest) (*OAuthCIBARequest, error) {
					return nil, errors.New("db error")
				},
			},
			&mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) {
					return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("success", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{},
			&mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) {
					return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockAuthEventService{})

		result, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com", Scope: "openid"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.NotEmpty(t, result.AuthReqID)
		assert.Equal(t, 300, result.ExpiresIn)
		assert.Equal(t, 5, result.Interval)
	})

	t.Run("with binding_message", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		var capturedBinding *string
		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				createFn: func(r *OAuthCIBARequest) (*OAuthCIBARequest, error) {
					capturedBinding = r.BindingMessage
					return r, nil
				},
			},
			&mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) {
					return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockAuthEventService{})

		result, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{
			LoginHint:      "a@b.com",
			Scope:          "openid",
			BindingMessage: "confirm transaction 12345",
		}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.NotEmpty(t, result.AuthReqID)
		require.NotNil(t, capturedBinding)
		assert.Equal(t, "confirm transaction 12345", *capturedBinding)
	})

	// The email is the only way to answer, so it must lead to the request (OAU-050).
	t.Run("the email links to the request, a failed one does not stop it", func(t *testing.T) {
		orig := email.SendEmail
		defer func() { email.SendEmail = orig }()
		var sent email.SendEmailParams
		email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error {
			sent = p
			return errors.New("smtp down")
		}
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{},
			&mockUserRepo{findByEmailFn: func(string) (*User, error) { return &User{UserID: 1, Email: "a@b.com"}, nil }},
			&mockAuthEventService{})
		svc.(*oauthCIBAService).mailer = email.NewMailer(cibaMailSource{}, cibaMailSource{}, nil)

		result, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com", Scope: "openid"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		assert.Contains(t, sent.BodyPlain, "/ciba?auth_req_id="+result.AuthReqID)
	})

	t.Run("empty email skips notification", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{},
			&mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) {
					return &User{UserID: 1, UserUUID: uuid.New(), Email: ""}, nil
				},
			},
			&mockAuthEventService{})

		result, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "user@noemail.com", Scope: "openid"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.NotEmpty(t, result.AuthReqID)
	})

	t.Run("GenerateRandomString error", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		orig := crypto.GenerateRandomString
		defer func() { crypto.GenerateRandomString = orig }()
		crypto.GenerateRandomString = func(int) (string, error) { return "", errors.New("rand failure") }

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{},
			&mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) {
					return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockAuthEventService{})

		_, oerr := svc.Initiate(ctx, OAuthCIBARequestDTO{LoginHint: "a@b.com", Scope: "openid"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})
}

// ── TestOAuthCIBAService_ExchangeToken ──────────────────────────────────────

func TestOAuthCIBAService_ExchangeToken(t *testing.T) {
	ctx := context.Background()

	t.Run("client auth error", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientNotFound(mock)

		svc := newOAuthCIBASvc(db, &mockOAuthCIBARepo{}, &mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "unknown"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_client", oerr.Code)
	})

	t.Run("auth_req_id not found", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return nil, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return nil, errors.New("db error")
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("client mismatch", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            999,
						Status:              CIBAStatusPending,
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
		assert.Contains(t, oerr.Description, "does not belong")
	})

	t.Run("slow_down", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		lastPoll := time.Now().Add(-1 * time.Second)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						Status:              CIBAStatusPending,
						Interval:            5,
						LastPollAt:          &lastPoll,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "slow_down", oerr.Code)
	})

	t.Run("denied", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						Status:              CIBAStatusDenied,
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "access_denied", oerr.Code)
		assert.Equal(t, http.StatusBadRequest, oerr.StatusCode, "a token-endpoint error is 400 (CIBA Core §11)")
	})

	t.Run("expired status", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						ClientID:  10,
						Status:    CIBAStatusExpired,
						ExpiresAt: time.Now().Add(-1 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "expired_token", oerr.Code)
	})

	t.Run("approved with nil userID", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						UserID:              nil,
						Status:              CIBAStatusApproved,
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("user not found after approval", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		userID := int64(1)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						TenantID:            1,
						UserID:              &userID,
						Scope:               parseScopeFields("openid"),
						Status:              CIBAStatusApproved,
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return nil, nil
				},
			},
			&mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("expired", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						ClientID:  10,
						Status:    CIBAStatusPending,
						ExpiresAt: time.Now().Add(-1 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "expired_token", oerr.Code)
	})

	t.Run("authorization_pending", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						Status:              CIBAStatusPending,
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "authorization_pending", oerr.Code)
	})

	t.Run("denied", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						Status:              CIBAStatusDenied,
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "access_denied", oerr.Code)
		assert.Equal(t, http.StatusBadRequest, oerr.StatusCode, "a token-endpoint error is 400 (CIBA Core §11)")
	})

	t.Run("unexpected status", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						Status:              "unknown_status",
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			&mockUserRepo{}, &mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
		assert.Contains(t, oerr.Description, "already been used")
	})

	t.Run("success", func(t *testing.T) {
		initTestJWTKeysService(t)
		origHost := config.AppPublicHostname
		config.AppPublicHostname = "https://auth.example.com"
		defer func() { config.AppPublicHostname = origHost }()

		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		userID := int64(1)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						TenantID:            1,
						UserID:              &userID,
						Scope:               parseScopeFields("openid"),
						Status:              CIBAStatusApproved,
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
						Client: &Client{
							ClientUUID: uuid.New(),
							Identifier: ptr.Ptr("my-client"),
							IdentityProvider: &IdentityProvider{
								IdentityProviderUUID: uuid.New(),
							},
						},
					}, nil
				},
			},
			&mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockAuthEventService{})

		result, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		require.NotNil(t, result)
		assert.NotEmpty(t, result.AccessToken)
		// ARC-022: aud = the client, not the issuer, so resource servers accept it.
		assert.Equal(t, "my-client", accessTokenAudience(t, result.AccessToken))
		// OAU-009: the per-client identity sub, as the code grant issues, not the
		// user UUID that no user lookup resolves.
		assert.Equal(t, "identity-sub", accessTokenSubject(t, result.AccessToken))
		// TST-028: a resource server accepts it (own issuer, access type).
		claims := mintedAccessClaims(t, result.AccessToken)
		assert.Equal(t, "https://auth.example.com", claims["iss"])
		assert.Equal(t, "my-client", claims["client_id"])
		assert.Equal(t, "Bearer", result.TokenType)
		assert.Equal(t, "openid", result.Scope)
	})

	// An auth_req_id is single-use (CIBA Core §10.2). The record used to be left
	// approved after issuance, so the same auth_req_id minted a fresh access token
	// on every poll — the device flow already closed this with ConsumeApproved.
	t.Run("an already-redeemed auth_req_id mints no second token", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		userID := int64(1)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						TenantID:            1,
						UserID:              &userID,
						Scope:               parseScopeFields("openid"),
						Status:              CIBAStatusApproved,
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
						Client:              &Client{ClientUUID: uuid.New(), Identifier: ptr.Ptr("my-client")},
					}, nil
				},
				consumeApprovedFn: func(int64) error {
					return apperror.NewConflict("CIBA request already redeemed")
				},
			},
			&mockUserRepo{},
			&mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
		assert.Contains(t, oerr.Description, "already been redeemed")
	})

	t.Run("JWT generation error", func(t *testing.T) {
		jwt.ResetJWTKeys()

		db, mock := newMockDB(t)
		expectCIBAClientLookup(t, mock)
		userID := int64(1)

		svc := newOAuthCIBASvc(db,
			&mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						ClientID:            10,
						TenantID:            1,
						UserID:              &userID,
						Scope:               parseScopeFields("openid"),
						Status:              CIBAStatusApproved,
						Interval:            5,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
						Client: &Client{
							ClientUUID: uuid.New(),
							Identifier: ptr.Ptr("my-client"),
							IdentityProvider: &IdentityProvider{
								IdentityProviderUUID: uuid.New(),
							},
						},
					}, nil
				},
			},
			&mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockAuthEventService{})

		_, oerr := svc.ExchangeToken(ctx, OAuthCIBATokenRequestDTO{AuthReqID: "xxxx"}, OAuthClientCredentials{ClientID: "my-client", ClientSecret: testM2MSecret})
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})
}

// ── TestOAuthCIBAService_ApproveRequest ─────────────────────────────────────

func TestOAuthCIBAService_ApproveRequest(t *testing.T) {
	ctx := context.Background()

	t.Run("not found", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter:           jwt.Minter{},
			db:               db,
			cibaRepo:         &mockOAuthCIBARepo{},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.ApproveRequest(ctx, "xxxx", 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
		assert.Contains(t, oerr.Description, "not found")
	})

	t.Run("repo error", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return nil, errors.New("db error")
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.ApproveRequest(ctx, "xxxx", 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("already processed (expired)", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						Status:              CIBAStatusPending,
						ExpiresAt:           time.Now().Add(-1 * time.Minute),
					}, nil
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.ApproveRequest(ctx, "xxxx", 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
		assert.Contains(t, oerr.Description, "expired")
	})

	t.Run("success", func(t *testing.T) {
		db, _ := newMockDB(t)
		var approvedID int64
		var approvedUser int64

		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						TenantID:            1,
						UserID:              testInt64Ptr(42),
						Status:              CIBAStatusPending,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
				updateApprovalFn: func(id int64, userID int64) error {
					approvedID = id
					approvedUser = userID
					return nil
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.ApproveRequest(ctx, "xxxx", 42, 1)
		require.Nil(t, oerr)
		assert.Equal(t, int64(1), approvedID)
		assert.Equal(t, int64(42), approvedUser)
	})

	// These four cases used to be impossible to write: approval was bound to
	// nothing, so ANY authenticated principal holding an auth_req_id became the
	// token subject. They now assert the binding.
	t.Run("a different user in the same tenant cannot approve", func(t *testing.T) {
		db, _ := newMockDB(t)
		approved := false
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						TenantID:            1,
						UserID:              testInt64Ptr(42),
						Status:              CIBAStatusPending,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
				updateApprovalCtxFn: func(int64, int64, string, []string) error {
					approved = true
					return nil
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.ApproveRequest(ctx, "xxxx", 99, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
		assert.False(t, approved)
	})

	t.Run("the hinted user in a different tenant cannot approve", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						TenantID:            1,
						UserID:              testInt64Ptr(42),
						Status:              CIBAStatusPending,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.ApproveRequest(ctx, "xxxx", 42, 2)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("a request with no resolved user cannot be approved", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						TenantID:            1,
						Status:              CIBAStatusPending,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.ApproveRequest(ctx, "xxxx", 42, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("a denied request cannot be re-approved", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						TenantID:            1,
						UserID:              testInt64Ptr(42),
						Status:              CIBAStatusDenied,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.ApproveRequest(ctx, "xxxx", 42, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
		assert.Contains(t, oerr.Description, "no longer pending")
	})

	t.Run("updateApprovalContext error", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						TenantID:            1,
						UserID:              testInt64Ptr(42),
						Status:              CIBAStatusPending,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
				updateApprovalCtxFn: func(_ int64, _ int64, _ string, _ []string) error {
					return errors.New("db error")
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.ApproveRequest(ctx, "xxxx", 42, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})
}

// ── TestOAuthCIBAService_DenyRequest ────────────────────────────────────────

func TestOAuthCIBAService_DenyRequest(t *testing.T) {
	ctx := context.Background()

	t.Run("not found", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter:           jwt.Minter{},
			db:               db,
			cibaRepo:         &mockOAuthCIBARepo{},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.DenyRequest(ctx, "xxxx", 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
		assert.Contains(t, oerr.Description, "not found")
	})

	t.Run("repo error", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return nil, errors.New("db error")
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.DenyRequest(ctx, "xxxx", 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("update status error", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						TenantID:            1,
						UserID:              testInt64Ptr(1),
						Status:              CIBAStatusPending,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
				updateStatusFn: func(_ int64, _ string) error {
					return errors.New("db error")
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.DenyRequest(ctx, "xxxx", 1, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("success", func(t *testing.T) {
		db, _ := newMockDB(t)
		var deniedID int64

		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						TenantID:            1,
						UserID:              testInt64Ptr(42),
						Status:              CIBAStatusPending,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
				updateStatusFn: func(id int64, status string) error {
					deniedID = id
					return nil
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.DenyRequest(ctx, "xxxx", 42, 1)
		require.Nil(t, oerr)
		assert.Equal(t, int64(1), deniedID)
	})

	// Denial used to be as unbound as approval: any authenticated principal with
	// an auth_req_id could cancel another user's pending login.
	t.Run("a different user cannot deny", func(t *testing.T) {
		db, _ := newMockDB(t)
		denied := false
		svc := &oauthCIBAService{
			minter: jwt.Minter{},
			db:     db,
			cibaRepo: &mockOAuthCIBARepo{
				findCIBAReqByHashFn: func(_ string) (*OAuthCIBARequest, error) {
					return &OAuthCIBARequest{
						OAuthCIBARRequestID: 1,
						TenantID:            1,
						UserID:              testInt64Ptr(42),
						Status:              CIBAStatusPending,
						ExpiresAt:           time.Now().Add(5 * time.Minute),
					}, nil
				},
				updateStatusFn: func(int64, string) error {
					denied = true
					return nil
				},
			},
			authEventService: &mockAuthEventService{},
		}

		oerr := svc.DenyRequest(ctx, "xxxx", 99, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
		assert.False(t, denied)
	})
}
