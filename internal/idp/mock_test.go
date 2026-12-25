package idp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestMain installs a valid 32-byte AES-256 key for the whole idp test package so
// encrypt/decrypt round-trips (encryptProviderClientSecret, the strict federation
// decrypt path) work without every test wiring the key by hand. Individual tests
// that need a different key or an override still set config.AppEncryptionKey() /
// crypto.EncryptAtRest locally and restore it in cleanup.
func TestMain(m *testing.M) {
	config.ReplaceAppEncryptionKey([]byte("0123456789abcdef0123456789abcdef"))
	os.Exit(m.Run())
}

var (
	errNotFound   = apperror.NewNotFoundWithReason("not found")
	errValidation = apperror.NewValidation("validation error")
)

const tenantID int64 = 1

// testActorUserID is the acting user's internal id, mirrored by both the request
// auth context (withTenantAndUser) and the actor the user repo mock resolves, so
// audit-actor and created_by/updated_by assertions line up.
const testActorUserID int64 = 42

var (
	testTenantUUID = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	testUserUUID   = uuid.MustParse("00000000-0000-0000-0000-000000000002")
)

// captureAuditLogger keeps every audit row a service writes. With db set, it
// also notes whether each row was written inside the transaction ctx carries.
type captureAuditLogger struct {
	entries []auditlog.LogEntry
	db      *gorm.DB
	inTx    []bool
}

func (c *captureAuditLogger) Log(ctx context.Context, entry auditlog.LogEntry) error {
	c.entries = append(c.entries, entry)
	if c.db != nil {
		_, tx := database.Conn(ctx, c.db).Statement.ConnPool.(gorm.TxCommitter)
		c.inTx = append(c.inTx, tx)
	}
	return nil
}

// testAudit is a service's required recorder, capturing into the logger.
func testAudit(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(l, nil)
	require.NoError(t, err)
	return rec, l
}

func noopAudit(t *testing.T) *auditlog.Recorder {
	t.Helper()
	rec, _ := testAudit(t)
	return rec
}

// newTestIDPService builds the provider service through its constructor.
func newTestIDPService(t *testing.T, d IdentityProviderServiceDeps) IdentityProviderService {
	t.Helper()
	if d.Audit == nil {
		d.Audit = noopAudit(t)
	}
	svc, err := NewIdentityProviderService(d)
	require.NoError(t, err)
	return svc
}

func newMockGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	gormDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	return gormDB, mock
}

func newMockGormDBRegex(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	gormDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	return gormDB, mock
}

func withTenant(r *http.Request) *http.Request {
	return middleware.WithAuthContext(r, &authctx.AuthContext{
		Tenant: &authctx.AuthTenant{TenantID: tenantID, TenantUUID: testTenantUUID},
	})
}

func withTenantAndUser(r *http.Request) *http.Request {
	return middleware.WithAuthContext(r, &authctx.AuthContext{
		Tenant: &authctx.AuthTenant{TenantID: tenantID, TenantUUID: testTenantUUID},
		User:   &authctx.AuthUser{UserID: testActorUserID, UserUUID: testUserUUID},
	})
}

