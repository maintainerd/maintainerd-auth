package authn

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	platformjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"gorm.io/gorm"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockLogoutUserRepo struct {
	findBySubFn      func(sub, clientID string) (*User, error)
	findByUUIDFn     func(uuid.UUID) (*User, error)
	findByIDFn       func(interface{}, ...string) (*User, error)
	findByUsernameFn func(string) (*User, error)
	findByEmailFn    func(string) (*User, error)
}

func (m *mockLogoutUserRepo) WithTx(_ *gorm.DB) UserRepository { return m }
func (m *mockLogoutUserRepo) FindByUUID(_ context.Context, id any, p ...string) (*User, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id.(uuid.UUID))
	}
	return nil, nil
}
func (m *mockLogoutUserRepo) FindByID(_ context.Context, id interface{}, p ...string) (*User, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockLogoutUserRepo) FindByUsername(username string) (*User, error) {
	if m.findByUsernameFn != nil {
		return m.findByUsernameFn(username)
	}
	return nil, nil
}
func (m *mockLogoutUserRepo) FindByEmail(email string) (*User, error) {
	if m.findByEmailFn != nil {
		return m.findByEmailFn(email)
	}
	return nil, nil
}
func (m *mockLogoutUserRepo) FindByEmailAndTenantID(_ context.Context, email string, tenantID int64) (*User, error) {
	return nil, nil
}
func (m *mockLogoutUserRepo) FindByUsernameAndTenantID(_ context.Context, username string, tenantID int64) (*User, error) {
	if m.findByUsernameFn != nil {
		return m.findByUsernameFn(username)
	}
	return nil, nil
}
func (m *mockLogoutUserRepo) FindByPhoneAndTenantID(_ context.Context, phone string, tenantID int64) (*User, error) {
	return nil, nil
}
func (m *mockLogoutUserRepo) FindByPhone(phone string) (*User, error)         { return nil, nil }
func (m *mockLogoutUserRepo) FindSuperAdmin(_ context.Context) (*User, error) { return nil, nil }
func (m *mockLogoutUserRepo) FindRoles(_ context.Context, userID int64) ([]Role, error) {
	return nil, nil
}
func (m *mockLogoutUserRepo) FindBySubAndClientID(_ context.Context, sub, clientID string) (*User, error) {
	if m.findBySubFn != nil {
		return m.findBySubFn(sub, clientID)
	}
	return nil, nil
}
func (m *mockLogoutUserRepo) FindPaginated(_ context.Context, filter UserRepositoryGetFilter) (*PaginationResult[User], error) {
	return nil, nil
}
func (m *mockLogoutUserRepo) SetEmailVerified(_ context.Context, id uuid.UUID, verified bool) error {
	return nil
}
func (m *mockLogoutUserRepo) SetStatus(_ context.Context, id uuid.UUID, status string) error {
	return nil
}
func (m *mockLogoutUserRepo) SetForcePasswordChange(_ context.Context, id uuid.UUID, force bool) error {
	return nil
}
func (m *mockLogoutUserRepo) ClearEmailChange(id uuid.UUID) error { return nil }
func (m *mockLogoutUserRepo) UpdateEmail(_ context.Context, id uuid.UUID, email string) error {
	return nil
}
func (m *mockLogoutUserRepo) UpdateUsername(_ context.Context, id uuid.UUID, username string) error {
	return nil
}
func (m *mockLogoutUserRepo) Create(_ context.Context, e *User) (*User, error) { return e, nil }
func (m *mockLogoutUserRepo) CreateOrUpdate(e *User) (*User, error)            { return e, nil }
func (m *mockLogoutUserRepo) FindAll(p ...string) ([]User, error)              { return nil, nil }
func (m *mockLogoutUserRepo) FindByUUIDs(ids []string, p ...string) ([]User, error) {
	return nil, nil
}
func (m *mockLogoutUserRepo) UpdateByUUID(id, data any) (*User, error) { return nil, nil }
func (m *mockLogoutUserRepo) UpdateByID(_ context.Context, id, data any) (*User, error) {
	return nil, nil
}
func (m *mockLogoutUserRepo) DeleteByUUID(id any) error { return nil }
func (m *mockLogoutUserRepo) DeleteByID(id any) error   { return nil }
func (m *mockLogoutUserRepo) Paginate(c map[string]any, pg, lim int, p ...string) (*PaginationResult[User], error) {
	return nil, nil
}

type mockLogoutSessionService struct {
	revokeAllSessionsFn func(int64) error
	revokeSessionFn     func(int64, uuid.UUID) error
}

type recordingLogoutJTIDenylister struct {
	jti string
	ttl time.Duration
	err error
}

