package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// Mock: notifier.UserOTPRepository
// ---------------------------------------------------------------------------

type mockSMSOtpRepo struct {
	createFn           func(*notifier.UserOTP) (*notifier.UserOTP, error)
	findValidByPhoneFn func(string) (*notifier.UserOTP, error)
	// findValidFn, when set, sees the full owner/purpose key.
	findValidFn     func(userID int64, channel, recipient string) (*notifier.UserOTP, error)
	recordFailureFn func(int64, int) error
	markUsedFn      func(int64) error
	// txRepo, when set, is what WithTx returns, so a test can tell
	// transaction-bound writes from committed ones.
	txRepo *mockSMSOtpRepo
}

func (m *mockSMSOtpRepo) WithTx(_ *gorm.DB) notifier.UserOTPRepository {
	if m.txRepo != nil {
		return m.txRepo
	}
	return m
}
func (m *mockSMSOtpRepo) Create(_ context.Context, e *notifier.UserOTP) (*notifier.UserOTP, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockSMSOtpRepo) CreateOrUpdate(_ context.Context, e *notifier.UserOTP) (*notifier.UserOTP, error) {
	return nil, nil
}
func (m *mockSMSOtpRepo) FindAll(p ...string) ([]notifier.UserOTP, error) { return nil, nil }
func (m *mockSMSOtpRepo) FindByUUID(id any, p ...string) (*notifier.UserOTP, error) {
	return nil, nil
}
func (m *mockSMSOtpRepo) FindByUUIDs(ids []string, p ...string) ([]notifier.UserOTP, error) {
	return nil, nil
}
func (m *mockSMSOtpRepo) FindByID(id any, p ...string) (*notifier.UserOTP, error) { return nil, nil }
func (m *mockSMSOtpRepo) UpdateByUUID(id, data any) (*notifier.UserOTP, error) {
	return nil, nil
}
func (m *mockSMSOtpRepo) UpdateByID(id, data any) (*notifier.UserOTP, error) { return nil, nil }
func (m *mockSMSOtpRepo) DeleteByUUID(id any) error                          { return nil }
func (m *mockSMSOtpRepo) DeleteByID(id any) error                            { return nil }
func (m *mockSMSOtpRepo) Paginate(c map[string]any, pg, lim int, p ...string) (*notifier.PaginationResult[notifier.UserOTP], error) {
	return nil, nil
}
func (m *mockSMSOtpRepo) FindValid(_ context.Context, userID int64, channel, recipient string) (*notifier.UserOTP, error) {
	if m.findValidFn != nil {
		return m.findValidFn(userID, channel, recipient)
	}
	if m.findValidByPhoneFn != nil {
		return m.findValidByPhoneFn(recipient)
	}
	return nil, nil
}
func (m *mockSMSOtpRepo) FindValidByUserAndChannel(context.Context, int64, string) (*notifier.UserOTP, error) {
	return nil, nil
}
func (m *mockSMSOtpRepo) RecordFailure(_ context.Context, id int64, maxAttempts int) error {
	if m.recordFailureFn != nil {
		return m.recordFailureFn(id, maxAttempts)
	}
	return nil
}
func (m *mockSMSOtpRepo) MarkUsed(_ context.Context, id int64) error {
	if m.markUsedFn != nil {
		return m.markUsedFn(id)
	}
	return nil
}
func (m *mockSMSOtpRepo) DeleteExpired(_ context.Context, before time.Time) (int64, error) {
	return 0, nil
}

// ---------------------------------------------------------------------------
// TestSendOTP
// ---------------------------------------------------------------------------

