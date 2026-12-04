package oauth

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// Mock: ClientRepository
// ---------------------------------------------------------------------------

type mockClientRepo struct {
	findByClientIDAndIdentityProviderFn   func(clientID, providerID string) (*Client, error)
	findByIDFn                            func(any, ...string) (*Client, error)
	findByIdentifierFn                    func(identifier string) (*Client, error)
	findSystemByTenantIdentifierAndNameFn func(tenantIdentifier, name string) (*Client, error)
	findSystemFn                          func() (*Client, error)
	createFn                              func(*Client) (*Client, error)
}

func (m *mockClientRepo) WithTx(_ *gorm.DB) ClientRepository { return m }
func (m *mockClientRepo) Create(_ context.Context, e *Client) (*Client, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockClientRepo) CreateOrUpdate(_ context.Context, e *Client) (*Client, error) { return e, nil }
func (m *mockClientRepo) FindSystem(_ context.Context) (*Client, error) {
	if m.findSystemFn != nil {
		return m.findSystemFn()
	}
	return nil, nil
}
func (m *mockClientRepo) FindByID(_ context.Context, id any, p ...string) (*Client, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByIdentifier(_ context.Context, identifier string) (*Client, error) {
	if m.findByIdentifierFn != nil {
		return m.findByIdentifierFn(identifier)
	}
	return nil, nil
}
func (m *mockClientRepo) FindSystemByTenantIdentifierAndName(_ context.Context, tenantIdentifier, name string) (*Client, error) {
	if m.findSystemByTenantIdentifierAndNameFn != nil {
		return m.findSystemByTenantIdentifierAndNameFn(tenantIdentifier, name)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByClientIDAndIdentityProvider(_ context.Context, clientID, providerID string) (*Client, error) {
	if m.findByClientIDAndIdentityProviderFn != nil {
		return m.findByClientIDAndIdentityProviderFn(clientID, providerID)
	}
	return nil, nil
}

func (m *mockOAuthTokenService) SetClientPermissionResolver(ClientPermissionResolver) {}

func (m *mockOAuthTokenService) SetSessionAuthContextResolver(SessionAuthContextResolver) {}
func (m *mockOAuthTokenService) SetSessionValidator(SessionValidator)                     {}

// ---------------------------------------------------------------------------
// Mock: ClientURIRepository
// ---------------------------------------------------------------------------

type mockClientURIRepo struct {
	createFn func(*ClientURI) (*ClientURI, error)
}

func (m *mockClientURIRepo) WithTx(_ *gorm.DB) ClientURIRepository { return m }
func (m *mockClientURIRepo) Create(_ context.Context, e *ClientURI) (*ClientURI, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockClientURIRepo) CreateOrUpdate(_ context.Context, e *ClientURI) (*ClientURI, error) {
	return e, nil
}
func (m *mockClientURIRepo) FindAll(p ...string) ([]ClientURI, error)           { return nil, nil }
func (m *mockClientURIRepo) FindByUUID(id any, p ...string) (*ClientURI, error) { return nil, nil }
func (m *mockClientURIRepo) FindByUUIDs(ids []string, p ...string) ([]ClientURI, error) {
	return nil, nil
}
func (m *mockClientURIRepo) FindByID(id any, p ...string) (*ClientURI, error) { return nil, nil }
func (m *mockClientURIRepo) UpdateByUUID(id, data any) (*ClientURI, error)    { return nil, nil }
func (m *mockClientURIRepo) UpdateByID(id, data any) (*ClientURI, error)      { return nil, nil }
func (m *mockClientURIRepo) DeleteByUUID(id any) error                        { return nil }
func (m *mockClientURIRepo) DeleteByID(id any) error                          { return nil }
func (m *mockClientURIRepo) Paginate(c map[string]any, pg, lim int, p ...string) (*PaginationResult[ClientURI], error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Mock: OAuthAuthorizationCodeRepository
// ---------------------------------------------------------------------------

type mockOAuthAuthCodeRepo struct {
	createFn         func(*OAuthAuthorizationCode) (*OAuthAuthorizationCode, error)
	findByCodeHashFn func(string) (*OAuthAuthorizationCode, error)
	markUsedFn       func(int64) error
}

func (m *mockOAuthAuthCodeRepo) WithTx(_ *gorm.DB) OAuthAuthorizationCodeRepository { return m }
func (m *mockOAuthAuthCodeRepo) Create(_ context.Context, e *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockOAuthAuthCodeRepo) FindByCodeHash(_ context.Context, hash string) (*OAuthAuthorizationCode, error) {
	if m.findByCodeHashFn != nil {
		return m.findByCodeHashFn(hash)
	}
	return nil, nil
}
func (m *mockOAuthAuthCodeRepo) MarkUsed(_ context.Context, id int64) error {
	if m.markUsedFn != nil {
		return m.markUsedFn(id)
	}
	return nil
}
func (m *mockOAuthAuthCodeRepo) DeleteExpired(_ context.Context, before time.Time) (int64, error) {
	return 0, nil
}
func (m *mockOAuthAuthCodeRepo) CreateOrUpdate(_ context.Context, e *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) {
	return e, nil
}
func (m *mockOAuthAuthCodeRepo) FindAll(p ...string) ([]OAuthAuthorizationCode, error) {
	return nil, nil
}
func (m *mockOAuthAuthCodeRepo) FindByUUID(id any, p ...string) (*OAuthAuthorizationCode, error) {
	return nil, nil
}
func (m *mockOAuthAuthCodeRepo) FindByUUIDs(ids []string, p ...string) ([]OAuthAuthorizationCode, error) {
	return nil, nil
}
func (m *mockOAuthAuthCodeRepo) FindByID(id any, p ...string) (*OAuthAuthorizationCode, error) {
	return nil, nil
}
func (m *mockOAuthAuthCodeRepo) UpdateByUUID(id, data any) (*OAuthAuthorizationCode, error) {
	return nil, nil
}
func (m *mockOAuthAuthCodeRepo) UpdateByID(id, data any) (*OAuthAuthorizationCode, error) {
	return nil, nil
}
func (m *mockOAuthAuthCodeRepo) DeleteByUUID(id any) error { return nil }
func (m *mockOAuthAuthCodeRepo) DeleteByID(id any) error   { return nil }
func (m *mockOAuthAuthCodeRepo) Paginate(c map[string]any, pg, lim int, p ...string) (*PaginationResult[OAuthAuthorizationCode], error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Mock: OAuthConsentChallengeRepository
// ---------------------------------------------------------------------------

type mockOAuthConsentChallRepo struct {
	createFn                func(*OAuthConsentChallenge) (*OAuthConsentChallenge, error)
	findChallengeByUUIDFn   func(uuid.UUID) (*OAuthConsentChallenge, error)
	deleteChallengeByUUIDFn func(uuid.UUID) error
}

func (m *mockOAuthConsentChallRepo) WithTx(_ *gorm.DB) OAuthConsentChallengeRepository { return m }
func (m *mockOAuthConsentChallRepo) Create(_ context.Context, e *OAuthConsentChallenge) (*OAuthConsentChallenge, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockOAuthConsentChallRepo) FindChallengeByUUID(_ context.Context, id uuid.UUID) (*OAuthConsentChallenge, error) {
	if m.findChallengeByUUIDFn != nil {
		return m.findChallengeByUUIDFn(id)
	}
	return nil, nil
}
func (m *mockOAuthConsentChallRepo) DeleteChallengeByUUID(_ context.Context, id uuid.UUID) error {
	if m.deleteChallengeByUUIDFn != nil {
		return m.deleteChallengeByUUIDFn(id)
	}
	return nil
}
func (m *mockOAuthConsentChallRepo) DeleteExpired(_ context.Context, before time.Time) (int64, error) {
	return 0, nil
}
func (m *mockOAuthConsentChallRepo) CreateOrUpdate(_ context.Context, e *OAuthConsentChallenge) (*OAuthConsentChallenge, error) {
	return e, nil
}
func (m *mockOAuthConsentChallRepo) FindAll(p ...string) ([]OAuthConsentChallenge, error) {
	return nil, nil
}
func (m *mockOAuthConsentChallRepo) FindByUUID(id any, p ...string) (*OAuthConsentChallenge, error) {
	return nil, nil
}
func (m *mockOAuthConsentChallRepo) FindByUUIDs(ids []string, p ...string) ([]OAuthConsentChallenge, error) {
	return nil, nil
}
func (m *mockOAuthConsentChallRepo) FindByID(id any, p ...string) (*OAuthConsentChallenge, error) {
	return nil, nil
}
func (m *mockOAuthConsentChallRepo) UpdateByUUID(id, data any) (*OAuthConsentChallenge, error) {
	return nil, nil
}
func (m *mockOAuthConsentChallRepo) UpdateByID(id, data any) (*OAuthConsentChallenge, error) {
	return nil, nil
}
func (m *mockOAuthConsentChallRepo) DeleteByUUID(id any) error { return nil }
func (m *mockOAuthConsentChallRepo) DeleteByID(id any) error   { return nil }
func (m *mockOAuthConsentChallRepo) Paginate(c map[string]any, pg, lim int, p ...string) (*PaginationResult[OAuthConsentChallenge], error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Mock: OAuthConsentGrantRepository
// ---------------------------------------------------------------------------

type mockOAuthConsentGrantRepo struct {
	findByUserAndClientFn   func(int64, int64) (*OAuthConsentGrant, error)
	upsertFn                func(*OAuthConsentGrant) (*OAuthConsentGrant, error)
	deleteByUserAndClientFn func(int64, int64) error
	findByUserIDFn          func(int64) ([]OAuthConsentGrant, error)
}

func (m *mockOAuthConsentGrantRepo) WithTx(_ *gorm.DB) OAuthConsentGrantRepository { return m }
func (m *mockOAuthConsentGrantRepo) FindByUserAndClient(_ context.Context, userID, clientID int64) (*OAuthConsentGrant, error) {
	if m.findByUserAndClientFn != nil {
		return m.findByUserAndClientFn(userID, clientID)
	}
	return nil, nil
}
func (m *mockOAuthConsentGrantRepo) Upsert(_ context.Context, g *OAuthConsentGrant) (*OAuthConsentGrant, error) {
	if m.upsertFn != nil {
		return m.upsertFn(g)
	}
	return g, nil
}
func (m *mockOAuthConsentGrantRepo) DeleteByUserAndClient(_ context.Context, userID, clientID int64) error {
	if m.deleteByUserAndClientFn != nil {
		return m.deleteByUserAndClientFn(userID, clientID)
	}
	return nil
}
func (m *mockOAuthConsentGrantRepo) FindByUserID(_ context.Context, userID int64) ([]OAuthConsentGrant, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockOAuthConsentGrantRepo) Create(_ context.Context, e *OAuthConsentGrant) (*OAuthConsentGrant, error) {
	return e, nil
}
func (m *mockOAuthConsentGrantRepo) CreateOrUpdate(_ context.Context, e *OAuthConsentGrant) (*OAuthConsentGrant, error) {
	return e, nil
}
func (m *mockOAuthConsentGrantRepo) FindAll(p ...string) ([]OAuthConsentGrant, error) {
	return nil, nil
}
func (m *mockOAuthConsentGrantRepo) FindByUUID(id any, p ...string) (*OAuthConsentGrant, error) {
	return nil, nil
}
func (m *mockOAuthConsentGrantRepo) FindByUUIDs(ids []string, p ...string) ([]OAuthConsentGrant, error) {
	return nil, nil
}
func (m *mockOAuthConsentGrantRepo) FindByID(id any, p ...string) (*OAuthConsentGrant, error) {
	return nil, nil
}
func (m *mockOAuthConsentGrantRepo) UpdateByUUID(id, data any) (*OAuthConsentGrant, error) {
	return nil, nil
}
func (m *mockOAuthConsentGrantRepo) UpdateByID(id, data any) (*OAuthConsentGrant, error) {
	return nil, nil
}
func (m *mockOAuthConsentGrantRepo) DeleteByUUID(id any) error { return nil }
func (m *mockOAuthConsentGrantRepo) DeleteByID(id any) error   { return nil }
func (m *mockOAuthConsentGrantRepo) Paginate(c map[string]any, pg, lim int, p ...string) (*PaginationResult[OAuthConsentGrant], error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Mock: OAuthRefreshTokenRepository
// ---------------------------------------------------------------------------

type mockOAuthRefreshTokenRepo struct {
	findByTokenHashFn func(string) (*OAuthRefreshToken, error)
	revokeByIDFn      func(int64) error
	createFn          func(*OAuthRefreshToken) (*OAuthRefreshToken, error)
	revokedFamilies   []uuid.UUID
	revokedSessions   []uuid.UUID
	revokedUserClient [][2]int64
}

func (m *mockOAuthRefreshTokenRepo) WithTx(_ *gorm.DB) OAuthRefreshTokenRepository { return m }
func (m *mockOAuthRefreshTokenRepo) FindByTokenHash(_ context.Context, hash string) (*OAuthRefreshToken, error) {
	if m.findByTokenHashFn != nil {
		return m.findByTokenHashFn(hash)
	}
	return nil, nil
}
func (m *mockOAuthRefreshTokenRepo) RevokeByID(_ context.Context, id int64) error {
	if m.revokeByIDFn != nil {
		return m.revokeByIDFn(id)
	}
	return nil
}
func (m *mockOAuthRefreshTokenRepo) FindActiveByUserAndClient(_ context.Context, userID, clientID int64) ([]OAuthRefreshToken, error) {
	return nil, nil
}
func (m *mockOAuthRefreshTokenRepo) RevokeByFamily(_ context.Context, familyID uuid.UUID) (int64, error) {
	m.revokedFamilies = append(m.revokedFamilies, familyID)
	return 0, nil
}
func (m *mockOAuthRefreshTokenRepo) RevokeByUserAndClient(_ context.Context, userID, clientID int64) (int64, error) {
	m.revokedUserClient = append(m.revokedUserClient, [2]int64{userID, clientID})
	return 0, nil
}
func (m *mockOAuthRefreshTokenRepo) RevokeByUserID(_ context.Context, userID int64) (int64, error) {
	return 0, nil
}
func (m *mockOAuthRefreshTokenRepo) RevokeBySession(_ context.Context, sessionUUID uuid.UUID) (int64, error) {
	m.revokedSessions = append(m.revokedSessions, sessionUUID)
	return 0, nil
}
func (m *mockOAuthRefreshTokenRepo) UpdateLastUsed(_ context.Context, tokenID int64) error {
	return nil
}
func (m *mockOAuthRefreshTokenRepo) DeleteExpired(_ context.Context, before time.Time) (int64, error) {
	return 0, nil
}
func (m *mockOAuthRefreshTokenRepo) CountByUserAndClient(_ context.Context, userID, clientID int64) (int64, error) {
	return 0, nil
}
func (m *mockOAuthRefreshTokenRepo) Create(_ context.Context, e *OAuthRefreshToken) (*OAuthRefreshToken, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockOAuthRefreshTokenRepo) CreateOrUpdate(_ context.Context, e *OAuthRefreshToken) (*OAuthRefreshToken, error) {
	return e, nil
}
func (m *mockOAuthRefreshTokenRepo) FindAll(p ...string) ([]OAuthRefreshToken, error) {
	return nil, nil
}
func (m *mockOAuthRefreshTokenRepo) FindByUUID(id any, p ...string) (*OAuthRefreshToken, error) {
	return nil, nil
}
func (m *mockOAuthRefreshTokenRepo) FindByUUIDs(ids []string, p ...string) ([]OAuthRefreshToken, error) {
	return nil, nil
}
func (m *mockOAuthRefreshTokenRepo) FindByID(id any, p ...string) (*OAuthRefreshToken, error) {
	return nil, nil
}
func (m *mockOAuthRefreshTokenRepo) UpdateByUUID(id, data any) (*OAuthRefreshToken, error) {
	return nil, nil
}
func (m *mockOAuthRefreshTokenRepo) UpdateByID(id, data any) (*OAuthRefreshToken, error) {
	return nil, nil
}
func (m *mockOAuthRefreshTokenRepo) DeleteByUUID(id any) error { return nil }
func (m *mockOAuthRefreshTokenRepo) DeleteByID(id any) error   { return nil }
func (m *mockOAuthRefreshTokenRepo) Paginate(c map[string]any, pg, lim int, p ...string) (*PaginationResult[OAuthRefreshToken], error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Mock: UserRepository
// ---------------------------------------------------------------------------

type mockUserRepo struct {
	findByIDFn             func(any, ...string) (*User, error)
	findByEmailFn          func(string) (*User, error)
	findBySubAndClientIDFn func(string, string) (*User, error)
}

func (m *mockUserRepo) WithTx(_ *gorm.DB) UserRepository { return m }
func (m *mockUserRepo) FindByEmail(email string) (*User, error) {
	if m.findByEmailFn != nil {
		return m.findByEmailFn(email)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByEmailAndTenantID(_ context.Context, email string, tenantID int64) (*User, error) {
	if m.findByEmailFn != nil {
		return m.findByEmailFn(email)
	}
	return nil, nil
}
func (m *mockUserRepo) FindBySubAndClientID(_ context.Context, sub, clientID string) (*User, error) {
	if m.findBySubAndClientIDFn != nil {
		return m.findBySubAndClientIDFn(sub, clientID)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByID(_ context.Context, id any, p ...string) (*User, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockUserRepo) Create(_ context.Context, e *User) (*User, error)         { return e, nil }
func (m *mockUserRepo) CreateOrUpdate(_ context.Context, e *User) (*User, error) { return e, nil }
func (m *mockUserRepo) FindAll(p ...string) ([]User, error)                      { return nil, nil }
func (m *mockUserRepo) FindByUUID(id any, p ...string) (*User, error)            { return nil, nil }
func (m *mockUserRepo) FindByUUIDs(ids []string, p ...string) ([]User, error) {
	return nil, nil
}
func (m *mockUserRepo) UpdateByUUID(id, data any) (*User, error) { return nil, nil }
func (m *mockUserRepo) UpdateByID(id, data any) (*User, error)   { return nil, nil }
func (m *mockUserRepo) DeleteByUUID(id any) error                { return nil }
func (m *mockUserRepo) DeleteByID(id any) error                  { return nil }
func (m *mockUserRepo) Paginate(c map[string]any, pg, lim int, p ...string) (*PaginationResult[User], error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Mock: UserIdentityRepository
// ---------------------------------------------------------------------------

type mockUserIdentityRepo struct {
	findByUserIDAndClientIDFn func(int64, int64) (*UserIdentity, error)
}

func (m *mockUserIdentityRepo) WithTx(_ *gorm.DB) UserIdentityRepository { return m }
func (m *mockUserIdentityRepo) FindByUserIDAndClientReachable(_ context.Context, userID, clientID int64) (*UserIdentity, error) {
	if m.findByUserIDAndClientIDFn != nil {
		return m.findByUserIDAndClientIDFn(userID, clientID)
	}
	return nil, nil
}
func (m *mockUserIdentityRepo) Create(_ context.Context, e *UserIdentity) (*UserIdentity, error) {
	return e, nil
}
func (m *mockUserIdentityRepo) CreateOrUpdate(_ context.Context, e *UserIdentity) (*UserIdentity, error) {
	return e, nil
}
func (m *mockUserIdentityRepo) FindAll(p ...string) ([]UserIdentity, error) { return nil, nil }
func (m *mockUserIdentityRepo) FindByUUID(id any, p ...string) (*UserIdentity, error) {
	return nil, nil
}
func (m *mockUserIdentityRepo) FindByUUIDs(ids []string, p ...string) ([]UserIdentity, error) {
	return nil, nil
}
func (m *mockUserIdentityRepo) FindByID(id any, p ...string) (*UserIdentity, error) {
	return nil, nil
}
func (m *mockUserIdentityRepo) UpdateByUUID(id, data any) (*UserIdentity, error) { return nil, nil }
func (m *mockUserIdentityRepo) UpdateByID(id, data any) (*UserIdentity, error)   { return nil, nil }
func (m *mockUserIdentityRepo) DeleteByUUID(id any) error                        { return nil }
func (m *mockUserIdentityRepo) DeleteByID(id any) error                          { return nil }
func (m *mockUserIdentityRepo) Paginate(c map[string]any, pg, lim int, p ...string) (*PaginationResult[UserIdentity], error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Mock: authevent.AuthEventService
// ---------------------------------------------------------------------------

type mockAuthEventService struct{}

func (m *mockAuthEventService) Log(_ context.Context, _ authevent.AuthEventInput) {}
func (m *mockAuthEventService) FindPaginated(_ context.Context, _ authevent.AuthEventRepositoryGetFilter) (*authevent.PaginationResult[authevent.AuthEventServiceDataResult], error) {
	return &authevent.PaginationResult[authevent.AuthEventServiceDataResult]{}, nil
}
func (m *mockAuthEventService) FindByUUID(_ context.Context, _ int64, _ uuid.UUID) (*authevent.AuthEventServiceDataResult, error) {
	return nil, nil
}
func (m *mockAuthEventService) CountByEventType(_ context.Context, _ string, _ int64) (int64, error) {
	return 0, nil
}
func (m *mockAuthEventService) DeleteOlderThan(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}
func (m *mockAuthEventService) Shutdown() {}

// recordingAuthEventService records every logged event.
type recordingAuthEventService struct {
	mockAuthEventService
	events []authevent.AuthEventInput
}

func (m *recordingAuthEventService) Log(_ context.Context, in authevent.AuthEventInput) {
	m.events = append(m.events, in)
}

// ---------------------------------------------------------------------------
// Mock: OAuthTokenService (handler tests)
// ---------------------------------------------------------------------------

type mockOAuthTokenService struct {
	exchangeFn   func(context.Context, OAuthTokenRequestDTO, OAuthClientCredentials) (*OAuthTokenResult, *apperror.OAuthError)
	revokeFn     func(context.Context, OAuthRevokeRequestDTO, OAuthClientCredentials) *apperror.OAuthError
	introspectFn func(context.Context, OAuthIntrospectRequestDTO, OAuthClientCredentials) (*OAuthIntrospectResponseDTO, *apperror.OAuthError)
}

func (m *mockOAuthTokenService) IntrospectAsClient(context.Context, OAuthIntrospectRequestDTO, string) (*OAuthIntrospectResponseDTO, *apperror.OAuthError) {
	return nil, nil
}

func (m *mockOAuthTokenService) Exchange(ctx context.Context, req OAuthTokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResult, *apperror.OAuthError) {
	if m.exchangeFn != nil {
		return m.exchangeFn(ctx, req, creds)
	}
	return nil, nil
}
func (m *mockOAuthTokenService) Revoke(ctx context.Context, req OAuthRevokeRequestDTO, creds OAuthClientCredentials) *apperror.OAuthError {
	if m.revokeFn != nil {
		return m.revokeFn(ctx, req, creds)
	}
	return nil
}
func (m *mockOAuthTokenService) Introspect(ctx context.Context, req OAuthIntrospectRequestDTO, creds OAuthClientCredentials) (*OAuthIntrospectResponseDTO, *apperror.OAuthError) {
	if m.introspectFn != nil {
		return m.introspectFn(ctx, req, creds)
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// Mock: OAuthConsentService (handler tests)
// ---------------------------------------------------------------------------

type mockOAuthConsentService struct {
	listGrantsFn  func(context.Context, int64) ([]OAuthConsentGrantResponseDTO, error)
	revokeGrantFn func(context.Context, uuid.UUID, int64) error
}

func (m *mockOAuthConsentService) ListGrants(ctx context.Context, userID int64) ([]OAuthConsentGrantResponseDTO, error) {
	if m.listGrantsFn != nil {
		return m.listGrantsFn(ctx, userID)
	}
	return nil, nil
}
func (m *mockOAuthConsentService) RevokeGrant(ctx context.Context, grantUUID uuid.UUID, userID int64) error {
	if m.revokeGrantFn != nil {
		return m.revokeGrantFn(ctx, grantUUID, userID)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Mock: OAuthAuthorizeService (handler tests)
// ---------------------------------------------------------------------------

type mockOAuthAuthorizeService struct {
	authorizeFn           func(context.Context, OAuthAuthorizeRequestDTO, int64) (*OAuthAuthorizeResult, *apperror.OAuthError)
	startBrokerFn         func(context.Context, OAuthAuthorizeRequestDTO) (*OAuthAuthorizeResult, *apperror.OAuthError)
	handleCallbackFn      func(context.Context, string, string, string) (string, string, *apperror.OAuthError)
	resolveBrokerErrFn    func(context.Context, string, string, string, string) string
	prepareAuthorizeFn    func(context.Context, OAuthAuthorizeRequestDTO) *apperror.OAuthError
	prepareAuthSignupFn   func(context.Context, OAuthAuthorizeRequestDTO) (string, string, *apperror.OAuthError)
	continueAuthorizeFn   func(context.Context, string, string, int64, int64) (*OAuthAuthorizeResult, *apperror.OAuthError)
	getConsentChallengeFn func(context.Context, uuid.UUID, int64) (*OAuthConsentChallengeResponseDTO, error)
	handleConsentFn       func(context.Context, OAuthConsentDecisionDTO, int64) (*OAuthConsentDecisionResult, *apperror.OAuthError)
}

func (m *mockOAuthAuthorizeService) Authorize(ctx context.Context, req OAuthAuthorizeRequestDTO, userID int64, tenantID int64) (*OAuthAuthorizeResult, *apperror.OAuthError) {
	if m.authorizeFn != nil {
		return m.authorizeFn(ctx, req, userID)
	}
	return nil, nil
}
func (m *mockOAuthAuthorizeService) StartBroker(ctx context.Context, req OAuthAuthorizeRequestDTO) (*OAuthAuthorizeResult, *apperror.OAuthError) {
	if m.startBrokerFn != nil {
		return m.startBrokerFn(ctx, req)
	}
	return &OAuthAuthorizeResult{RedirectURI: "https://idp.example.com/authorize?client_id=upstream"}, nil
}
func (m *mockOAuthAuthorizeService) HandleCallback(ctx context.Context, idpIdentifier, code, state string) (string, string, *apperror.OAuthError) {
	if m.handleCallbackFn != nil {
		return m.handleCallbackFn(ctx, idpIdentifier, code, state)
	}
	return "https://app.example.com/cb?code=maintainerd-code&state=abc", "", nil
}
func (m *mockOAuthAuthorizeService) ResolveBrokerErrorRedirect(ctx context.Context, idpIdentifier, state, errCode, errDesc string) string {
	if m.resolveBrokerErrFn != nil {
		return m.resolveBrokerErrFn(ctx, idpIdentifier, state, errCode, errDesc)
	}
	return "https://identity.example.com/login?error=" + errCode
}
func (m *mockOAuthAuthorizeService) PrepareAuthorize(ctx context.Context, req OAuthAuthorizeRequestDTO) *apperror.OAuthError {
	if m.prepareAuthorizeFn != nil {
		return m.prepareAuthorizeFn(ctx, req)
	}
	return nil
}
func (m *mockOAuthAuthorizeService) GetConsentChallenge(ctx context.Context, challengeUUID uuid.UUID, userID int64) (*OAuthConsentChallengeResponseDTO, error) {
	if m.getConsentChallengeFn != nil {
		return m.getConsentChallengeFn(ctx, challengeUUID, userID)
	}
	return nil, nil
}
func (m *mockOAuthAuthorizeService) HandleConsent(ctx context.Context, decision OAuthConsentDecisionDTO, userID int64) (*OAuthConsentDecisionResult, *apperror.OAuthError) {
	if m.handleConsentFn != nil {
		return m.handleConsentFn(ctx, decision, userID)
	}
	return nil, nil
}
func (m *mockOAuthAuthorizeService) PrepareAuthorizeSignup(ctx context.Context, req OAuthAuthorizeRequestDTO) (string, string, *apperror.OAuthError) {
	if m.prepareAuthSignupFn != nil {
		return m.prepareAuthSignupFn(ctx, req)
	}
	return "", "", nil
}
func (m *mockOAuthAuthorizeService) ContinueAuthorize(ctx context.Context, requestID string, bindingSecret string, userID int64, tenantID int64) (*OAuthAuthorizeResult, *apperror.OAuthError) {
	if m.continueAuthorizeFn != nil {
		return m.continueAuthorizeFn(ctx, requestID, bindingSecret, userID, tenantID)
	}
	return nil, nil
}
func (m *mockOAuthAuthorizeService) BrokerResume(_ context.Context, _ BrokerResumeRequestDTO, _, _ int64) (*BrokerResumeResult, *apperror.OAuthError) {
	return nil, nil
}

type mockBrokerProviderResolver struct {
	resolveFn func(ctx context.Context, idpIdentifier string) (*BrokerProvider, error)
	samlFn    func(ctx context.Context, idpIdentifier, brokerState string) (string, error)
}

func (m *mockBrokerProviderResolver) BrokerSAMLRequestURL(ctx context.Context, idpIdentifier, brokerState string) (string, error) {
	if m.samlFn != nil {
		return m.samlFn(ctx, idpIdentifier, brokerState)
	}
	return "https://idp.example.com/saml/sso?SAMLRequest=x&RelayState=" + brokerState, nil
}

func (m *mockBrokerProviderResolver) ResolveBrokerProvider(ctx context.Context, idpIdentifier string) (*BrokerProvider, error) {
	if m.resolveFn != nil {
		return m.resolveFn(ctx, idpIdentifier)
	}
	return &BrokerProvider{AuthorizationEndpoint: "https://idp.example.com/authorize", ClientID: "upstream-client"}, nil
}

type mockBrokerCallbackResolver struct {
	resolveFn func(ctx context.Context, idpID int64, code, pkceVerifier, nonce, redirectURI string, clientID int64, mfaPending bool) (*BrokerResolvedUser, error)
}

func (m *mockBrokerCallbackResolver) ResolveBrokerUser(ctx context.Context, idpID int64, code, pkceVerifier, nonce, redirectURI string, clientID int64, mfaPending bool) (*BrokerResolvedUser, error) {
	if m.resolveFn != nil {
		return m.resolveFn(ctx, idpID, code, pkceVerifier, nonce, redirectURI, clientID, mfaPending)
	}
	return &BrokerResolvedUser{UserID: 10, UserUUID: uuid.New(), IdentitySub: "broker-sub", SessionID: uuid.NewString()}, nil
}

type mockOAuthConnectionsService struct {
	listFn func(clientID string) (*OAuthConnectionsResult, error)
}

func (m *mockOAuthConnectionsService) ListConnections(_ context.Context, clientID string) (*OAuthConnectionsResult, error) {
	if m.listFn != nil {
		return m.listFn(clientID)
	}
	return &OAuthConnectionsResult{}, nil
}

// ---------------------------------------------------------------------------
// Mock: AccessTokenMinter
// ---------------------------------------------------------------------------

// mockAccessTokenMinter delegates to the real minter unless mintFn is set.
type mockAccessTokenMinter struct {
	mintFn func(context.Context, jwt.AccessTokenRequest) (string, error)
}

func (m *mockAccessTokenMinter) MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error) {
	if m.mintFn != nil {
		return m.mintFn(ctx, req)
	}
	return jwt.Minter{}.MintAccessToken(ctx, req)
}
