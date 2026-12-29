package client

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/shared"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	errNotFound = apperror.NewNotFoundWithReason("not found")
)

const tenantID int64 = 1

var (
	testTenantUUID   = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	testUserUUID     = uuid.MustParse("00000000-0000-0000-0000-000000000002")
	testResourceUUID = uuid.MustParse("00000000-0000-0000-0000-000000000099")
)

func validPagination() PaginationRequestDTO {
	return PaginationRequestDTO{Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc}
}

func withTenant(r *http.Request) *http.Request {
	return middleware.WithAuthContext(r, &authctx.AuthContext{
		Tenant: &authctx.AuthTenant{TenantID: tenantID, TenantUUID: testTenantUUID},
	})
}

func withUser(r *http.Request) *http.Request {
	return middleware.WithAuthContext(r, &authctx.AuthContext{
		User: &authctx.AuthUser{UserUUID: testUserUUID},
	})
}

func withTenantAndUser(r *http.Request) *http.Request {
	return middleware.WithAuthContext(r, &authctx.AuthContext{
		Tenant: &authctx.AuthTenant{TenantID: tenantID, TenantUUID: testTenantUUID},
		User:   &authctx.AuthUser{UserUUID: testUserUUID},
	})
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

type mockClientService struct {
	isFirstPartyClientFn  func(string) bool
	getFn                 func(ClientServiceGetFilter) (*ClientServiceGetResult, error)
	getByUUIDFn           func(uuid.UUID, int64) (*ClientServiceDataResult, error)
	getConfigByUUIDFn     func(uuid.UUID, int64) (datatypes.JSON, error)
	createFn              func(int64, string, string, string, string, datatypes.JSON, string, string, *uuid.UUID, bool, *string, *string, *bool, *bool, ClientActor, *string) (*ClientCreateServiceResult, error)
	updateFn              func(uuid.UUID, int64, string, string, string, string, datatypes.JSON, string, *uuid.UUID, *bool, *string, *string, *bool, *bool, ClientActor, *string) (*ClientServiceDataResult, error)
	setLogoFn             func(id uuid.UUID, tid int64, logo string, actor uuid.UUID) (*ClientServiceDataResult, error)
	setStatusByUUIDFn     func(uuid.UUID, int64, string, uuid.UUID) (*ClientServiceDataResult, error)
	deleteByUUIDFn        func(uuid.UUID, int64, uuid.UUID) (*ClientServiceDataResult, error)
	createURIFn           func(uuid.UUID, int64, string, string, uuid.UUID) (*ClientServiceDataResult, error)
	updateURIFn           func(uuid.UUID, int64, uuid.UUID, string, string, uuid.UUID) (*ClientServiceDataResult, error)
	deleteURIFn           func(uuid.UUID, int64, uuid.UUID, uuid.UUID) (*ClientServiceDataResult, error)
	replaceURIsFn         func(uuid.UUID, int64, map[string][]string, uuid.UUID) (*ClientServiceDataResult, error)
	getConnectionsFn      func(uuid.UUID, int64) ([]ClientIdentityProviderServiceDataResult, error)
	addConnectionFn       func(uuid.UUID, int64, uuid.UUID, bool, bool, int, uuid.UUID) (*ClientServiceDataResult, error)
	updateConnectionFn    func(uuid.UUID, int64, uuid.UUID, *bool, *bool, *int, uuid.UUID) (*ClientServiceDataResult, error)
	removeConnectionFn    func(uuid.UUID, int64, uuid.UUID, uuid.UUID) (*ClientServiceDataResult, error)
	getClientAPIsFn       func(int64, uuid.UUID) ([]ClientAPIServiceDataResult, error)
	addClientAPIsFn       func(int64, uuid.UUID, []uuid.UUID) error
	removeClientAPIFn     func(int64, uuid.UUID, uuid.UUID) error
	getClientAPIPermsFn   func(int64, uuid.UUID, uuid.UUID) ([]PermissionServiceDataResult, error)
	addClientAPIPermsFn   func(int64, uuid.UUID, uuid.UUID, []uuid.UUID) error
	removeClientAPIPermFn func(int64, uuid.UUID, uuid.UUID, uuid.UUID) error
	rotateSecretFn        func(uuid.UUID, int64, uuid.UUID, int) (string, error)
	isManagementClientFn  func(string) bool
}

func (m *mockClientService) IsManagementClient(_ context.Context, identifier string) bool {
	if m.isManagementClientFn != nil {
		return m.isManagementClientFn(identifier)
	}
	return false
}

func (m *mockClientService) IsFirstPartyClient(_ context.Context, identifier string) bool {
	if m.isFirstPartyClientFn != nil {
		return m.isFirstPartyClientFn(identifier)
	}
	return false
}

// No certificate binding by default; the binding is enforced in the gRPC
// interceptor, which these tests do not exercise.
func (m *mockClientService) BoundCertThumbprint(context.Context, string) string { return "" }

func (m *mockClientService) Get(_ context.Context, f ClientServiceGetFilter) (*ClientServiceGetResult, error) {
	if m.getFn != nil {
		return m.getFn(f)
	}
	return &ClientServiceGetResult{}, nil
}
func (m *mockClientService) GetByUUID(_ context.Context, id uuid.UUID, tid int64) (*ClientServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id, tid)
	}
	return nil, nil
}
func (m *mockClientService) GetConfigByUUID(_ context.Context, id uuid.UUID, tid int64) (datatypes.JSON, error) {
	if m.getConfigByUUIDFn != nil {
		return m.getConfigByUUIDFn(id, tid)
	}
	return nil, nil
}
func (m *mockClientService) Create(_ context.Context, tid int64, n, dn, ct, d string, cfg datatypes.JSON, s string, idpUUID string, brandingUUID *uuid.UUID, allowRegistration bool, backchannelLogoutURI *string, frontchannelLogoutURI *string, backchannelLogoutSessionRequired *bool, dPoPRequired *bool, actor ClientActor, serviceUUID *string) (*ClientCreateServiceResult, error) {
	if m.createFn != nil {
		return m.createFn(tid, n, dn, ct, d, cfg, s, idpUUID, brandingUUID, allowRegistration, backchannelLogoutURI, frontchannelLogoutURI, backchannelLogoutSessionRequired, dPoPRequired, actor, serviceUUID)
	}
	return nil, nil
}
func (m *mockClientService) Update(_ context.Context, id uuid.UUID, tid int64, n, dn, ct, d string, cfg datatypes.JSON, s string, brandingUUID *uuid.UUID, allowRegistration *bool, allowMagicLink *bool, backchannelLogoutURI *string, frontchannelLogoutURI *string, backchannelLogoutSessionRequired *bool, dPoPRequired *bool, actor ClientActor, expectedUpdatedAt *time.Time, serviceUUID *string) (*ClientServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(id, tid, n, dn, ct, d, cfg, s, brandingUUID, allowRegistration, backchannelLogoutURI, frontchannelLogoutURI, backchannelLogoutSessionRequired, dPoPRequired, actor, serviceUUID)
	}
	return nil, nil
}
func (m *mockClientService) RotateSecret(_ context.Context, id uuid.UUID, tid int64, actor uuid.UUID, gracePeriodHours int) (string, error) {
	if m.rotateSecretFn != nil {
		return m.rotateSecretFn(id, tid, actor, gracePeriodHours)
	}
	return "", nil
}
func (m *mockClientService) SetLogo(_ context.Context, id uuid.UUID, tid int64, logo string, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.setLogoFn != nil {
		return m.setLogoFn(id, tid, logo, actor)
	}
	return nil, nil
}
func (m *mockClientService) SetStatusByUUID(_ context.Context, id uuid.UUID, tid int64, s string, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tid, s, actor)
	}
	return nil, nil
}
func (m *mockClientService) DeleteByUUID(_ context.Context, id uuid.UUID, tid int64, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id, tid, actor)
	}
	return nil, nil
}
func (m *mockClientService) CreateURI(_ context.Context, id uuid.UUID, tid int64, uri, uriType string, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.createURIFn != nil {
		return m.createURIFn(id, tid, uri, uriType, actor)
	}
	return nil, nil
}
func (m *mockClientService) UpdateURI(_ context.Context, id uuid.UUID, tid int64, uriID uuid.UUID, uri, uriType string, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.updateURIFn != nil {
		return m.updateURIFn(id, tid, uriID, uri, uriType, actor)
	}
	return nil, nil
}
func (m *mockClientService) DeleteURI(_ context.Context, id uuid.UUID, tid int64, uriID uuid.UUID, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.deleteURIFn != nil {
		return m.deleteURIFn(id, tid, uriID, actor)
	}
	return nil, nil
}
func (m *mockClientService) ReplaceURIs(_ context.Context, id uuid.UUID, tid int64, uris map[string][]string, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.replaceURIsFn != nil {
		return m.replaceURIsFn(id, tid, uris, actor)
	}
	return nil, nil
}
func (m *mockClientService) GetConnections(_ context.Context, id uuid.UUID, tid int64) ([]ClientIdentityProviderServiceDataResult, error) {
	if m.getConnectionsFn != nil {
		return m.getConnectionsFn(id, tid)
	}
	return nil, nil
}
func (m *mockClientService) AddConnection(_ context.Context, id uuid.UUID, tid int64, idpID uuid.UUID, isDefault, enabled bool, displayOrder int, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.addConnectionFn != nil {
		return m.addConnectionFn(id, tid, idpID, isDefault, enabled, displayOrder, actor)
	}
	return nil, nil
}
func (m *mockClientService) UpdateConnection(_ context.Context, id uuid.UUID, tid int64, connID uuid.UUID, isDefault, enabled *bool, displayOrder *int, _ *bool, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.updateConnectionFn != nil {
		return m.updateConnectionFn(id, tid, connID, isDefault, enabled, displayOrder, actor)
	}
	return nil, nil
}
func (m *mockClientService) RemoveConnection(_ context.Context, id uuid.UUID, tid int64, connID uuid.UUID, actor uuid.UUID) (*ClientServiceDataResult, error) {
	if m.removeConnectionFn != nil {
		return m.removeConnectionFn(id, tid, connID, actor)
	}
	return nil, nil
}
func (m *mockClientService) GetClientAPIs(_ context.Context, tid int64, id uuid.UUID) ([]ClientAPIServiceDataResult, error) {
	if m.getClientAPIsFn != nil {
		return m.getClientAPIsFn(tid, id)
	}
	return nil, nil
}
func (m *mockClientService) AddClientAPIs(_ context.Context, tid int64, id uuid.UUID, apis []uuid.UUID, _ ClientActor) error {
	if m.addClientAPIsFn != nil {
		return m.addClientAPIsFn(tid, id, apis)
	}
	return nil
}
func (m *mockClientService) IsClientAudience(context.Context, int64, int64, string) (bool, error) {
	return false, nil
}
func (m *mockClientService) APIDisplayName(context.Context, int64, string) (string, error) {
	return "", nil
}
func (m *mockClientService) IsServiceAPI(context.Context, int64, int64, []string) (bool, error) {
	return false, nil
}
func (m *mockClientService) ResolvePermissions(context.Context, int64, string) ([]string, error) {
	return nil, nil
}
func (m *mockClientService) UserPermissionNamesForAudience(context.Context, int64, int64, int64, string) ([]string, error) {
	return nil, nil
}
func (m *mockClientService) RemoveClientAPI(_ context.Context, tid int64, id, api uuid.UUID, _ uuid.UUID) error {
	if m.removeClientAPIFn != nil {
		return m.removeClientAPIFn(tid, id, api)
	}
	return nil
}
func (m *mockClientService) GetClientAPIPermissions(_ context.Context, tid int64, id, api uuid.UUID) ([]PermissionServiceDataResult, error) {
	if m.getClientAPIPermsFn != nil {
		return m.getClientAPIPermsFn(tid, id, api)
	}
	return nil, nil
}
func (m *mockClientService) AddClientAPIPermissions(_ context.Context, tid int64, id, api uuid.UUID, perms []uuid.UUID, _ ClientActor) error {
	if m.addClientAPIPermsFn != nil {
		return m.addClientAPIPermsFn(tid, id, api, perms)
	}
	return nil
}
func (m *mockClientService) RemoveClientAPIPermission(_ context.Context, tid int64, id, api, perm uuid.UUID, _ uuid.UUID) error {
	if m.removeClientAPIPermFn != nil {
		return m.removeClientAPIPermFn(tid, id, api, perm)
	}
	return nil
}