func TestSendOTP(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	origFactory := newSMSProvider
	newSMSProvider = func(ctx context.Context, db *gorm.DB, tenantID int64) (sms.Provider, error) { return nil, nil }
	t.Cleanup(func() {
		newSMSProvider = origFactory
		security.InitRateLimiter(nil)
	})

	t.Run("user not found returns nil no error", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) { return nil, nil },
		}

		svc := NewSMSLoginService(nil, userRepo, &mockSMSOtpRepo{}, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
		err := svc.SendOTP(context.Background(), phone, &clientID, nil)

		require.NoError(t, err)
	})

	t.Run("user inactive returns nil no error", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) {
				return &User{UserID: 1, Phone: phone, Status: shared.StatusInactive}, nil
			},
		}

		svc := NewSMSLoginService(nil, userRepo, &mockSMSOtpRepo{}, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
		err := svc.SendOTP(context.Background(), phone, &clientID, nil)

		require.NoError(t, err)
	})

	t.Run("success rate-limit passes user found OTP stored", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) {
				return &User{UserID: 1, Phone: phone, Status: shared.StatusActive}, nil
			},
		}
		smsOtpRepo := &mockSMSOtpRepo{
			createFn: func(otp *notifier.UserOTP) (*notifier.UserOTP, error) {
				otp.UserOTPID = 1
				return otp, nil
			},
		}

		svc := NewSMSLoginService(nil, userRepo, smsOtpRepo, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
		err := svc.SendOTP(context.Background(), phone, &clientID, nil)

		require.NoError(t, err)
	})

	// PLT-003: the per-phone send throttle is driven by real sends, with no
	// pre-seeded Redis keys (the counter used to be read but never written).
	t.Run("per-phone send throttle trips after repeated sends", func(t *testing.T) {
		rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
		t.Cleanup(func() { security.InitRateLimiter(nil); _ = rdb.Close() })
		security.InitRateLimiter(rdb)
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) {
				return &User{UserID: 1, Phone: phone, Status: shared.StatusActive}, nil
			},
		}
		createCount := 0
		smsOtpRepo := &mockSMSOtpRepo{
			createFn: func(otp *notifier.UserOTP) (*notifier.UserOTP, error) {
				createCount++
				otp.UserOTPID = int64(createCount)
				return otp, nil
			},
		}

		svc := NewSMSLoginService(nil, userRepo, smsOtpRepo, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
		for i := 0; i < security.MaxLoginAttempts; i++ {
			require.NoError(t, svc.SendOTP(context.Background(), phone, &clientID, nil), "send %d", i+1)
		}
		err := svc.SendOTP(context.Background(), phone, &clientID, nil)

		require.Error(t, err)
		var tooMany *apperror.TooManyRequestsError
		require.ErrorAs(t, err, &tooMany)
		assert.Equal(t, security.MaxLoginAttempts, createCount)
	})

	t.Run("user lookup error returns internal error", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) {
				return nil, errors.New("db error")
			},
		}

		svc := NewSMSLoginService(nil, userRepo, &mockSMSOtpRepo{}, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
		err := svc.SendOTP(context.Background(), phone, &clientID, nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to look up user")
	})
}

// ---------------------------------------------------------------------------
// TestVerifyOTP
// ---------------------------------------------------------------------------