// decodeEnvelopeData decodes the "data" member of the standard success envelope
// ({success, data, message}) into T. Handler success tests must assert the body,
// not just the status code, so this keeps that one line long.
func decodeEnvelopeData[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Message string          `json:"message"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&env))
	require.True(t, env.Success, "expected a success envelope, got: %s", w.Body.String())
	var out T
	require.NoError(t, json.Unmarshal(env.Data, &out))
	return out
}

// decodeEnvelopeDataMap decodes the envelope's "data" into a generic map so a
// test can assert on the *absence* of a field (e.g. the lean list projection
// must not carry required_fields), which a typed decode cannot express.
func decodeEnvelopeDataMap(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	return decodeEnvelopeData[map[string]any](t, w)
}

func withChiParam(r *http.Request, key, val string) *http.Request {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil {
		rctx = chi.NewRouteContext()
	}
	rctx.URLParams.Add(key, val)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func badJSONReq(t *testing.T, method, target string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader("{bad json"))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func jsonReq(t *testing.T, method, url string, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	r := httptest.NewRequest(method, url, &buf)
	r.Header.Set("Content-Type", "application/json")
	return r
}

func validPagination() PaginationRequestDTO {
	return PaginationRequestDTO{Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc}
}

type mockBaseRepo[T any] struct{}

func (m *mockBaseRepo[T]) Create(_ context.Context, e *T) (*T, error)         { return e, nil }
func (m *mockBaseRepo[T]) CreateOrUpdate(_ context.Context, e *T) (*T, error) { return e, nil }
func (m *mockBaseRepo[T]) FindAll(_ context.Context, preloads ...string) ([]T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) FindByUUID(_ context.Context, id any, p ...string) (*T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) FindByUUIDs(_ context.Context, ids []string, p ...string) ([]T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) FindByID(_ context.Context, id any, p ...string) (*T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) UpdateByUUID(_ context.Context, id, data any) (*T, error) { return nil, nil }
func (m *mockBaseRepo[T]) UpdateByID(_ context.Context, id, data any) (*T, error)   { return nil, nil }
func (m *mockBaseRepo[T]) DeleteByUUID(_ context.Context, id any) error             { return nil }
func (m *mockBaseRepo[T]) DeleteByID(_ context.Context, id any) error               { return nil }
func (m *mockBaseRepo[T]) Paginate(_ context.Context, c map[string]any, page, limit int, p ...string) (*PaginationResult[T], error) {
	return nil, nil
}

type mockIdentityProviderRepo struct {
	mockBaseRepo[IdentityProvider]
	findByUUIDFn              func(any, ...string) (*IdentityProvider, error)
	findByUUIDSafeFn          func(any, ...string) (*IdentityProvider, error)
	lockByUUIDFn              func(any) error
	findByNameFn              func(string, int64) (*IdentityProvider, error)
	findByIdentifierFn        func(string) (*IdentityProvider, error)
	findByIDFn                func(any, ...string) (*IdentityProvider, error)
	findDefaultByTenantIDFn   func(int64) (*IdentityProvider, error)
	findSystemByTenantIDFn    func(int64) (*IdentityProvider, error)
	findByTenantAndProviderFn func(int64, string) (*IdentityProvider, error)
	findAllByTenantIDFn       func(int64) ([]IdentityProvider, error)
	findPaginatedFn           func(IdentityProviderRepositoryGetFilter) (*PaginationResult[IdentityProvider], error)
	createOrUpdateFn          func(*IdentityProvider) (*IdentityProvider, error)
	deleteByUUIDFn            func(any) error
	updateByIDFn              func(id, data any) (*IdentityProvider, error)
	countByStatusFn           func(tenantID int64, status string) (int64, error)
}

func (m *mockIdentityProviderRepo) FindByUUID(_ context.Context, id any, p ...string) (*IdentityProvider, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) LockByUUID(_ context.Context, id any) error {
	if m.lockByUUIDFn != nil {
		return m.lockByUUIDFn(id)
	}
	return nil
}
func (m *mockIdentityProviderRepo) FindByUUIDSafe(_ context.Context, id any, p ...string) (*IdentityProvider, error) {
	if m.findByUUIDSafeFn != nil {
		return m.findByUUIDSafeFn(id, p...)
	}
	// Default to the regular find so existing tests that only stub findByUUIDFn
	// continue to exercise the read path.
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindByID(_ context.Context, id any, p ...string) (*IdentityProvider, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) UpdateByID(_ context.Context, id, data any) (*IdentityProvider, error) {
	if m.updateByIDFn != nil {
		return m.updateByIDFn(id, data)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) CreateOrUpdate(_ context.Context, e *IdentityProvider) (*IdentityProvider, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockIdentityProviderRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockIdentityProviderRepo) FindByName(_ context.Context, name string, tenantID int64) (*IdentityProvider, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindByIdentifier(_ context.Context, identifier string) (*IdentityProvider, error) {
	if m.findByIdentifierFn != nil {
		return m.findByIdentifierFn(identifier)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindFederatedByIssuerAndAudiences(context.Context, string, []string) ([]IdentityProvider, error) {
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindDefaultByTenantID(_ context.Context, tenantID int64) (*IdentityProvider, error) {
	if m.findDefaultByTenantIDFn != nil {
		return m.findDefaultByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindSystemByTenantID(_ context.Context, tenantID int64) (*IdentityProvider, error) {
	if m.findSystemByTenantIDFn != nil {
		return m.findSystemByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindByTenantAndProvider(_ context.Context, tenantID int64, provider string) (*IdentityProvider, error) {
	if m.findByTenantAndProviderFn != nil {
		return m.findByTenantAndProviderFn(tenantID, provider)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindAllByTenantID(_ context.Context, tenantID int64) ([]IdentityProvider, error) {
	if m.findAllByTenantIDFn != nil {
		return m.findAllByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockIdentityProviderRepo) FindPaginated(_ context.Context, f IdentityProviderRepositoryGetFilter) (*PaginationResult[IdentityProvider], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[IdentityProvider]{}, nil
}

type mockIdentityProviderEmailDomainRepo struct {
	findByTenantAndDomainFn func(int64, string) (*IdentityProviderEmailDomain, error)
	findByProviderIDFn      func(int64) ([]IdentityProviderEmailDomain, error)
	replaceForProviderFn    func(int64, int64, []string) error
}

func (m *mockIdentityProviderEmailDomainRepo) FindByTenantAndDomain(_ context.Context, tenantID int64, domain string) (*IdentityProviderEmailDomain, error) {
	if m.findByTenantAndDomainFn != nil {
		return m.findByTenantAndDomainFn(tenantID, domain)
	}
	return nil, nil
}
func (m *mockIdentityProviderEmailDomainRepo) FindByProviderID(_ context.Context, idpID int64) ([]IdentityProviderEmailDomain, error) {
	if m.findByProviderIDFn != nil {
		return m.findByProviderIDFn(idpID)
	}
	return nil, nil
}
func (m *mockIdentityProviderEmailDomainRepo) ReplaceForProvider(_ context.Context, tenantID, idpID int64, domains []string) error {
	if m.replaceForProviderFn != nil {
		return m.replaceForProviderFn(tenantID, idpID, domains)
	}
	return nil
}

type mockIdentityProviderAllowedAudienceRepo struct {
	findByProviderIDFn   func(int64) ([]IdentityProviderAllowedAudience, error)
	replaceForProviderFn func(int64, int64, []string) error
}

func (m *mockIdentityProviderAllowedAudienceRepo) FindByProviderID(_ context.Context, idpID int64) ([]IdentityProviderAllowedAudience, error) {
	if m.findByProviderIDFn != nil {
		return m.findByProviderIDFn(idpID)
	}
	return nil, nil
}
func (m *mockIdentityProviderAllowedAudienceRepo) ReplaceForProvider(_ context.Context, tenantID, idpID int64, audiences []string) error {
	if m.replaceForProviderFn != nil {
		return m.replaceForProviderFn(tenantID, idpID, audiences)
	}
	return nil
}

type mockRegistrationFlowRepo struct {
	mockBaseRepo[RegistrationFlow]
	findByUUIDFn                func(any, ...string) (*RegistrationFlow, error)
	findByIDFn                  func(any, ...string) (*RegistrationFlow, error)
	findPaginatedFn             func(RegistrationFlowRepositoryGetFilter) (*PaginationResult[RegistrationFlow], error)
	findByUUIDAndTenantIDFn     func(uuid.UUID, int64, ...string) (*RegistrationFlow, error)
	findByNameAndClientTenantFn func(string, int64, int64) (*RegistrationFlow, error)
	findByNameAndTenantIDFn     func(string, int64) (*RegistrationFlow, error)
	createFn                    func(*RegistrationFlow) (*RegistrationFlow, error)
	createOrUpdateFn            func(*RegistrationFlow) (*RegistrationFlow, error)
	deleteByUUIDFn              func(any) error
	updateByIDFn                func(id, data any) (*RegistrationFlow, error)
}

func (m *mockRegistrationFlowRepo) Create(_ context.Context, e *RegistrationFlow) (*RegistrationFlow, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockRegistrationFlowRepo) UpdateByID(_ context.Context, id, data any) (*RegistrationFlow, error) {
	if m.updateByIDFn != nil {
		return m.updateByIDFn(id, data)
	}
	return nil, nil
}
func (m *mockRegistrationFlowRepo) CreateOrUpdate(_ context.Context, e *RegistrationFlow) (*RegistrationFlow, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockRegistrationFlowRepo) FindByUUID(id any, p ...string) (*RegistrationFlow, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockRegistrationFlowRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockRegistrationFlowRepo) FindPaginated(_ context.Context, f RegistrationFlowRepositoryGetFilter) (*PaginationResult[RegistrationFlow], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[RegistrationFlow]{}, nil
}
func (m *mockRegistrationFlowRepo) FindByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64, p ...string) (*RegistrationFlow, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(id, tenantID, p...)
	}
	return nil, nil
}
func (m *mockRegistrationFlowRepo) FindByID(_ context.Context, id any, p ...string) (*RegistrationFlow, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockRegistrationFlowRepo) FindByNameAndClientTenant(_ context.Context, name string, clientID, tenantID int64) (*RegistrationFlow, error) {
	if m.findByNameAndClientTenantFn != nil {
		return m.findByNameAndClientTenantFn(name, clientID, tenantID)
	}
	return nil, nil
}
func (m *mockRegistrationFlowRepo) FindByNameAndTenantID(_ context.Context, name string, tenantID int64) (*RegistrationFlow, error) {
	if m.findByNameAndTenantIDFn != nil {
		return m.findByNameAndTenantIDFn(name, tenantID)
	}
	return nil, nil
}

type mockRegistrationFlowRoleRepo struct {
	mockBaseRepo[RegistrationFlowRole]
	findByRegistrationFlowIDFn            func(int64) ([]RegistrationFlowRole, error)
	findByRegistrationFlowIDPaginatedFn   func(int64, int, int) (*PaginationResult[RegistrationFlowRole], error)
	deleteByRegistrationFlowIDAndRoleIDFn func(int64, int64) error
	deleteByRegistrationFlowIDFn          func(int64) error
	findByRegistrationFlowIDAndRoleIDFn   func(int64, int64) (*RegistrationFlowRole, error)
	findRoleIDsByRegistrationFlowIDFn     func(int64) ([]int64, error)
	createFn                              func(*RegistrationFlowRole) (*RegistrationFlowRole, error)
}

func (m *mockRegistrationFlowRoleRepo) FindRoleIDsByRegistrationFlowID(_ context.Context, id int64) ([]int64, error) {
	if m.findRoleIDsByRegistrationFlowIDFn != nil {
		return m.findRoleIDsByRegistrationFlowIDFn(id)
	}
	return nil, nil
}

func (m *mockRegistrationFlowRoleRepo) Create(_ context.Context, e *RegistrationFlowRole) (*RegistrationFlowRole, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockRegistrationFlowRoleRepo) FindByRegistrationFlowID(_ context.Context, registrationFlowID int64) ([]RegistrationFlowRole, error) {
	if m.findByRegistrationFlowIDFn != nil {
		return m.findByRegistrationFlowIDFn(registrationFlowID)
	}
	return nil, nil
}
func (m *mockRegistrationFlowRoleRepo) FindByRegistrationFlowIDPaginated(_ context.Context, registrationFlowID int64, page, limit int) (*PaginationResult[RegistrationFlowRole], error) {
	if m.findByRegistrationFlowIDPaginatedFn != nil {
		return m.findByRegistrationFlowIDPaginatedFn(registrationFlowID, page, limit)
	}
	return &PaginationResult[RegistrationFlowRole]{}, nil
}
func (m *mockRegistrationFlowRoleRepo) DeleteByRegistrationFlowIDAndRoleID(_ context.Context, registrationFlowID, roleID int64) error {
	if m.deleteByRegistrationFlowIDAndRoleIDFn != nil {
		return m.deleteByRegistrationFlowIDAndRoleIDFn(registrationFlowID, roleID)
	}
	return nil
}
func (m *mockRegistrationFlowRoleRepo) DeleteByRegistrationFlowID(_ context.Context, registrationFlowID int64) error {
	if m.deleteByRegistrationFlowIDFn != nil {
		return m.deleteByRegistrationFlowIDFn(registrationFlowID)
	}
	return nil
}
func (m *mockRegistrationFlowRoleRepo) FindByRegistrationFlowIDAndRoleID(_ context.Context, registrationFlowID, roleID int64) (*RegistrationFlowRole, error) {
	if m.findByRegistrationFlowIDAndRoleIDFn != nil {
		return m.findByRegistrationFlowIDAndRoleIDFn(registrationFlowID, roleID)
	}
	return nil, nil
}

type mockTenantRepo struct {
	mockBaseRepo[Tenant]
	findByUUIDFn func(any, ...string) (*Tenant, error)
}

func (m *mockTenantRepo) FindByUUID(_ context.Context, id any, p ...string) (*Tenant, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}

// mockActorReader serves the provider and registration-flow services' actor
// lookups (user.ActorService in production).
type mockActorReader struct {
	findActorFn func(uuid.UUID) (*shared.ActorRef, error)
}

func (m *mockActorReader) FindActor(_ context.Context, id uuid.UUID) (*shared.ActorRef, error) {
	if m.findActorFn != nil {
		return m.findActorFn(id)
	}
	return nil, nil
}

type mockUserRepo struct {
	mockBaseRepo[User]
	findByUUIDFn             func(any, ...string) (*User, error)
	findByIDFn               func(any, ...string) (*User, error)
	findByEmailFn            func(string) (*User, error)
	findByEmailAndTenantIDFn func(string, int64) (*User, error)
	createFn                 func(*User) (*User, error)
	findByUsernameFn         func(string, int64) (*User, error)
}

func (m *mockUserRepo) FindByUsernameAndTenantID(_ context.Context, username string, tenantID int64) (*User, error) {
	if m.findByUsernameFn != nil {
		return m.findByUsernameFn(username, tenantID)
	}
	return nil, nil
}
func (m *mockUserRepo) Create(_ context.Context, e *User) (*User, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockUserRepo) FindByUUID(_ context.Context, id any, p ...string) (*User, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByID(_ context.Context, id any, p ...string) (*User, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByEmail(email string) (*User, error) {
	if m.findByEmailFn != nil {
		return m.findByEmailFn(email)
	}
	return nil, nil
}
func (m *mockUserRepo) FindByEmailAndTenantID(_ context.Context, email string, tenantID int64) (*User, error) {
	if m.findByEmailAndTenantIDFn != nil {
		return m.findByEmailAndTenantIDFn(email, tenantID)
	}
	return nil, nil
}

type mockClientRepo struct {
	mockBaseRepo[Client]
	findByUUIDFn                        func(any, ...string) (*Client, error)
	findByIDFn                          func(any, ...string) (*Client, error)
	findSystemFn                        func() (*Client, error)
	findByClientIDAndIdentityProviderFn func(string, string) (*Client, error)
	findTokenExchangeGrantFn            func(string, string) (*TokenExchangeGrant, error)
	findRedirectURIsFn                  func(int64) ([]ClientURI, error)
}

func (m *mockClientRepo) FindRedirectURIs(_ context.Context, clientID int64) ([]ClientURI, error) {
	if m.findRedirectURIsFn != nil {
		return m.findRedirectURIsFn(clientID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByUUID(_ context.Context, id any, p ...string) (*Client, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByID(_ context.Context, id any, p ...string) (*Client, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	return nil, nil
}

// FindTokenExchangeGrant defaults to a granted public client, so tests about
// the rest of the exchange need not set it.
func (m *mockClientRepo) FindTokenExchangeGrant(_ context.Context, clientID, identityProviderIdentifier string) (*TokenExchangeGrant, error) {
	if m.findTokenExchangeGrantFn != nil {
		return m.findTokenExchangeGrantFn(clientID, identityProviderIdentifier)
	}
	return &TokenExchangeGrant{AllowTokenExchange: true, TokenEndpointAuthMethod: "none"}, nil
}
func (m *mockClientRepo) FindByClientIDAndIdentityProvider(_ context.Context, clientID, identityProviderIdentifier string) (*Client, error) {
	if m.findByClientIDAndIdentityProviderFn != nil {
		return m.findByClientIDAndIdentityProviderFn(clientID, identityProviderIdentifier)
	}
	return nil, nil
}

// mockUserRoleRepo backs the grantable-role cap: assertRolesGrantable asks it
// whether the acting user already possesses each role being attached to a flow.
type mockUserRoleRepo struct {
	mockBaseRepo[UserRole]
	findByUserIDFn            func(int64) ([]UserRole, error)
	findByUserIDAndRoleIDFn   func(int64, int64) (*UserRole, error)
	deleteByUserIDAndRoleIDFn func(int64, int64) error
}

func (m *mockUserRoleRepo) FindByUserID(_ context.Context, userID int64) ([]UserRole, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(userID)
	}
	return nil, nil
}
func (m *mockUserRoleRepo) FindByUserIDAndRoleID(_ context.Context, userID, roleID int64) (*UserRole, error) {
	if m.findByUserIDAndRoleIDFn != nil {
		return m.findByUserIDAndRoleIDFn(userID, roleID)
	}
	return nil, nil
}
func (m *mockUserRoleRepo) DeleteByUserIDAndRoleID(_ context.Context, userID, roleID int64) error {
	if m.deleteByUserIDAndRoleIDFn != nil {
		return m.deleteByUserIDAndRoleIDFn(userID, roleID)
	}
	return nil
}

// mockRegistrationFlowInviteCounter stands in for the invite domain's pending
// count so flow deletion can be tested without the invite tables.
type mockRegistrationFlowInviteCounter struct {
	countPendingByRegistrationFlowIDFn func(int64) (int64, error)
	tenantID                           int64
}

func (m *mockRegistrationFlowInviteCounter) CountPendingByRegistrationFlowID(_ context.Context, tenantID, registrationFlowID int64) (int64, error) {
	m.tenantID = tenantID
	if m.countPendingByRegistrationFlowIDFn != nil {
		return m.countPendingByRegistrationFlowIDFn(registrationFlowID)
	}
	return 0, nil
}

type mockRoleRepo struct {
	mockBaseRepo[Role]
	findByUUIDFn            func(any, ...string) (*Role, error)
	findByNameAndTenantIDFn func(string, int64) (*Role, error)
	findPaginatedFn         func(RoleRepositoryGetFilter) (*PaginationResult[Role], error)
}

func (m *mockRoleRepo) FindByUUID(_ context.Context, id any, p ...string) (*Role, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockRoleRepo) FindByNameAndTenantID(_ context.Context, name string, tenantID int64) (*Role, error) {
	if m.findByNameAndTenantIDFn != nil {
		return m.findByNameAndTenantIDFn(name, tenantID)
	}
	return nil, nil
}
func (m *mockRoleRepo) FindPaginated(_ context.Context, f RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Role]{}, nil
}

type mockIdentityProviderService struct {
	getFn             func(IdentityProviderServiceGetFilter) (*IdentityProviderServiceGetResult, error)
	getByUUIDFn       func(uuid.UUID, int64) (*IdentityProviderServiceDataResult, error)
	createFn          func(IdentityProviderCreateInput) (*IdentityProviderServiceDataResult, error)
	updateFn          func(IdentityProviderUpdateInput) (*IdentityProviderServiceDataResult, error)
	setStatusByUUIDFn func(uuid.UUID, string, int64, uuid.UUID) (*IdentityProviderServiceDataResult, error)
	deleteByUUIDFn    func(uuid.UUID, int64, uuid.UUID) (*IdentityProviderServiceDataResult, error)
}

func (m *mockIdentityProviderService) Get(_ context.Context, f IdentityProviderServiceGetFilter) (*IdentityProviderServiceGetResult, error) {
	if m.getFn != nil {
		return m.getFn(f)
	}
	return &IdentityProviderServiceGetResult{}, nil
}
func (m *mockIdentityProviderService) GetByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*IdentityProviderServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id, tenantID)
	}
	return nil, nil
}
func (m *mockIdentityProviderService) Create(_ context.Context, in IdentityProviderCreateInput) (*IdentityProviderServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(in)
	}
	return nil, nil
}
func (m *mockIdentityProviderService) Update(_ context.Context, in IdentityProviderUpdateInput) (*IdentityProviderServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(in)
	}
	return nil, nil
}
func (m *mockIdentityProviderService) SetStatusByUUID(_ context.Context, id uuid.UUID, status string, tenantID int64, actorUserUUID uuid.UUID) (*IdentityProviderServiceDataResult, error) {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, status, tenantID, actorUserUUID)
	}
	return nil, nil
}
func (m *mockIdentityProviderService) DeleteByUUID(_ context.Context, id uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*IdentityProviderServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id, tenantID, actorUserUUID)
	}
	return nil, nil
}

// mockRegistrationFlowService implements RegistrationFlowService for handler
// tests. Every method guards its function field and returns a *safe* zero value:
// the data-returning methods hand back a non-nil empty result because the
// handler dereferences the result on the success path — a nil would panic
// instead of failing the assertion, which is how a real defect once hid here.
type mockRegistrationFlowService struct {
	getFn         func(RegistrationFlowServiceGetFilter) (*RegistrationFlowServiceListResult, error)
	getByUUIDFn   func(uuid.UUID, int64) (*RegistrationFlowServiceDataResult, error)
	createFn      func(RegistrationFlowCreateInput) (*RegistrationFlowServiceDataResult, error)
	updateFn      func(RegistrationFlowUpdateInput) (*RegistrationFlowServiceDataResult, error)
	setStatusFn   func(uuid.UUID, int64, uuid.UUID, string) (*RegistrationFlowServiceDataResult, error)
	deleteFn      func(uuid.UUID, int64, uuid.UUID) (*RegistrationFlowServiceDataResult, error)
	assignRolesFn func(uuid.UUID, int64, uuid.UUID, []uuid.UUID) ([]RegistrationFlowRoleServiceDataResult, error)
	getRolesFn    func(uuid.UUID, int64, int, int) (*RegistrationFlowRoleServiceListResult, error)
	removeRoleFn  func(uuid.UUID, int64, uuid.UUID, uuid.UUID) (*RegistrationFlowServiceDataResult, error)
}

func (m *mockRegistrationFlowService) Get(_ context.Context, filter RegistrationFlowServiceGetFilter) (*RegistrationFlowServiceListResult, error) {
	if m.getFn != nil {
		return m.getFn(filter)
	}
	return &RegistrationFlowServiceListResult{}, nil
}
func (m *mockRegistrationFlowService) GetByUUID(_ context.Context, id uuid.UUID, tenantID int64) (*RegistrationFlowServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id, tenantID)
	}
	return &RegistrationFlowServiceDataResult{}, nil
}
func (m *mockRegistrationFlowService) Create(_ context.Context, in RegistrationFlowCreateInput) (*RegistrationFlowServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(in)
	}
	return &RegistrationFlowServiceDataResult{}, nil
}
func (m *mockRegistrationFlowService) Update(_ context.Context, in RegistrationFlowUpdateInput) (*RegistrationFlowServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(in)
	}
	return &RegistrationFlowServiceDataResult{}, nil
}
func (m *mockRegistrationFlowService) SetStatus(_ context.Context, id uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, status string) (*RegistrationFlowServiceDataResult, error) {
	if m.setStatusFn != nil {
		return m.setStatusFn(id, tenantID, actorUserUUID, status)
	}
	return &RegistrationFlowServiceDataResult{}, nil
}
func (m *mockRegistrationFlowService) Delete(_ context.Context, id uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*RegistrationFlowServiceDataResult, error) {
	if m.deleteFn != nil {
		return m.deleteFn(id, tenantID, actorUserUUID)
	}
	return &RegistrationFlowServiceDataResult{}, nil
}
func (m *mockRegistrationFlowService) AssignRoles(_ context.Context, id uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, roles []uuid.UUID) ([]RegistrationFlowRoleServiceDataResult, error) {
	if m.assignRolesFn != nil {
		return m.assignRolesFn(id, tenantID, actorUserUUID, roles)
	}
	return []RegistrationFlowRoleServiceDataResult{}, nil
}
func (m *mockRegistrationFlowService) GetRoles(_ context.Context, id uuid.UUID, tenantID int64, page, limit int) (*RegistrationFlowRoleServiceListResult, error) {
	if m.getRolesFn != nil {
		return m.getRolesFn(id, tenantID, page, limit)
	}
	return &RegistrationFlowRoleServiceListResult{}, nil
}
func (m *mockRegistrationFlowService) RemoveRole(_ context.Context, id uuid.UUID, tenantID int64, actorUserUUID, roleUUID uuid.UUID) (*RegistrationFlowServiceDataResult, error) {
	if m.removeRoleFn != nil {
		return m.removeRoleFn(id, tenantID, actorUserUUID, roleUUID)
	}
	return &RegistrationFlowServiceDataResult{}, nil
}

func (m *mockRegistrationFlowService) SignupFlowID(context.Context, int64, int64, string) (int64, bool, error) {
	return 0, false, nil
}

// mockRolePermissionNameReader stubs the role→permission-name lookup behind the
// grantable-role cap. The zero value reports no permissions, i.e. a purely
// self-service role, which is what most tests want.
type mockRolePermissionNameReader struct {
	findPermissionNamesByRoleIDFn func(int64) ([]string, error)
}

func (m *mockRolePermissionNameReader) PermissionNamesByRoleID(_ context.Context, roleID int64) ([]string, error) {
	if m.findPermissionNamesByRoleIDFn != nil {
		return m.findPermissionNamesByRoleIDFn(roleID)
	}
	return nil, nil
}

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

// testMinter is the minter every federationService under test is built with;
// stubFederationTokenHooks and captureFederationTokens swap its mintFn.
var testMinter = &mockAccessTokenMinter{}

func (m *mockIdentityProviderService) CountByStatus(context.Context, int64, string) (int64, error) {
	return 0, nil
}

func (m *mockIdentityProviderService) IdentifierExists(context.Context, string) (bool, error) {
	return false, nil
}

func (m *mockIdentityProviderService) DefaultProviderID(context.Context, int64) (int64, error) {
	return 0, nil
}

func (m *mockIdentityProviderService) ProviderLabel(context.Context, int64, int64) (uuid.UUID, string, error) {
	return uuid.Nil, "", nil
}

func (m *mockIdentityProviderService) ProviderInTenant(context.Context, uuid.UUID, int64) (int64, string, error) {
	return 0, "", nil
}

func (m *mockIdentityProviderService) BuiltInProviderID(context.Context, int64) (int64, error) {
	return 0, nil
}

func (m *mockIdentityProviderService) ProviderIsSystem(context.Context, int64, int64) (bool, bool, error) {
	return false, false, nil
}

func (m *mockIdentityProviderRepo) CountByStatus(_ context.Context, tenantID int64, status string) (int64, error) {
	return m.countByStatusFn(tenantID, status)
}

func (m *mockRegistrationFlowService) InviteFlow(context.Context, uuid.UUID, int64) (*shared.RegistrationFlowRef, error) {
	return nil, nil
}
func (m *mockRegistrationFlowService) FlowRoleIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