func (m *mockClientService) AssignClientRole(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ int64, _ uuid.UUID) (*ClientRole, error) {
	return nil, nil
}
func (m *mockClientService) RemoveClientRole(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ int64, _ uuid.UUID) error {
	return nil
}
func (m *mockClientService) ListClientRoles(_ context.Context, _ uuid.UUID, _ int64) ([]ClientRole, error) {
	return nil, nil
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

func expectClientIdentityProviderConnectionInsert(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE \(client_id = \$1 AND identity_provider_id = \$2 AND deleted_at IS NULL\).*LIMIT \$3`).
		WithArgs(int64(1), int64(1), 1).
		WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectQuery(`INSERT INTO "client_identity_providers"`).
		WithArgs(sqlmock.AnyArg(), int64(1), int64(1), int64(1), true, true, 0, false, int64(1), int64(1), sqlmock.AnyArg(), sqlmock.AnyArg(), nil).
		WillReturnRows(sqlmock.NewRows([]string{"client_identity_provider_id"}).AddRow(int64(1)))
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

// mockAPIReader fakes iam.APIService's APIIDInTenant over the rows findByUUIDFn
// returns, with the owner's rule that another tenant's API is a miss.
type mockAPIReader struct {
	findByUUIDFn func(any, ...string) (*API, error)
}

func (m *mockAPIReader) APIIDInTenant(_ context.Context, id uuid.UUID, tenantID int64) (int64, error) {
	if m.findByUUIDFn == nil {
		return 0, nil
	}
	a, err := m.findByUUIDFn(id)
	if err != nil || a == nil || a.TenantID != tenantID {
		return 0, err
	}
	return a.APIID, nil
}

// mockPermissionReader fakes iam.PermissionService's PermissionInTenant the
// same way.
type mockPermissionReader struct {
	findByUUIDFn func(any, ...string) (*Permission, error)
}

func (m *mockPermissionReader) PermissionInTenant(_ context.Context, id uuid.UUID, tenantID int64) (*shared.APIPermissionRef, error) {
	if m.findByUUIDFn == nil {
		return nil, nil
	}
	p, err := m.findByUUIDFn(id)
	if err != nil || p == nil || p.TenantID != tenantID {
		return nil, err
	}
	return &shared.APIPermissionRef{PermissionID: p.PermissionID, APIID: p.APIID, Name: p.Name}, nil
}

// mockIdentityProviderReader fakes idp.IdentityProviderService's reads with the
// owner's rule: another tenant's provider answers like a missing one.
type mockIdentityProviderReader struct {
	findByUUIDFn func(any, ...string) (*IdentityProvider, error)
	builtInFn    func(tenantID int64) (int64, error)
	findByIDFn   func(id int64) (*IdentityProvider, error)
}

func (m *mockIdentityProviderReader) ProviderInTenant(_ context.Context, id uuid.UUID, tenantID int64) (int64, string, error) {
	if m.findByUUIDFn == nil {
		return 0, "", nil
	}
	p, err := m.findByUUIDFn(id)
	if err != nil || p == nil || p.TenantID != tenantID {
		return 0, "", err
	}
	return p.IdentityProviderID, p.Name, nil
}

func (m *mockIdentityProviderReader) BuiltInProviderID(_ context.Context, tenantID int64) (int64, error) {
	if m.builtInFn != nil {
		return m.builtInFn(tenantID)
	}
	return 0, nil
}

func (m *mockIdentityProviderReader) ProviderIsSystem(_ context.Context, tenantID, id int64) (bool, bool, error) {
	if m.findByIDFn == nil {
		return false, false, nil
	}
	p, err := m.findByIDFn(id)
	if err != nil || p == nil || p.TenantID != tenantID {
		return false, false, err
	}
	return p.IsSystem, true, nil
}

type mockBrandingReader struct {
	brandingIDFn func(uuid.UUID, int64) (int64, error)
}

func (m *mockBrandingReader) BrandingIDInTenant(_ context.Context, id uuid.UUID, tenantID int64) (int64, error) {
	if m.brandingIDFn != nil {
		return m.brandingIDFn(id, tenantID)
	}
	return 0, nil
}

type mockActorReader struct {
	findActorFn func(uuid.UUID) (*shared.ActorRef, error)
}

func (m *mockActorReader) FindActor(_ context.Context, id uuid.UUID) (*shared.ActorRef, error) {
	if m.findActorFn != nil {
		return m.findActorFn(id)
	}
	return nil, nil
}

// EffectivePermissions: the actor holds nothing unless a test says so (fail
// closed); withGrantAuthority overrides it.
func (m *mockActorReader) EffectivePermissions(context.Context, int64, int64) ([]shared.PermissionRef, error) {
	return nil, nil
}

type mockClientRepo struct {
	mockBaseRepo[Client]
	findByUUIDFn                        func(any, ...string) (*Client, error)
	findByUUIDAndTenantIDFn             func(uuid.UUID, int64) (*Client, error)
	lockedReads                         int
	findByNameAndIdentityProviderFn     func(string, int64, int64) (*Client, error)
	findByNameAndTenantIDFn             func(string, int64) (*Client, error)
	findByClientIDFn                    func(string, int64) (*Client, error)
	findAllByTenantIDFn                 func(int64) ([]Client, error)
	findByIDsAndTenantIDFn              func([]int64, int64) ([]Client, error)
	findSystemFn                        func() (*Client, error)
	findDefaultByTenantIDFn             func(int64) (*Client, error)
	findPaginatedFn                     func(ClientRepositoryGetFilter) (*PaginationResult[Client], error)
	setStatusByUUIDFn                   func(uuid.UUID, int64, string) error
	findByClientIDAndIdentityProviderFn func(string, string) (*Client, error)
	findByIdentifierFn                  func(string) (*Client, error)
	existsByIdentifierFn                func(string) (bool, error)
	findSystemByTenantIdentifierFn      func(string) (*Client, error)
	findSystemByTenantIdentifierNameFn  func(string, string) (*Client, error)
	findActiveSystemByTenantIDNameFn    func(int64, string) (*Client, error)
	findByIDFn                          func(any) (*Client, error)
	deleteByUUIDAndTenantIDFn           func(uuid.UUID, int64) error
	createFn                            func(*Client) (*Client, error)
	createOrUpdateFn                    func(*Client) (*Client, error)
	updateByUUIDFn                      func(any, any) (*Client, error)
	deleteByUUIDFn                      func(any) error
	countByStatusFn                     func(tenantID int64, status string) (int64, error)
}

func (m *mockClientRepo) Create(_ context.Context, e *Client) (*Client, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	if e != nil && e.ClientID == 0 {
		e.ClientID = 1
	}
	return e, nil
}
func (m *mockClientRepo) CreateOrUpdate(_ context.Context, e *Client) (*Client, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	if e != nil && e.ClientID == 0 {
		e.ClientID = 1
	}
	return e, nil
}
func (m *mockClientRepo) FindByUUID(_ context.Context, id any, p ...string) (*Client, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockClientRepo) UpdateByUUID(_ context.Context, id, data any) (*Client, error) {
	if m.updateByUUIDFn != nil {
		return m.updateByUUIDFn(id, data)
	}
	return nil, nil
}
func (m *mockClientRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockClientRepo) FindByUUIDAndTenantIDForUpdate(ctx context.Context, id uuid.UUID, tenantID int64) (*Client, error) {
	m.lockedReads++
	return m.FindByUUIDAndTenantID(ctx, id, tenantID)
}
func (m *mockClientRepo) FindByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) (*Client, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(id, tenantID)
	}
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, "Tenant", "Branding", "ConnectedProviders.IdentityProvider", "ClientURIs")
	}
	return nil, nil
}
func (m *mockClientRepo) FindByNameAndIdentityProvider(_ context.Context, name string, idpID int64, tenantID int64) (*Client, error) {
	if m.findByNameAndIdentityProviderFn != nil {
		return m.findByNameAndIdentityProviderFn(name, idpID, tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByNameAndTenantID(_ context.Context, name string, tenantID int64) (*Client, error) {
	if m.findByNameAndTenantIDFn != nil {
		return m.findByNameAndTenantIDFn(name, tenantID)
	}
	if m.findByNameAndIdentityProviderFn != nil {
		return m.findByNameAndIdentityProviderFn(name, 0, tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByClientID(_ context.Context, clientID string, tenantID int64) (*Client, error) {
	if m.findByClientIDFn != nil {
		return m.findByClientIDFn(clientID, tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindByIDsAndTenantID(_ context.Context, ids []int64, tenantID int64) ([]Client, error) {
	if m.findByIDsAndTenantIDFn != nil {
		return m.findByIDsAndTenantIDFn(ids, tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindAllByTenantID(_ context.Context, tenantID int64) ([]Client, error) {
	if m.findAllByTenantIDFn != nil {
		return m.findAllByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindSystem(_ context.Context) (*Client, error) {
	if m.findSystemFn != nil {
		return m.findSystemFn()
	}
	return nil, nil
}
func (m *mockClientRepo) FindDefaultByTenantID(_ context.Context, tenantID int64) (*Client, error) {
	if m.findDefaultByTenantIDFn != nil {
		return m.findDefaultByTenantIDFn(tenantID)
	}
	return nil, nil
}
func (m *mockClientRepo) FindPaginated(_ context.Context, f ClientRepositoryGetFilter) (*PaginationResult[Client], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Client]{}, nil
}
func (m *mockClientRepo) SetStatusByUUID(_ context.Context, id uuid.UUID, tenantID int64, status string) error {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, tenantID, status)
	}
	return nil
}
func (m *mockClientRepo) FindByClientIDAndIdentityProvider(_ context.Context, clientID, idpIdentifier string) (*Client, error) {
	if m.findByClientIDAndIdentityProviderFn != nil {
		return m.findByClientIDAndIdentityProviderFn(clientID, idpIdentifier)
	}
	return nil, nil
}

func (m *mockClientRepo) FindByIdentifier(_ context.Context, identifier string) (*Client, error) {
	if m.findByIdentifierFn != nil {
		return m.findByIdentifierFn(identifier)
	}
	return nil, nil
}

func (m *mockClientRepo) ExistsByIdentifier(_ context.Context, identifier string) (bool, error) {
	if m.existsByIdentifierFn != nil {
		return m.existsByIdentifierFn(identifier)
	}
	return false, nil
}

func (m *mockClientRepo) FindSystemByTenantIdentifier(_ context.Context, tenantIdentifier string) (*Client, error) {
	if m.findSystemByTenantIdentifierFn != nil {
		return m.findSystemByTenantIdentifierFn(tenantIdentifier)
	}
	return nil, nil
}
func (m *mockClientRepo) FindSystemByTenantIdentifierAndName(ctx context.Context, tenantIdentifier, name string) (*Client, error) {
	if m.findSystemByTenantIdentifierNameFn != nil {
		return m.findSystemByTenantIdentifierNameFn(tenantIdentifier, name)
	}
	return m.FindSystemByTenantIdentifier(ctx, tenantIdentifier)
}

func (m *mockClientRepo) FindActiveSystemByTenantIDAndName(_ context.Context, tenantID int64, name string) (*Client, error) {
	if m.findActiveSystemByTenantIDNameFn != nil {
		return m.findActiveSystemByTenantIDNameFn(tenantID, name)
	}
	return nil, nil
}

func (m *mockClientRepo) DeleteByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) error {
	if m.deleteByUUIDAndTenantIDFn != nil {
		return m.deleteByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil
}

type mockClientURIRepo struct {
	mockBaseRepo[ClientURI]
	findByUUIDAndTenantIDFn   func(string, int64) (*ClientURI, error)
	findByURIAndTypeFn        func(string, string, int64, int64) (*ClientURI, error)
	findByClientIDAndTypeFn   func(int64, string, int64) ([]ClientURI, error)
	deleteByUUIDAndTenantIDFn func(string, int64) error
	createFn                  func(*ClientURI) (*ClientURI, error)
	createOrUpdateFn          func(*ClientURI) (*ClientURI, error)
	updateByUUIDFn            func(any, any) (*ClientURI, error)
}

func (m *mockClientURIRepo) Create(_ context.Context, e *ClientURI) (*ClientURI, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockClientURIRepo) CreateOrUpdate(_ context.Context, e *ClientURI) (*ClientURI, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockClientURIRepo) UpdateByUUID(id, data any) (*ClientURI, error) {
	if m.updateByUUIDFn != nil {
		return m.updateByUUIDFn(id, data)
	}
	return nil, nil
}
func (m *mockClientURIRepo) FindByUUIDAndTenantID(_ context.Context, id string, tenantID int64) (*ClientURI, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil, nil
}
func (m *mockClientURIRepo) FindByURIAndType(_ context.Context, uri, uriType string, clientID, tenantID int64) (*ClientURI, error) {
	if m.findByURIAndTypeFn != nil {
		return m.findByURIAndTypeFn(uri, uriType, clientID, tenantID)
	}
	return nil, nil
}
func (m *mockClientURIRepo) FindByClientIDAndType(_ context.Context, clientID int64, uriType string, tenantID int64) ([]ClientURI, error) {
	if m.findByClientIDAndTypeFn != nil {
		return m.findByClientIDAndTypeFn(clientID, uriType, tenantID)
	}
	return nil, nil
}
func (m *mockClientURIRepo) DeleteByUUIDAndTenantID(_ context.Context, id string, tenantID int64) error {
	if m.deleteByUUIDAndTenantIDFn != nil {
		return m.deleteByUUIDAndTenantIDFn(id, tenantID)
	}
	return nil
}

type mockClientAPIRepo struct {
	mockBaseRepo[ClientAPI]
	findByClientAndAPIFn           func(int64, int64) (*ClientAPI, error)
	findByClientUUIDFn             func(uuid.UUID) ([]ClientAPI, error)
	findByClientUUIDAndAPIUUIDFn   func(uuid.UUID, uuid.UUID) (*ClientAPI, error)
	removeByClientAndAPIFn         func(int64, int64) error
	removeByClientUUIDAndAPIUUIDFn func(uuid.UUID, uuid.UUID) error
	createFn                       func(*ClientAPI) (*ClientAPI, error)
	countAudienceFn                func(tenantID, clientID int64, identifier string) (int64, error)
	findAPIByIdentifierFn          func(tenantID int64, identifier string) (*API, error)
	countServiceAPIsFn             func(tenantID, serviceID int64, identifiers []string) (int64, error)
}

func (m *mockClientAPIRepo) CountServiceAPIs(_ context.Context, tenantID, serviceID int64, identifiers []string) (int64, error) {
	if m.countServiceAPIsFn != nil {
		return m.countServiceAPIsFn(tenantID, serviceID, identifiers)
	}
	return 0, nil
}

func (m *mockClientAPIRepo) CountAudience(_ context.Context, tenantID, clientID int64, identifier string) (int64, error) {
	if m.countAudienceFn != nil {
		return m.countAudienceFn(tenantID, clientID, identifier)
	}
	return 0, nil
}
func (m *mockClientAPIRepo) FindAPIByIdentifier(_ context.Context, tenantID int64, identifier string) (*API, error) {
	if m.findAPIByIdentifierFn != nil {
		return m.findAPIByIdentifierFn(tenantID, identifier)
	}
	return nil, nil
}

func (m *mockClientAPIRepo) Create(_ context.Context, e *ClientAPI) (*ClientAPI, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockClientAPIRepo) FindByClientAndAPI(_ context.Context, clientID, apiID int64) (*ClientAPI, error) {
	if m.findByClientAndAPIFn != nil {
		return m.findByClientAndAPIFn(clientID, apiID)
	}
	return nil, nil
}
func (m *mockClientAPIRepo) FindByClientUUID(_ context.Context, clientUUID uuid.UUID) ([]ClientAPI, error) {
	if m.findByClientUUIDFn != nil {
		return m.findByClientUUIDFn(clientUUID)
	}
	return nil, nil
}
func (m *mockClientAPIRepo) FindByClientUUIDAndAPIUUID(_ context.Context, clientUUID, apiUUID uuid.UUID) (*ClientAPI, error) {
	if m.findByClientUUIDAndAPIUUIDFn != nil {
		return m.findByClientUUIDAndAPIUUIDFn(clientUUID, apiUUID)
	}
	return nil, nil
}
func (m *mockClientAPIRepo) RemoveByClientAndAPI(_ context.Context, clientID, apiID int64) error {
	if m.removeByClientAndAPIFn != nil {
		return m.removeByClientAndAPIFn(clientID, apiID)
	}
	return nil
}
func (m *mockClientAPIRepo) RemoveByClientUUIDAndAPIUUID(_ context.Context, clientUUID, apiUUID uuid.UUID) error {
	if m.removeByClientUUIDAndAPIUUIDFn != nil {
		return m.removeByClientUUIDAndAPIUUIDFn(clientUUID, apiUUID)
	}
	return nil
}

type mockClientPermissionRepo struct {
	mockBaseRepo[ClientPermission]
	findGrantedPermissionNamesFn     func(clientID int64, audience string) ([]string, error)
	findUserPermissionNamesFn        func(userID, tenantID, clientID int64, apiAudience string) ([]string, error)
	findByClientAPIAndPermissionFn   func(int64, int64) (*ClientPermission, error)
	removeByClientAPIAndPermissionFn func(int64, int64) error
	findByClientAPIIDFn              func(int64) ([]ClientPermission, error)
	createFn                         func(*ClientPermission) (*ClientPermission, error)
}

func (m *mockClientPermissionRepo) Create(_ context.Context, e *ClientPermission) (*ClientPermission, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockClientPermissionRepo) FindByClientAPIAndPermission(_ context.Context, clientAPIID, permissionID int64) (*ClientPermission, error) {
	if m.findByClientAPIAndPermissionFn != nil {
		return m.findByClientAPIAndPermissionFn(clientAPIID, permissionID)
	}
	return nil, nil
}
func (m *mockClientPermissionRepo) RemoveByClientAPIAndPermission(_ context.Context, clientAPIID, permissionID int64) error {
	if m.removeByClientAPIAndPermissionFn != nil {
		return m.removeByClientAPIAndPermissionFn(clientAPIID, permissionID)
	}
	return nil
}
func (m *mockClientPermissionRepo) FindByClientAPIID(_ context.Context, clientAPIID int64) ([]ClientPermission, error) {
	if m.findByClientAPIIDFn != nil {
		return m.findByClientAPIIDFn(clientAPIID)
	}
	return nil, nil
}

type mockClientRoleRepo struct {
	mockBaseRepo[ClientRole]
	findInheritedPermissionNamesFn func(clientID int64, audience string) ([]string, error)
	assignRoleFn                   func(clientID, roleID int64, createdBy *int64) (*ClientRole, error)
	removeRoleFn                   func(clientID, roleID int64) error
	listRolesFn                    func(clientID int64) ([]ClientRole, error)
}

func (m *mockClientRoleRepo) AssignRole(_ context.Context, clientID, roleID int64, createdBy *int64) (*ClientRole, error) {
	if m.assignRoleFn != nil {
		return m.assignRoleFn(clientID, roleID, createdBy)
	}
	return &ClientRole{}, nil
}
func (m *mockClientRoleRepo) RemoveRole(_ context.Context, clientID, roleID int64) error {
	if m.removeRoleFn != nil {
		return m.removeRoleFn(clientID, roleID)
	}
	return nil
}
func (m *mockClientRoleRepo) ListRoles(_ context.Context, clientID int64) ([]ClientRole, error) {
	if m.listRolesFn != nil {
		return m.listRolesFn(clientID)
	}
	return nil, nil
}

// mockRoleReader fakes iam.RoleService's RoleIDInTenant the same way.
type mockRoleReader struct {
	inactive     bool
	activeErr    error
	findByUUIDFn func(any, ...string) (*Role, error)
}

func (m *mockRoleReader) RoleIsActive(context.Context, int64) (bool, error) {
	return !m.inactive, m.activeErr
}

func (m *mockRoleReader) RoleIDInTenant(_ context.Context, id uuid.UUID, tenantID int64) (int64, error) {
	if m.findByUUIDFn == nil {
		return 0, nil
	}
	r, err := m.findByUUIDFn(id)
	if err != nil || r == nil || r.TenantID != tenantID {
		return 0, err
	}
	return r.RoleID, nil
}

// RolePermissionRefs: a role confers nothing unless a test says so;
// withGrantAuthority overrides it.
func (m *mockRoleReader) RolePermissionRefs(context.Context, int64) ([]shared.PermissionRef, error) {
	return nil, nil
}

// mockGrantAuthorityRepo stands in for the escalation guard's two queries.
//
// The zero value reports that the actor holds nothing and that roles confer
// nothing, which is the fail-closed shape: a test that expects an elevated grant
// to succeed has to say what the actor holds.
type mockGrantAuthorityRepo struct {
	actorPermissionNamesFn func(userID, tenantID int64) ([]string, error)
	actorPermissionsFn     func(userID, tenantID int64) ([]shared.PermissionRef, error)
	rolePermissionNamesFn  func(roleID int64) ([]string, error)
	servicePolicyDocsFn    func(serviceID int64) ([][]byte, error)
	serviceInTenantFn      func(id uuid.UUID, tenantID int64) (*shared.ServiceRef, error)
}

func (m *mockGrantAuthorityRepo) ServicePolicyDocuments(_ context.Context, serviceID int64) ([][]byte, error) {
	if m.servicePolicyDocsFn != nil {
		return m.servicePolicyDocsFn(serviceID)
	}
	return nil, nil
}

func (m *mockGrantAuthorityRepo) ActorPermissions(_ context.Context, userID, tenantID int64) ([]shared.PermissionRef, error) {
	if m.actorPermissionsFn != nil {
		return m.actorPermissionsFn(userID, tenantID)
	}
	if m.actorPermissionNamesFn != nil {
		names, err := m.actorPermissionNamesFn(userID, tenantID)
		return namedRefs(names), err
	}
	return nil, nil
}
func (m *mockGrantAuthorityRepo) RolePermissions(_ context.Context, roleID int64) ([]shared.PermissionRef, error) {
	if m.rolePermissionNamesFn != nil {
		names, err := m.rolePermissionNamesFn(roleID)
		return namedRefs(names), err
	}
	return nil, nil
}

// withGrantAuthority answers the escalation guard's three reads from repo: the
// actor's permissions (user.ActorService), what a role confers
// (iam.RoleService) and a service's policy documents (iam.ServiceService). The
// service's other actor and role reads are kept.
func withGrantAuthority(svc ClientService, repo *mockGrantAuthorityRepo) ClientService {
	cs := svc.(*clientService)
	cs.actors = grantActors{ActorReader: cs.actors, repo: repo}
	cs.roles = grantRoles{RoleReader: cs.roles, repo: repo}
	cs.services = repo
	return svc
}

type grantActors struct {
	ActorReader
	repo *mockGrantAuthorityRepo
}

func (g grantActors) EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error) {
	return g.repo.ActorPermissions(ctx, userID, tenantID)
}

type grantRoles struct {
	RoleReader
	repo *mockGrantAuthorityRepo
}

func (g grantRoles) RolePermissionRefs(ctx context.Context, roleID int64) ([]shared.PermissionRef, error) {
	return g.repo.RolePermissions(ctx, roleID)
}

// ServiceInTenant fakes iam.ServiceService with the owner's tenant rule.
func (m *mockGrantAuthorityRepo) ServiceInTenant(_ context.Context, id uuid.UUID, tenantID int64) (*shared.ServiceRef, error) {
	if m.serviceInTenantFn == nil {
		return nil, nil
	}
	return m.serviceInTenantFn(id, tenantID)
}

// buildConnSvc builds a ClientService for the identity-provider-connection tests.
// The connection repo is constructed internally over gormDB, so connection
// operations are driven through the supplied sqlmock.
func buildConnSvc(gormDB *gorm.DB, clientRepo *mockClientRepo, idpRepo *mockIdentityProviderReader, userRepo *mockActorReader) ClientService {
	return newTestClientService(gormDB, clientRepo, &mockClientURIRepo{}, idpRepo,
		&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{},
		&mockAPIReader{}, userRepo, nil, nil)
}

// namedRefs turns the names a test says the actor holds into rows with ID 0.
func namedRefs(names []string) []shared.PermissionRef {
	refs := make([]shared.PermissionRef, len(names))
	for i, n := range names {
		refs[i] = shared.PermissionRef{Name: n}
	}
	return refs
}

// mockEventService records every integration event the service emits and
// answers with emitFn (nil returns the event, as a gate-open emit does).
type mockEventService struct {
	emitFn  func(*event.IntegrationEvent) (*event.IntegrationEvent, error)
	emitted []string
}

func (m *mockEventService) Emit(_ context.Context, e *event.IntegrationEvent) (*event.IntegrationEvent, error) {
	m.emitted = append(m.emitted, e.EventType)
	if m.emitFn != nil {
		return m.emitFn(e)
	}
	return e, nil
}

func (m *mockClientPermissionRepo) FindGrantedPermissionNames(_ context.Context, clientID int64, audience string) ([]string, error) {
	if m.findGrantedPermissionNamesFn != nil {
		return m.findGrantedPermissionNamesFn(clientID, audience)
	}
	return nil, nil
}

func (m *mockClientPermissionRepo) FindUserPermissionNamesForAudience(_ context.Context, userID, tenantID, clientID int64, apiAudience string) ([]string, error) {
	if m.findUserPermissionNamesFn != nil {
		return m.findUserPermissionNamesFn(userID, tenantID, clientID, apiAudience)
	}
	return nil, nil
}

func (m *mockClientRoleRepo) FindInheritedPermissionNames(_ context.Context, clientID int64, audience string) ([]string, error) {
	if m.findInheritedPermissionNamesFn != nil {
		return m.findInheritedPermissionNamesFn(clientID, audience)
	}
	return nil, nil
}

func (m *mockClientRepo) CountByStatus(_ context.Context, tenantID int64, status string) (int64, error) {
	return m.countByStatusFn(tenantID, status)
}

func (m *mockClientService) CountByStatus(context.Context, int64, string) (int64, error) {
	return 0, nil
}

func (m *mockClientService) SystemIdentityClient(context.Context, int64) (*shared.ClientRef, error) {
	return nil, nil
}
func (m *mockClientService) ClientRef(context.Context, int64) (*shared.ClientRef, error) {
	return nil, nil
}
func (m *mockClientService) WorkloadClientByID(context.Context, int64) (*shared.WorkloadClientRef, error) {
	return nil, nil
}
func (m *mockClientService) WorkloadClientByUUID(context.Context, int64, uuid.UUID) (*shared.WorkloadClientRef, error) {
	return nil, nil
}
func (m *mockClientService) ClientUUIDs(context.Context, int64, []int64) (map[int64]uuid.UUID, error) {
	return nil, nil
}
func (m *mockClientService) BackchannelLogoutTargets(context.Context, []int64) ([]shared.ClientLogoutTarget, error) {
	return nil, nil
}
func (m *mockClientService) MatchRedirectURI(context.Context, int64, int64, string) (error, error) {
	return nil, nil
}

func (m *mockClientRepo) FindByID(_ context.Context, id any, _ ...string) (*Client, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id)
	}
	return nil, nil
}