func TestVerifyOTP(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	otp := "123456"

	t.Run("identity provider not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
				return nil, nil
			},
		}

		svc := NewSMSLoginService(gormDB, &mockUserRepo{}, &mockSMSOtpRepo{}, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
		resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "authentication failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("client not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
				return buildActiveIdentityProvider(), nil
			},
		}
		clientRepo := &mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
				return nil, nil
			},
		}

		svc := NewSMSLoginService(gormDB, &mockUserRepo{}, &mockSMSOtpRepo{}, clientRepo, nil, &mockUserIdentityRepo{}, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
		resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "authentication failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
				return buildActiveIdentityProvider(), nil
			},
		}
		clientRepo := &mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
				return buildActiveClient(), nil
			},
		}
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) { return nil, nil },
		}

		svc := NewSMSLoginService(gormDB, userRepo, &mockSMSOtpRepo{}, clientRepo, nil, &mockUserIdentityRepo{}, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
		resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid phone or OTP")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("OTP not found", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
				return buildActiveIdentityProvider(), nil
			},
		}
		clientRepo := &mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
				return buildActiveClient(), nil
			},
		}
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) {
				return &User{UserID: 1, Phone: phone, Status: shared.StatusActive}, nil
			},
		}
		smsOtpRepo := &mockSMSOtpRepo{
			findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
				return nil, nil
			},
		}

		svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, &mockUserIdentityRepo{}, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
		resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid or expired OTP")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("OTP hash mismatch", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
				return buildActiveIdentityProvider(), nil
			},
		}
		clientRepo := &mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
				return buildActiveClient(), nil
			},
		}
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) {
				return &User{UserID: 1, Phone: phone, Status: shared.StatusActive}, nil
			},
		}
		smsOtpRepo := &mockSMSOtpRepo{
			findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
				return &notifier.UserOTP{
					UserOTPID: 1,
					OTPHash:   "wrong-hash-value-for-verification-testing",
				}, nil
			},
			recordFailureFn: func(id int64, maxAttempts int) error {
				assert.Equal(t, int64(1), id)
				assert.Equal(t, smsOTPMaxFailedAttempts, maxAttempts)
				return nil
			},
		}

		svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, &mockUserIdentityRepo{}, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
		resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid or expired OTP")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("mark used error", func(t *testing.T) {
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		correctHash := crypto.HashAuthorizationCode(otp)
		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
				return buildActiveIdentityProvider(), nil
			},
		}
		clientRepo := &mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
				return buildActiveClient(), nil
			},
		}
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) {
				return &User{UserID: 1, Phone: phone, Status: shared.StatusActive}, nil
			},
		}
		smsOtpRepo := &mockSMSOtpRepo{
			findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
				return &notifier.UserOTP{
					UserOTPID: 1,
					OTPHash:   correctHash,
				}, nil
			},
			markUsedFn: func(_ int64) error {
				return errors.New("db error")
			},
		}

		svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, &mockUserIdentityRepo{}, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
		resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to invalidate OTP")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success", func(t *testing.T) {
		initTestJWTKeysService(t)
		correctHash := crypto.HashAuthorizationCode(otp)
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
				return buildActiveIdentityProvider(), nil
			},
		}
		clientRepo := &mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
				return buildActiveClient(), nil
			},
		}
		userRepo := &mockUserRepo{
			findByPhoneFn: func(_ string) (*User, error) {
				return &User{UserID: 1, Phone: phone, Status: shared.StatusActive, IsEmailVerified: true, Email: "test@example.com", Username: "testuser"}, nil
			},
		}
		smsOtpRepo := &mockSMSOtpRepo{
			findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
				return &notifier.UserOTP{
					UserOTPID: 1,
					OTPHash:   correctHash,
				}, nil
			},
		}
		userIdentityRepo := &mockUserIdentityRepo{
			findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
				return &UserIdentity{Sub: "sub-123"}, nil
			},
		}

		svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, userIdentityRepo, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
		resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.NotEmpty(t, resp.AccessToken)
		assert.Equal(t, "Bearer", resp.TokenType)
		assert.Equal(t, int64(900), resp.ExpiresIn)
		accessClaims, err := jwt.ValidateToken(resp.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, jwt.ACRLevel1, accessClaims["acr"])
		assert.ElementsMatch(t, []any{jwt.AMRSMS}, accessClaims["amr"])
		idClaims, err := jwt.ValidateToken(resp.IDToken)
		require.NoError(t, err)
		assert.Equal(t, jwt.ACRLevel1, idClaims["acr"])
		assert.ElementsMatch(t, []any{jwt.AMRSMS}, idClaims["amr"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// ---------------------------------------------------------------------------
// Mock: SessionService for SMS login tests
// ---------------------------------------------------------------------------

type mockSMSSessionService struct {
	enforceFn func(context.Context, uuid.UUID, int64) error
	createFn  func(context.Context, int64, string, string) (*UserSession, error)
}

func (m *mockSMSSessionService) ListSessions(ctx context.Context, userID int64) ([]*SessionDataResult, error) {
	return nil, nil
}
func (m *mockSMSSessionService) RevokeSession(ctx context.Context, userID int64, sessionUUID uuid.UUID) error {
	return nil
}
func (m *mockSMSSessionService) RevokeAllSessions(ctx context.Context, userID int64, reason string) error {
	return nil
}
func (m *mockSMSSessionService) CreateSession(ctx context.Context, userID, tenantID int64, ipAddress, userAgent string) (*UserSession, error) {
	if m.createFn != nil {
		return m.createFn(ctx, userID, ipAddress, userAgent)
	}
	return &UserSession{UserSessionUUID: uuid.New()}, nil
}
func (m *mockSMSSessionService) EnforceConcurrentLimit(ctx context.Context, userUUID uuid.UUID, userID int64) error {
	if m.enforceFn != nil {
		return m.enforceFn(ctx, userUUID, userID)
	}
	return nil
}
func (m *mockSMSSessionService) ValidateAndTouch(ctx context.Context, sessionUUID uuid.UUID, userID int64) error {
	return nil
}

// ---------------------------------------------------------------------------
// Helper: lockedRateLimiterSMS
// ---------------------------------------------------------------------------

func lockedRateLimiterSMS(t *testing.T, identifier string) func() {
	t.Helper()
	mr, err := miniredis.Run()
	require.NoError(t, err)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	security.InitRateLimiter(rdb)
	require.NoError(t, mr.Set("rl:lock:"+identifier, "1"))
	return func() {
		security.InitRateLimiter(nil)
		_ = rdb.Close()
		mr.Close()
	}
}

// ---------------------------------------------------------------------------
// TestNewSMSLoginService_WithSession
// ---------------------------------------------------------------------------

func TestNewSMSLoginService_WithSession(t *testing.T) {
	mockSess := &mockSMSSessionService{}
	svc := NewSMSLoginService(nil, &mockUserRepo{}, &mockSMSOtpRepo{}, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil, mockSess)
	typed, ok := svc.(*smsLoginService)
	require.True(t, ok)
	assert.Same(t, mockSess, typed.sessionService)
}

// ---------------------------------------------------------------------------
// TestSendOTP – rate limit error
// ---------------------------------------------------------------------------

func TestSendOTP_RateLimited(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	cleanup := lockedRateLimiterSMS(t, identifierThrottleKey(1, "sms-otp:send", phone))
	defer cleanup()

	svc := NewSMSLoginService(nil, &mockUserRepo{}, &mockSMSOtpRepo{}, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
	err := svc.SendOTP(context.Background(), phone, &clientID, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "account is locked")
}

// MTN-015: a phone locked out of SMS sign-in in one tenant is not locked out in
// another. The key used to be the bare phone, so a few sends through any
// tenant, the attacker's own included, locked it everywhere.
func TestSendOTP_ThrottleIsPerTenant(t *testing.T) {
	phone := "+1234567890"
	clientID := "tenant-b-app"
	cleanup := lockedRateLimiterSMS(t, identifierThrottleKey(1, "sms-otp:send", phone))
	defer cleanup()

	svc := NewSMSLoginService(nil, &mockUserRepo{}, &mockSMSOtpRepo{}, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 2}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
	assert.NoError(t, svc.SendOTP(context.Background(), phone, &clientID, nil), "tenant 2 has its own budget for the phone")
}

// ---------------------------------------------------------------------------
// TestSendOTP – storage error
// ---------------------------------------------------------------------------

func TestSendOTP_StorageError(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	t.Cleanup(func() { security.InitRateLimiter(nil) })

	userRepo := &mockUserRepo{
		findByPhoneFn: func(_ string) (*User, error) {
			return &User{UserID: 1, Phone: phone, Status: shared.StatusActive}, nil
		},
	}
	smsOtpRepo := &mockSMSOtpRepo{
		createFn: func(_ *notifier.UserOTP) (*notifier.UserOTP, error) {
			return nil, errors.New("db error")
		},
	}

	svc := NewSMSLoginService(nil, userRepo, smsOtpRepo, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
	err := svc.SendOTP(context.Background(), phone, &clientID, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to store SMS OTP")
}

// ---------------------------------------------------------------------------
// TestSendOTP – SMS provider path
// ---------------------------------------------------------------------------

func TestSendOTP_SMSProviderPath(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	origFactory := newSMSProvider
	newSMSProvider = func(ctx context.Context, db *gorm.DB, tenantID int64) (sms.Provider, error) {
		return &stubSMSProvider{}, nil
	}
	t.Cleanup(func() {
		newSMSProvider = origFactory
		security.InitRateLimiter(nil)
	})

	userRepo := &mockUserRepo{
		findByPhoneFn: func(_ string) (*User, error) {
			return &User{UserID: 1, Phone: phone, Status: shared.StatusActive}, nil
		},
	}
	smsOtpRepo := &mockSMSOtpRepo{
		createFn: func(otp *notifier.UserOTP) (*notifier.UserOTP, error) {
			otp.UserOTPID = 1
			return otp, nil
		},
	}

	svc := NewSMSLoginService(nil, userRepo, smsOtpRepo, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return &Client{TenantID: 1}, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
	err := svc.SendOTP(context.Background(), phone, &clientID, nil)

	require.NoError(t, err)
}

// ---------------------------------------------------------------------------
// TestVerifyOTP – rate limit error
// ---------------------------------------------------------------------------

func TestVerifyOTP_RateLimited(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	cleanup := lockedRateLimiterSMS(t, identifierThrottleKey(1, "sms-otp:verify", phone))
	defer cleanup()
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	svc := NewSMSLoginService(gormDB, &mockUserRepo{}, &mockSMSOtpRepo{}, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
	resp, err := svc.VerifyOTP(context.Background(), phone, "123456", &clientID, nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "account is locked")

	// MTN-015: the same phone in another tenant has its own verify budget.
	other := buildActiveClient()
	other.TenantID = 2
	mock.ExpectBegin()
	mock.ExpectRollback()
	svc = NewSMSLoginService(gormDB, &mockUserRepo{}, &mockSMSOtpRepo{}, &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return other, nil }}, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
	_, err = svc.VerifyOTP(context.Background(), phone, "123456", &clientID, nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "account is locked")
}

// ---------------------------------------------------------------------------
// TestVerifyOTP – user lookup error
// ---------------------------------------------------------------------------

func TestVerifyOTP_UserLookupError(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	idpRepo := &mockIdentityProviderRepo{
		findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
			return buildActiveIdentityProvider(), nil
		},
	}
	clientRepo := &mockClientRepo{
		findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
			return buildActiveClient(), nil
		},
	}
	userRepo := &mockUserRepo{
		findByPhoneFn: func(_ string) (*User, error) {
			return nil, errors.New("db error")
		},
	}

	svc := NewSMSLoginService(gormDB, userRepo, &mockSMSOtpRepo{}, clientRepo, nil, &mockUserIdentityRepo{}, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
	resp, err := svc.VerifyOTP(context.Background(), phone, "123456", &clientID, nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to look up user")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ---------------------------------------------------------------------------
// TestVerifyOTP – RecordFailure error on hash mismatch
// ---------------------------------------------------------------------------

func TestVerifyOTP_RecordFailureError(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	idpRepo := &mockIdentityProviderRepo{
		findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
			return buildActiveIdentityProvider(), nil
		},
	}
	clientRepo := &mockClientRepo{
		findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
			return buildActiveClient(), nil
		},
	}
	userRepo := &mockUserRepo{
		findByPhoneFn: func(_ string) (*User, error) {
			return &User{UserID: 1, Phone: phone, Status: shared.StatusActive}, nil
		},
	}
	smsOtpRepo := &mockSMSOtpRepo{
		findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
			return &notifier.UserOTP{
				UserOTPID: 1,
				OTPHash:   "wrong-hash",
			}, nil
		},
		recordFailureFn: func(_ int64, _ int) error {
			return errors.New("db error")
		},
	}

	svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, &mockUserIdentityRepo{}, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
	resp, err := svc.VerifyOTP(context.Background(), phone, "123456", &clientID, nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to record OTP attempt")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestVerifyOTP_WrongCodeAttemptSurvivesRollback pins DAT-005 item 8: a wrong
// code returns an error, which rolls the verify transaction back, so the failed
// attempt must be counted outside it or the 3-attempt cap never triggers.
func TestVerifyOTP_WrongCodeAttemptSurvivesRollback(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	var inTx, committed int
	txRepo := &mockSMSOtpRepo{
		findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
			return &notifier.UserOTP{UserOTPID: 7, OTPHash: "wrong-hash"}, nil
		},
		recordFailureFn: func(int64, int) error { inTx++; return nil },
	}
	smsOtpRepo := &mockSMSOtpRepo{
		txRepo: txRepo,
		recordFailureFn: func(id int64, max int) error {
			assert.Equal(t, int64(7), id)
			assert.Equal(t, smsOTPMaxFailedAttempts, max)
			committed++
			return nil
		},
	}
	userRepo := &mockUserRepo{findByPhoneFn: func(_ string) (*User, error) {
		return &User{UserID: 1, Phone: phone, Status: shared.StatusActive}, nil
	}}
	clientRepo := &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
		return buildActiveClient(), nil
	}}

	svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, &mockUserIdentityRepo{}, &mockIdentityProviderRepo{}, &mockAuthEventService{}, jwt.Minter{}, nil)
	_, err := svc.VerifyOTP(context.Background(), phone, "123456", &clientID, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid or expired OTP")
	assert.Equal(t, 0, inTx, "the attempt must not be written inside the rolled-back transaction")
	assert.Equal(t, 1, committed, "the attempt must be written once, outside the transaction")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ---------------------------------------------------------------------------
// TestVerifyOTP – user identity nil
// ---------------------------------------------------------------------------

func TestVerifyOTP_UserIdentityNil(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	otp := "123456"
	correctHash := crypto.HashAuthorizationCode(otp)
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	idpRepo := &mockIdentityProviderRepo{
		findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
			return buildActiveIdentityProvider(), nil
		},
	}
	clientRepo := &mockClientRepo{
		findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
			return buildActiveClient(), nil
		},
	}
	userRepo := &mockUserRepo{
		findByPhoneFn: func(_ string) (*User, error) {
			return &User{UserID: 1, Phone: phone, Status: shared.StatusActive, IsEmailVerified: true}, nil
		},
	}
	smsOtpRepo := &mockSMSOtpRepo{
		findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
			return &notifier.UserOTP{
				UserOTPID: 1,
				OTPHash:   correctHash,
			}, nil
		},
	}
	userIdentityRepo := &mockUserIdentityRepo{
		findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return nil, nil
		},
	}

	svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, userIdentityRepo, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
	resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "authentication failed")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ---------------------------------------------------------------------------