func (r *recordingLogoutJTIDenylister) DenyJTI(_ context.Context, jti string, ttl time.Duration) error {
	r.jti = jti
	r.ttl = ttl
	return r.err
}

func (r *recordingLogoutJTIDenylister) IsJTIDenied(_ context.Context, _ string) (bool, error) {
	return false, nil
}

func (m *mockLogoutSessionService) ListSessions(ctx context.Context, userID int64) ([]*SessionDataResult, error) {
	return nil, nil
}
func (m *mockLogoutSessionService) RevokeSession(ctx context.Context, userID int64, sessionUUID uuid.UUID) error {
	if m.revokeSessionFn != nil {
		return m.revokeSessionFn(userID, sessionUUID)
	}
	return nil
}
func (m *mockLogoutSessionService) RevokeAllSessions(ctx context.Context, userID int64, reason string) error {
	if m.revokeAllSessionsFn != nil {
		return m.revokeAllSessionsFn(userID)
	}
	return nil
}
func (m *mockLogoutSessionService) CreateSession(ctx context.Context, userID, tenantID int64, ipAddress, userAgent string) (*UserSession, error) {
	return nil, nil
}
func (m *mockLogoutSessionService) EnforceConcurrentLimit(ctx context.Context, userUUID uuid.UUID, userID int64) error {
	return nil
}
func (m *mockLogoutSessionService) ValidateAndTouch(ctx context.Context, sessionUUID uuid.UUID, userID int64) error {
	return nil
}

// signLogoutToken signs claims as this server would sign an access token.
func signLogoutToken(t *testing.T, claims jwtlib.MapClaims) string {
	t.Helper()
	if _, ok := claims["token_type"]; !ok {
		claims["token_type"] = platformjwt.TokenTypeAccess
	}
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	config.JWTPrivateKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	config.JWTPublicKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&priv.PublicKey)})
	require.NoError(t, platformjwt.InitJWTKeys())
	tokenStr, err := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims).SignedString(priv)
	require.NoError(t, err)
	return tokenStr
}

// AUN-019: logout acts only on a cookie this server signed. A forged one built
// from a victim's sub/client_id/sid (all visible in their ID token) must not
// revoke the session or write denylist rows — but an expired genuine cookie
// still logs out.
func TestLoginService_Logout_RequiresServerSignature(t *testing.T) {
	victimClaims := func() jwtlib.MapClaims {
		return jwtlib.MapClaims{
			"sub": "victim-sub", "client_id": "acme-spa", "sid": uuid.New().String(),
			"jti": "forged-jti", "exp": time.Now().Add(100 * 365 * 24 * time.Hour).Unix(),
			"token_type": platformjwt.TokenTypeAccess,
		}
	}
	repo := &mockLogoutUserRepo{findBySubFn: func(string, string) (*User, error) { return &User{UserID: 7}, nil }}

	t.Run("unsigned or foreign-signed cookie touches nothing", func(t *testing.T) {
		signLogoutToken(t, jwtlib.MapClaims{}) // a real server key is installed
		hs, err := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, victimClaims()).SignedString([]byte("attacker"))
		require.NoError(t, err)
		none, err := jwtlib.NewWithClaims(jwtlib.SigningMethodNone, victimClaims()).SignedString(jwtlib.UnsafeAllowNoneSignatureType)
		require.NoError(t, err)
		otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		rs, err := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, victimClaims()).SignedString(otherKey)
		require.NoError(t, err)

		for name, forged := range map[string]string{"hs256": hs, "none": none, "foreign rsa": rs} {
			denylist := &recordingLogoutJTIDenylister{}
			sess := &mockLogoutSessionService{revokeSessionFn: func(int64, uuid.UUID) error {
				t.Fatalf("%s: forged cookie revoked a session", name)
				return nil
			}}
			svc := &loginService{userRepo: repo, sessionService: sess, jtiDenylist: denylist}
			require.NoError(t, svc.Logout(context.Background(), forged), name)
			assert.Empty(t, denylist.jti, "%s: forged cookie wrote a denylist entry", name)
		}
	})

	t.Run("expired genuine cookie still revokes its session", func(t *testing.T) {
		claims := victimClaims()
		claims["exp"] = time.Now().Add(-time.Hour).Unix()
		tokenStr := signLogoutToken(t, claims)
		var revoked bool
		sess := &mockLogoutSessionService{revokeSessionFn: func(int64, uuid.UUID) error { revoked = true; return nil }}
		svc := &loginService{userRepo: repo, sessionService: sess}
		require.NoError(t, svc.Logout(context.Background(), tokenStr))
		assert.True(t, revoked)
	})
}

