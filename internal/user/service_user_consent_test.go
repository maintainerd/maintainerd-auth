package user

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeConsentRepo struct {
	mockBaseRepo[UserConsent]
	rows      []UserConsent // newest first, as FindByUserID returns them
	created   []*UserConsent
	latest    *UserConsent // what FindLatestByUserAndType returns
	latestErr error
	createErr error
}

func (f *fakeConsentRepo) FindByUserID(context.Context, int64) ([]UserConsent, error) {
	return f.rows, nil
}
func (f *fakeConsentRepo) FindByUserAndType(context.Context, int64, string) ([]UserConsent, error) {
	return nil, nil
}
func (f *fakeConsentRepo) FindLatestByUserAndType(context.Context, int64, string) (*UserConsent, error) {
	return f.latest, f.latestErr
}
func (f *fakeConsentRepo) CreateConsent(_ context.Context, c *UserConsent) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.created = append(f.created, c)
	return nil
}

// IDP-031: a withdrawal carries the LATEST granted version and its actor.
func TestUserConsentService_Withdraw_RecordsLatestVersionAndActor(t *testing.T) {
	repo := &fakeConsentRepo{rows: []UserConsent{
		{ConsentType: "privacy_policy", PolicyVersion: "v2", Accepted: true},
		{ConsentType: "terms_of_service", PolicyVersion: "t9", Accepted: true},
		{ConsentType: "privacy_policy", PolicyVersion: "v1", Accepted: true},
	}}
	admin := int64(99)
	rec, _ := testAudit(t)
	svc, err := NewUserConsentService(repo, rec)
	require.NoError(t, err)
	require.NoError(t, svc.Withdraw(context.Background(), ConsentWithdrawal{UserID: 7, TenantID: 1, ActorUserID: &admin, ConsentType: "privacy_policy", IPAddress: "10.0.0.1", UserAgent: "ua"}))

	require.Len(t, repo.created, 1)
	got := repo.created[0]
	assert.Equal(t, "v2", got.PolicyVersion)
	assert.False(t, got.Accepted)
	require.NotNil(t, got.ActorUserID)
	assert.Equal(t, int64(99), *got.ActorUserID)
}

// IDP-048: recording the same accepted type and version twice is idempotent, and a
// grant after a withdrawal appends a new accepted row.
func TestUserConsentService_Record_Idempotent(t *testing.T) {
	rec, _ := testAudit(t)
	run := func(latest *UserConsent) *fakeConsentRepo {
		repo := &fakeConsentRepo{latest: latest}
		svc, err := NewUserConsentService(repo, rec)
		require.NoError(t, err)
		require.NoError(t, svc.Grant(context.Background(), 7, 1, "data_processing", "v1", "10.0.0.1", "ua"))
		return repo
	}

	assert.Len(t, run(nil).created, 1, "first grant is recorded")
	assert.Empty(t, run(&UserConsent{ConsentType: "data_processing", PolicyVersion: "v1", Accepted: true}).created,
		"the same accepted version again changes nothing")
	assert.Len(t, run(&UserConsent{ConsentType: "data_processing", PolicyVersion: "v1", Accepted: false}).created, 1,
		"a grant after a withdrawal appends a new row")
	assert.Len(t, run(&UserConsent{ConsentType: "data_processing", PolicyVersion: "v0", Accepted: true}).created, 1,
		"a new version appends a new row")
}

func TestUserConsentService_Record_Errors(t *testing.T) {
	rec, _ := testAudit(t)
	for name, repo := range map[string]*fakeConsentRepo{
		"latest lookup fails": {latestErr: errors.New("db down")},
		"insert fails":        {createErr: errors.New("db down")},
	} {
		t.Run(name, func(t *testing.T) {
			svc, err := NewUserConsentService(repo, rec)
			require.NoError(t, err)
			require.Error(t, svc.Record(context.Background(), 7, 1, "data_processing", "v1", "10.0.0.1", "ua"))
			assert.Empty(t, repo.created)
		})
	}
}

// IDP-031: users list and withdraw their own consents.
func TestUserConsentHandler_SelfService(t *testing.T) {
	selfReq := func(method, path, body string) *http.Request {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		return middleware.WithAuthContext(r, &authctx.AuthContext{
			User:   &authctx.AuthUser{UserUUID: testUserUUID, UserID: 42},
			Tenant: &authctx.AuthTenant{TenantID: 3},
		})
	}

	t.Run("withdraw own consent, no actor", func(t *testing.T) {
		var gotUser, gotTenant int64
		var gotActor *int64
		svc := &mockUserConsentService{withdrawFn: func(_ context.Context, in ConsentWithdrawal) error {
			gotUser, gotTenant, gotActor = in.UserID, in.TenantID, in.ActorUserID
			assert.Equal(t, "privacy_policy", in.ConsentType)
			assert.Equal(t, uuid.Nil, in.UserUUID, "a self-service withdrawal names no resource")
			return nil
		}}
		w := httptest.NewRecorder()
		NewUserConsentHandler(svc, nil, nil).WithdrawMyConsent(w, selfReq(http.MethodPost, "/account/consents/withdraw", `{"consent_type":"privacy_policy"}`))
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, int64(42), gotUser)
		assert.Equal(t, int64(3), gotTenant)
		assert.Nil(t, gotActor)
	})
	t.Run("withdraw rejects an unknown type", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserConsentHandler(&mockUserConsentService{}, nil, nil).WithdrawMyConsent(w, selfReq(http.MethodPost, "/account/consents/withdraw", `{"consent_type":"marketing"}`))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("withdraw without a user is 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewUserConsentHandler(&mockUserConsentService{}, nil, nil).WithdrawMyConsent(w, httptest.NewRequest(http.MethodPost, "/account/consents/withdraw", strings.NewReader(`{}`)))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("list own consents", func(t *testing.T) {
		svc := &mockUserConsentService{findByUserIDFn: func(_ context.Context, userID int64) ([]UserConsent, error) {
			assert.Equal(t, int64(42), userID)
			return []UserConsent{{ConsentType: "privacy_policy", PolicyVersion: "v2", Accepted: true}}, nil
		}}
		w := httptest.NewRecorder()
		NewUserConsentHandler(svc, nil, nil).GetMyConsents(w, selfReq(http.MethodGet, "/account/consents", ""))
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"policy_version":"v2"`)
	})
	t.Run("record rejects an over-long policy_version", func(t *testing.T) {
		w := httptest.NewRecorder()
		body := `{"consent_type":"privacy_policy","policy_version":"` + strings.Repeat("x", 51) + `"}`
		NewUserConsentHandler(&mockUserConsentService{}, nil, nil).RecordConsent(w, selfReq(http.MethodPost, "/account/consent", body))
		assert.NotEqual(t, http.StatusOK, w.Code)
	})
}