// TestVerifyOTP – success with session
// ---------------------------------------------------------------------------

func TestVerifyOTP_WithSession(t *testing.T) {
	initTestJWTKeysService(t)
	phone := "+1234567890"
	clientID := "test-client"
	otp := "123456"
	correctHash := crypto.HashAuthorizationCode(otp)
	sessionUUID := uuid.New()
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	idpRepo := &mockIdentityProviderRepo{
		findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
			return buildActiveIdentityProvider(), nil
		},
	}
	clientRepo := &mockClientRepo{
		findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
			return buildActiveClient(), nil
		},
	}
	userRepo := &mockUserRepo{
		findByPhoneFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Phone: phone, Status: shared.StatusActive, IsEmailVerified: true, Email: "test@example.com", Username: "testuser"}, nil
		},
	}
	smsOtpRepo := &mockSMSOtpRepo{
		findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
			return &notifier.UserOTP{
				UserOTPID: 1,
				OTPHash:   correctHash,
			}, nil
		},
	}
	userIdentityRepo := &mockUserIdentityRepo{
		findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return &UserIdentity{Sub: "sub-123"}, nil
		},
	}
	sessionSvc := &mockSMSSessionService{
		createFn: func(_ context.Context, _ int64, _, _ string) (*UserSession, error) {
			return &UserSession{UserSessionUUID: sessionUUID}, nil
		},
	}

	svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, userIdentityRepo, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil, sessionSvc)
	resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotEmpty(t, resp.AccessToken)
	assert.Equal(t, "Bearer", resp.TokenType)
	assert.Equal(t, int64(900), resp.ExpiresIn)
	require.NotNil(t, resp.SessionID)
	assert.Equal(t, sessionUUID.String(), *resp.SessionID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ---------------------------------------------------------------------------
// TestVerifyOTP – EnforceConcurrentLimit error
// ---------------------------------------------------------------------------

func TestVerifyOTP_EnforceConcurrentLimitError(t *testing.T) {
	initTestJWTKeysService(t)
	phone := "+1234567890"
	clientID := "test-client"
	otp := "123456"
	correctHash := crypto.HashAuthorizationCode(otp)
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	idpRepo := &mockIdentityProviderRepo{
		findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
			return buildActiveIdentityProvider(), nil
		},
	}
	clientRepo := &mockClientRepo{
		findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
			return buildActiveClient(), nil
		},
	}
	userRepo := &mockUserRepo{
		findByPhoneFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Phone: phone, Status: shared.StatusActive, IsEmailVerified: true, Email: "test@example.com", Username: "testuser"}, nil
		},
	}
	smsOtpRepo := &mockSMSOtpRepo{
		findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
			return &notifier.UserOTP{UserOTPID: 1, OTPHash: correctHash}, nil
		},
	}
	userIdentityRepo := &mockUserIdentityRepo{
		findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return &UserIdentity{Sub: "sub-123"}, nil
		},
	}
	sessionSvc := &mockSMSSessionService{
		enforceFn: func(_ context.Context, _ uuid.UUID, _ int64) error {
			return errors.New("session limit exceeded")
		},
	}

	svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, userIdentityRepo, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil, sessionSvc)
	resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "session limit exceeded")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ---------------------------------------------------------------------------