func TestLoginService_Logout(t *testing.T) {
	userUUID := uuid.New()

	t.Run("empty access token returns nil", func(t *testing.T) {
		svc := &loginService{userRepo: &mockLogoutUserRepo{}, sessionService: &mockLogoutSessionService{}}
		err := svc.Logout(context.Background(), "")
		require.NoError(t, err)
	})

	t.Run("nil sessionService returns nil", func(t *testing.T) {
		svc := &loginService{userRepo: &mockLogoutUserRepo{}}
		err := svc.Logout(context.Background(), "some-token")
		require.NoError(t, err)
	})

	t.Run("malformed JWT returns nil", func(t *testing.T) {
		svc := &loginService{userRepo: &mockLogoutUserRepo{}, sessionService: &mockLogoutSessionService{}}
		err := svc.Logout(context.Background(), "not-a-jwt")
		require.NoError(t, err)
	})

	t.Run("JWT without sub claim returns nil", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{"no": "sub"})
		svc := &loginService{userRepo: &mockLogoutUserRepo{}, sessionService: &mockLogoutSessionService{}}
		err := svc.Logout(context.Background(), tokenStr)
		require.NoError(t, err)
	})

	t.Run("JWT with non map claims returns nil", func(t *testing.T) {
		token := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, jwtlib.RegisteredClaims{Subject: userUUID.String()})
		tokenStr, _ := token.SignedString([]byte("secret"))
		svc := &loginService{userRepo: &mockLogoutUserRepo{}, sessionService: &mockLogoutSessionService{}}
		err := svc.Logout(context.Background(), tokenStr)
		require.NoError(t, err)
	})

	t.Run("JWT with empty sub returns nil", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{"sub": ""})
		svc := &loginService{userRepo: &mockLogoutUserRepo{}, sessionService: &mockLogoutSessionService{}}
		err := svc.Logout(context.Background(), tokenStr)
		require.NoError(t, err)
	})

	t.Run("unresolvable sub returns nil", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{"sub": "not-a-uuid"})
		svc := &loginService{userRepo: &mockLogoutUserRepo{}, sessionService: &mockLogoutSessionService{}}
		err := svc.Logout(context.Background(), tokenStr)
		require.NoError(t, err)
	})

	t.Run("user not found returns nil", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{"sub": userUUID.String()})

		repo := &mockLogoutUserRepo{
			findByUUIDFn: func(uuid.UUID) (*User, error) { return nil, nil },
		}
		svc := &loginService{userRepo: repo, sessionService: &mockLogoutSessionService{}}
		err := svc.Logout(context.Background(), tokenStr)
		require.NoError(t, err)
	})

	t.Run("user lookup error returns nil", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{"sub": userUUID.String()})

		repo := &mockLogoutUserRepo{
			findBySubFn: func(string, string) (*User, error) { return nil, errors.New("db error") },
		}
		svc := &loginService{userRepo: repo, sessionService: &mockLogoutSessionService{}}
		err := svc.Logout(context.Background(), tokenStr)
		require.NoError(t, err)
	})

	t.Run("session revoke error is returned", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{
			"sub": userUUID.String(),
			"sid": uuid.New().String(),
		})

		repo := &mockLogoutUserRepo{
			findBySubFn: func(string, string) (*User, error) { return &User{UserID: 1}, nil },
		}
		sess := &mockLogoutSessionService{
			revokeSessionFn: func(int64, uuid.UUID) error { return errors.New("revoke error") },
		}
		svc := &loginService{userRepo: repo, sessionService: sess}
		err := svc.Logout(context.Background(), tokenStr)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "revoke error")
	})

	// A logout must never revoke a session it cannot identify.
	//
	// This used to fall back to RevokeAllSessions when the token carried no sid,
	// which signed the user out of every OTHER browser and their phone — alarming
	// behaviour, and it fired on every console logout because OAuth-minted tokens
	// had no sid at all. Tokens are session-stamped at /authorize now; when a sid
	// is genuinely absent the access token is already denylisted, and revoking
	// nothing beats guessing.
	t.Run("no sid revokes nothing rather than signing the user out everywhere", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{"sub": userUUID.String()})

		repo := &mockLogoutUserRepo{
			findBySubFn: func(string, string) (*User, error) { return &User{UserID: 42}, nil },
		}
		sess := &mockLogoutSessionService{
			revokeAllSessionsFn: func(int64) error {
				t.Fatal("logout must not revoke all sessions: it would sign the user out of other browsers and mobile")
				return nil
			},
			revokeSessionFn: func(int64, uuid.UUID) error {
				t.Fatal("no session is identifiable, so none should be revoked")
				return nil
			},
		}
		svc := &loginService{userRepo: repo, sessionService: sess}
		err := svc.Logout(context.Background(), tokenStr)
		require.NoError(t, err)
	})

	// Console and identity share one browser, one cookie domain and therefore one
	// user_sessions row, so whichever logs out first revokes it and the other is
	// signed out too. The second logout then finds it already gone — that is a
	// successful logout, not an error.
	t.Run("already-revoked session is a successful logout", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{
			"sub": userUUID.String(),
			"sid": uuid.New().String(),
		})

		repo := &mockLogoutUserRepo{
			findBySubFn: func(string, string) (*User, error) { return &User{UserID: 42}, nil },
		}
		sess := &mockLogoutSessionService{
			revokeSessionFn: func(int64, uuid.UUID) error {
				return apperror.NewNotFound("session not found")
			},
		}
		svc := &loginService{userRepo: repo, sessionService: sess}
		require.NoError(t, svc.Logout(context.Background(), tokenStr))
	})

	// The subject is a user_identities.sub, not users.user_uuid. A federated
	// subject (Google, Cognito) is usually not a UUID at all — parsing it as one
	// made logout a silent no-op for every federated user.
	t.Run("federated non-uuid sub still resolves the user and revokes its session", func(t *testing.T) {
		sessionUUID := uuid.New()
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{
			"sub":       "109876543210987654321", // a Google-shaped subject
			"client_id": "acme-spa",
			"sid":       sessionUUID.String(),
		})

		var gotSub, gotClient string
		repo := &mockLogoutUserRepo{
			findBySubFn: func(sub, clientID string) (*User, error) {
				gotSub, gotClient = sub, clientID
				return &User{UserID: 7}, nil
			},
		}

		var revoked uuid.UUID
		var revokedUser int64
		sess := &mockLogoutSessionService{
			revokeSessionFn: func(uid int64, sid uuid.UUID) error {
				revokedUser, revoked = uid, sid
				return nil
			},
			revokeAllSessionsFn: func(int64) error {
				t.Fatal("must revoke only this session, not every device")
				return nil
			},
		}

		svc := &loginService{userRepo: repo, sessionService: sess}
		require.NoError(t, svc.Logout(context.Background(), tokenStr))

		assert.Equal(t, "109876543210987654321", gotSub)
		assert.Equal(t, "acme-spa", gotClient)
		assert.Equal(t, int64(7), revokedUser)
		assert.Equal(t, sessionUUID, revoked)
	})

	t.Run("success denylists access token jti", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{
			"sub": userUUID.String(),
			"jti": "logout-jti",
			"exp": time.Now().Add(time.Hour).Unix(),
		})

		denylist := &recordingLogoutJTIDenylister{}
		repo := &mockLogoutUserRepo{
			findByUUIDFn: func(uuid.UUID) (*User, error) { return &User{UserID: 42}, nil },
		}
		sess := &mockLogoutSessionService{
			revokeAllSessionsFn: func(int64) error { return nil },
		}
		svc := &loginService{userRepo: repo, sessionService: sess, jtiDenylist: denylist}

		err := svc.Logout(context.Background(), tokenStr)

		require.NoError(t, err)
		assert.Equal(t, "logout-jti", denylist.jti)
		assert.Positive(t, denylist.ttl)
	})

	t.Run("denylist error is returned before session revoke", func(t *testing.T) {
		tokenStr := signLogoutToken(t, jwtlib.MapClaims{
			"sub": userUUID.String(),
			"jti": "logout-jti",
			"exp": time.Now().Add(time.Hour).Unix(),
		})

		denylist := &recordingLogoutJTIDenylister{err: errors.New("denylist error")}
		svc := &loginService{userRepo: &mockLogoutUserRepo{}, sessionService: &mockLogoutSessionService{}, jtiDenylist: denylist}

		err := svc.Logout(context.Background(), tokenStr)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "denylist error")
	})
}

func TestLogout(t *testing.T) {
	t.Run("invalid token format returns nil", func(t *testing.T) {
		svc := &loginService{}
		err := svc.Logout(context.Background(), "not.a.valid.token")
		assert.NoError(t, err)
	})
}

func TestLogout_InvalidClaims(t *testing.T) {
	svc := &loginService{sessionService: &mockLogoutSessionService{}, userRepo: &mockLogoutUserRepo{}}
	err := svc.Logout(context.Background(), "eyJhbGciOiJub25lIn0.eyJzdWIiOiIxMjM0NTY3ODkwIn0.")
	require.NoError(t, err)
}