// TestVerifyOTP – CreateSession error
// ---------------------------------------------------------------------------

func TestVerifyOTP_CreateSessionError(t *testing.T) {
	initTestJWTKeysService(t)
	phone := "+1234567890"
	clientID := "test-client"
	otp := "123456"
	correctHash := crypto.HashAuthorizationCode(otp)
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	idpRepo := &mockIdentityProviderRepo{
		findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
			return buildActiveIdentityProvider(), nil
		},
	}
	clientRepo := &mockClientRepo{
		findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
			return buildActiveClient(), nil
		},
	}
	userRepo := &mockUserRepo{
		findByPhoneFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Phone: phone, Status: shared.StatusActive, IsEmailVerified: true, Email: "test@example.com", Username: "testuser"}, nil
		},
	}
	smsOtpRepo := &mockSMSOtpRepo{
		findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
			return &notifier.UserOTP{UserOTPID: 1, OTPHash: correctHash}, nil
		},
	}
	userIdentityRepo := &mockUserIdentityRepo{
		findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return &UserIdentity{Sub: "sub-123"}, nil
		},
	}
	sessionSvc := &mockSMSSessionService{
		createFn: func(_ context.Context, _ int64, _, _ string) (*UserSession, error) {
			return nil, errors.New("create session failed")
		},
	}

	svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, userIdentityRepo, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil, sessionSvc)
	resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "create session failed")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ---------------------------------------------------------------------------
// TestVerifyOTP – GenerateTokenSet error
// ---------------------------------------------------------------------------

func TestVerifyOTP_GenerateTokenSetError(t *testing.T) {
	jwt.ResetJWTKeys()
	defer initTestJWTKeysService(t)

	phone := "+1234567890"
	clientID := "test-client"
	otp := "123456"
	correctHash := crypto.HashAuthorizationCode(otp)
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	idpRepo := &mockIdentityProviderRepo{
		findByIdentifierFn: func(_ string) (*IdentityProvider, error) {
			return buildActiveIdentityProvider(), nil
		},
	}
	clientRepo := &mockClientRepo{
		findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
			return buildActiveClient(), nil
		},
	}
	userRepo := &mockUserRepo{
		findByPhoneFn: func(_ string) (*User, error) {
			return &User{UserID: 1, UserUUID: uuid.New(), Phone: phone, Status: shared.StatusActive, IsEmailVerified: true, Email: "test@example.com", Username: "testuser"}, nil
		},
	}
	smsOtpRepo := &mockSMSOtpRepo{
		findValidByPhoneFn: func(_ string) (*notifier.UserOTP, error) {
			return &notifier.UserOTP{UserOTPID: 1, OTPHash: correctHash}, nil
		},
	}
	userIdentityRepo := &mockUserIdentityRepo{
		findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return &UserIdentity{Sub: "sub-123"}, nil
		},
	}

	svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, userIdentityRepo, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
	resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.NoError(t, mock.ExpectationsWereMet())
}

type stubSMSProvider struct{}

func (stubSMSProvider) Send(context.Context, string, string) error { return nil }

// AUN-016: an unverified phone is trusted for SMS login only on an account whose
// email is already verified (Cognito model). A registrant who attached their own
// phone to an unproven email must get no tokens.
func TestVerifyOTP_UnverifiedPhoneRequiresVerifiedEmail(t *testing.T) {
	phone := "+1234567890"
	clientID := "test-client"
	otp := "123456"

	run := func(t *testing.T, user User, commit bool) (*LoginResponseDTO, error) {
		initTestJWTKeysService(t)
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		if commit {
			mock.ExpectCommit()
		} else {
			mock.ExpectRollback()
		}
		userRepo := &mockUserRepo{findByPhoneFn: func(string) (*User, error) { u := user; return &u, nil }}
		smsOtpRepo := &mockSMSOtpRepo{findValidByPhoneFn: func(string) (*notifier.UserOTP, error) {
			return &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode(otp)}, nil
		}}
		clientRepo := &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }}
		identityRepo := &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return &UserIdentity{Sub: "sub-123"}, nil }}
		idpRepo := &mockIdentityProviderRepo{findByIdentifierFn: func(string) (*IdentityProvider, error) { return buildActiveIdentityProvider(), nil }}
		svc := NewSMSLoginService(gormDB, userRepo, smsOtpRepo, clientRepo, nil, identityRepo, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
		resp, err := svc.VerifyOTP(context.Background(), phone, otp, &clientID, nil)
		assert.NoError(t, mock.ExpectationsWereMet())
		return resp, err
	}

	t.Run("unverified phone and unverified email is refused generically", func(t *testing.T) {
		resp, err := run(t, User{UserID: 1, Phone: phone, Status: shared.StatusActive, Email: "victim@example.com"}, false)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid phone or OTP")
	})

	t.Run("unverified phone on an email-verified account signs in", func(t *testing.T) {
		resp, err := run(t, User{UserID: 1, Phone: phone, Status: shared.StatusActive, Email: "a@example.com", IsEmailVerified: true}, true)
		require.NoError(t, err)
		assert.NotEmpty(t, resp.AccessToken)
	})

	t.Run("verified phone signs in without a verified email", func(t *testing.T) {
		resp, err := run(t, User{UserID: 1, Phone: phone, Status: shared.StatusActive, IsPhoneVerified: true}, true)
		require.NoError(t, err)
		assert.NotEmpty(t, resp.AccessToken)
	})
}
