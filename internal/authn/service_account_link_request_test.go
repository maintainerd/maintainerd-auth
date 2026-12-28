package authn

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockAccountLinkRepo is a function-field mock of AccountLinkRequestRepository.
type mockAccountLinkRepo struct {
	createFn        func(*AccountLinkRequest) (*AccountLinkRequest, error)
	findByTokenFn   func(string) (*AccountLinkRequest, error)
	markConfirmedFn func(int64, time.Time) (int64, error)
	markExpiredFn   func(int64, time.Time) error
	markUsedFn      func(int64, time.Time) (int64, error)
	expireStaleFn   func(time.Time) (int64, error)
	// revertConfirmedFn records the all-or-nothing rollback (IDP-003).
	revertConfirmedFn func(int64) error
}

func (m *mockAccountLinkRepo) Create(_ context.Context, e *AccountLinkRequest) (*AccountLinkRequest, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockAccountLinkRepo) CreateOrUpdate(_ context.Context, e *AccountLinkRequest) (*AccountLinkRequest, error) {
	return e, nil
}
func (m *mockAccountLinkRepo) FindByToken(_ context.Context, token string) (*AccountLinkRequest, error) {
	if m.findByTokenFn != nil {
		return m.findByTokenFn(token)
	}
	return nil, nil
}
func (m *mockAccountLinkRepo) MarkConfirmed(_ context.Context, id int64, at time.Time) (int64, error) {
	if m.markConfirmedFn != nil {
		return m.markConfirmedFn(id, at)
	}
	return 1, nil
}
func (m *mockAccountLinkRepo) MarkExpired(_ context.Context, id int64, at time.Time) error {
	if m.markExpiredFn != nil {
		return m.markExpiredFn(id, at)
	}
	return nil
}
func (m *mockAccountLinkRepo) MarkUsed(_ context.Context, id int64, at time.Time) (int64, error) {
	if m.markUsedFn != nil {
		return m.markUsedFn(id, at)
	}
	return 1, nil
}
func (m *mockAccountLinkRepo) DeleteExpired(context.Context, time.Time) (int64, error) { return 0, nil }
func (m *mockAccountLinkRepo) RevertConfirmed(_ context.Context, id int64) error {
	if m.revertConfirmedFn != nil {
		return m.revertConfirmedFn(id)
	}
	return nil
}
func (m *mockAccountLinkRepo) BindToBrowser(context.Context, string, string) error { return nil }
func (m *mockAccountLinkRepo) ExpireStale(_ context.Context, now time.Time) (int64, error) {
	if m.expireStaleFn != nil {
		return m.expireStaleFn(now)
	}
	return 0, nil
}

// mockIdentityLinker is a function-field mock of AccountIdentityLinker.
type mockIdentityLinker struct {
	findFn func(int64, string, string) (int64, bool, error)
	linkFn func(int64, int64, int64, string, string, []byte) error
}

type mockProviderNamer struct{ err error }

func (m mockProviderNamer) ProviderDisplayName(context.Context, int64, int64) (string, error) {
	return "Acme staff", m.err
}

func (m *mockIdentityLinker) FindLinkedUserID(_ context.Context, tenantID int64, provider, sub string) (int64, bool, error) {
	if m.findFn != nil {
		return m.findFn(tenantID, provider, sub)
	}
	return 0, false, nil
}
func (m *mockIdentityLinker) LinkIdentity(_ context.Context, tenantID, userID, identityProviderID int64, provider, sub string, claims []byte) error {
	if m.linkFn != nil {
		return m.linkFn(tenantID, userID, identityProviderID, provider, sub, claims)
	}
	return nil
}

func pendingLinkRequest() *AccountLinkRequest {
	return &AccountLinkRequest{
		AccountLinkRequestID:   1,
		AccountLinkRequestUUID: uuid.New(),
		TenantID:               1,
		ExistingUserID:         7,
		ProviderName:           "google",
		ProviderSubject:        "google|abc",
		Status:                 "pending",
		ConfirmationToken:      "tok",
		ExpiresAt:              time.Now().Add(10 * time.Minute),
		ProviderClaims:         []byte(`{"email":"a@b.com"}`),
		// Raised by a broker sign-in whose browser holds the binding "bind".
		BrowserBindingHash: ptrString(crypto.HashAuthorizationCode("bind")),
	}
}

func ptrString(s string) *string { return &s }

func existingUserRepo() *mockUserRepo {
	return &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) { return &User{UserID: 7}, nil }}
}

func TestAccountLinkService_Initiate(t *testing.T) {
	var created *AccountLinkRequest
	repo := &mockAccountLinkRepo{createFn: func(e *AccountLinkRequest) (*AccountLinkRequest, error) {
		created = e
		return e, nil
	}}
	svc := NewAccountLinkRequestService(repo, &mockUserRepo{}, &mockIdentityLinker{}, mockProviderNamer{})
	res, err := svc.Initiate(context.Background(), InitiateAccountLinkInput{
		TenantID: 1, ExistingUserID: 7, ProviderName: "google", ProviderSubject: "google|abc", ProviderEmail: "a@b.com",
	})
	assert.NoError(t, err)
	assert.Equal(t, "pending", res.Status)
	// AUN-009: the row holds the digest; only the caller sees the raw value.
	assert.NotEmpty(t, res.ConfirmationToken)
	assert.Equal(t, hashUserBearerToken(res.ConfirmationToken), created.ConfirmationToken)
	// TTL ~15 minutes.
	ttl := time.Until(created.ExpiresAt)
	assert.Greater(t, ttl, 14*time.Minute)
	assert.LessOrEqual(t, ttl, 15*time.Minute)
}

func TestAccountLinkService_Confirm(t *testing.T) {
	t.Run("success creates identity and marks confirmed", func(t *testing.T) {
		linked := false
		confirmed := false
		repo := &mockAccountLinkRepo{
			findByTokenFn:   func(string) (*AccountLinkRequest, error) { return pendingLinkRequest(), nil },
			markConfirmedFn: func(int64, time.Time) (int64, error) { confirmed = true; return 1, nil },
		}
		linker := &mockIdentityLinker{
			findFn: func(int64, string, string) (int64, bool, error) { return 0, false, nil },
			linkFn: func(int64, int64, int64, string, string, []byte) error { linked = true; return nil },
		}
		svc := NewAccountLinkRequestService(repo, existingUserRepo(), linker, mockProviderNamer{})
		res, err := svc.Confirm(context.Background(), "tok", "bind", 7, 1)
		assert.NoError(t, err)
		assert.Equal(t, int64(7), res.ExistingUserID)
		assert.True(t, linked)
		assert.True(t, confirmed)
	})

	// IDP-003: a confirm that loses the compare-and-set race links nothing.
	t.Run("a confirm that loses the race links nothing", func(t *testing.T) {
		repo := &mockAccountLinkRepo{
			findByTokenFn:   func(string) (*AccountLinkRequest, error) { return pendingLinkRequest(), nil },
			markConfirmedFn: func(int64, time.Time) (int64, error) { return 0, nil },
		}
		linker := &mockIdentityLinker{
			findFn: func(int64, string, string) (int64, bool, error) { return 0, false, nil },
			linkFn: func(int64, int64, int64, string, string, []byte) error {
				t.Fatal("a lost race must not link")
				return nil
			},
		}
		_, err := NewAccountLinkRequestService(repo, existingUserRepo(), linker, mockProviderNamer{}).Confirm(context.Background(), "tok", "bind", 7, 1)
		assert.ErrorContains(t, err, "no longer pending")
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockAccountLinkRepo{findByTokenFn: func(string) (*AccountLinkRequest, error) { return nil, nil }}
		svc := NewAccountLinkRequestService(repo, existingUserRepo(), &mockIdentityLinker{}, mockProviderNamer{})
		_, err := svc.Confirm(context.Background(), "tok", "bind", 7, 1)
		assert.Error(t, err)
	})

	t.Run("not pending is rejected", func(t *testing.T) {
		req := pendingLinkRequest()
		req.Status = "confirmed"
		repo := &mockAccountLinkRepo{findByTokenFn: func(string) (*AccountLinkRequest, error) { return req, nil }}
		svc := NewAccountLinkRequestService(repo, existingUserRepo(), &mockIdentityLinker{}, mockProviderNamer{})
		_, err := svc.Confirm(context.Background(), "tok", "bind", 7, 1)
		assert.Error(t, err)
	})

	t.Run("expired is rejected and marked expired", func(t *testing.T) {
		req := pendingLinkRequest()
		req.ExpiresAt = time.Now().Add(-time.Minute)
		markedExpired := false
		repo := &mockAccountLinkRepo{
			findByTokenFn: func(string) (*AccountLinkRequest, error) { return req, nil },
			markExpiredFn: func(int64, time.Time) error { markedExpired = true; return nil },
		}
		svc := NewAccountLinkRequestService(repo, existingUserRepo(), &mockIdentityLinker{}, mockProviderNamer{})
		_, err := svc.Confirm(context.Background(), "tok", "bind", 7, 1)
		assert.Error(t, err)
		assert.True(t, markedExpired)
	})

	t.Run("wrong authenticated user is forbidden", func(t *testing.T) {
		repo := &mockAccountLinkRepo{findByTokenFn: func(string) (*AccountLinkRequest, error) { return pendingLinkRequest(), nil }}
		svc := NewAccountLinkRequestService(repo, existingUserRepo(), &mockIdentityLinker{}, mockProviderNamer{})
		_, err := svc.Confirm(context.Background(), "tok", "bind", 999, 1) // authUserID != existing_user_id
		assert.Error(t, err)
	})

	t.Run("existing user deleted is rejected", func(t *testing.T) {
		repo := &mockAccountLinkRepo{findByTokenFn: func(string) (*AccountLinkRequest, error) { return pendingLinkRequest(), nil }}
		deletedUserRepo := &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) { return nil, nil }}
		svc := NewAccountLinkRequestService(repo, deletedUserRepo, &mockIdentityLinker{}, mockProviderNamer{})
		_, err := svc.Confirm(context.Background(), "tok", "bind", 7, 1)
		assert.Error(t, err)
	})

	t.Run("provider already linked to a different user is rejected", func(t *testing.T) {
		repo := &mockAccountLinkRepo{findByTokenFn: func(string) (*AccountLinkRequest, error) { return pendingLinkRequest(), nil }}
		linker := &mockIdentityLinker{findFn: func(int64, string, string) (int64, bool, error) { return 999, true, nil }}
		svc := NewAccountLinkRequestService(repo, existingUserRepo(), linker, mockProviderNamer{})
		_, err := svc.Confirm(context.Background(), "tok", "bind", 7, 1)
		assert.Error(t, err)
	})

	t.Run("already linked to same user is idempotent success", func(t *testing.T) {
		linkCalled := false
		confirmed := false
		repo := &mockAccountLinkRepo{
			findByTokenFn:   func(string) (*AccountLinkRequest, error) { return pendingLinkRequest(), nil },
			markConfirmedFn: func(int64, time.Time) (int64, error) { confirmed = true; return 1, nil },
		}
		linker := &mockIdentityLinker{
			findFn: func(int64, string, string) (int64, bool, error) { return 7, true, nil },
			linkFn: func(int64, int64, int64, string, string, []byte) error { linkCalled = true; return nil },
		}
		svc := NewAccountLinkRequestService(repo, existingUserRepo(), linker, mockProviderNamer{})
		_, err := svc.Confirm(context.Background(), "tok", "bind", 7, 1)
		assert.NoError(t, err)
		assert.False(t, linkCalled, "must not re-create an existing identity link")
		assert.True(t, confirmed)
	})
}

// IDP-003: the link is bound to the browser that signed in with the provider;
// a forwarded link cannot be read or confirmed elsewhere, and confirm-and-link
// is all or nothing.
func TestAccountLinkService_BrowserBinding(t *testing.T) {
	repo := func(revert *bool) *mockAccountLinkRepo {
		return &mockAccountLinkRepo{
			findByTokenFn:     func(string) (*AccountLinkRequest, error) { return pendingLinkRequest(), nil },
			revertConfirmedFn: func(int64) error { *revert = true; return nil },
		}
	}

	t.Run("another browser cannot confirm", func(t *testing.T) {
		var reverted, linked bool
		svc := NewAccountLinkRequestService(repo(&reverted), existingUserRepo(), &mockIdentityLinker{
			linkFn: func(int64, int64, int64, string, string, []byte) error { linked = true; return nil },
		}, mockProviderNamer{})
		for _, binding := range []string{"", "someone-else"} {
			_, err := svc.Confirm(context.Background(), "tok", binding, 7, 1)
			var forbidden *apperror.ForbiddenError
			require.ErrorAs(t, err, &forbidden)
		}
		assert.False(t, linked)
	})

	t.Run("a request with no binding is never confirmable", func(t *testing.T) {
		req := pendingLinkRequest()
		req.BrowserBindingHash = nil
		svc := NewAccountLinkRequestService(&mockAccountLinkRepo{
			findByTokenFn: func(string) (*AccountLinkRequest, error) { return req, nil },
		}, existingUserRepo(), &mockIdentityLinker{}, mockProviderNamer{})
		_, err := svc.Confirm(context.Background(), "tok", "bind", 7, 1)
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, err, &forbidden)
	})

	t.Run("a failed link reverts the confirmation", func(t *testing.T) {
		var reverted bool
		svc := NewAccountLinkRequestService(repo(&reverted), existingUserRepo(), &mockIdentityLinker{
			linkFn: func(int64, int64, int64, string, string, []byte) error { return assert.AnError },
		}, mockProviderNamer{})
		_, err := svc.Confirm(context.Background(), "tok", "bind", 7, 1)
		require.Error(t, err)
		assert.True(t, reverted)
	})

	t.Run("describe shows the upstream identity to the bound browser only", func(t *testing.T) {
		var reverted bool
		req := pendingLinkRequest()
		email := "a@b.com"
		req.ProviderEmail = &email
		req.ProviderClaims = []byte(`{"preferred_username":"ann.b"}`)
		r := repo(&reverted)
		r.findByTokenFn = func(string) (*AccountLinkRequest, error) { return req, nil }
		svc := NewAccountLinkRequestService(r, existingUserRepo(), &mockIdentityLinker{}, mockProviderNamer{})

		d, err := svc.Describe(context.Background(), "tok", "bind")
		require.NoError(t, err)
		assert.Equal(t, "google", d.Provider)
		assert.Equal(t, "Acme staff", d.ProviderName)
		assert.Equal(t, "a@b.com", d.Email)
		assert.Equal(t, "ann.b", d.DisplayName)

		_, err = svc.Describe(context.Background(), "tok", "other")
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, err, &forbidden)

		svc = NewAccountLinkRequestService(r, existingUserRepo(), &mockIdentityLinker{}, mockProviderNamer{err: assert.AnError})
		_, err = svc.Describe(context.Background(), "tok", "bind")
		require.Error(t, err)
	})
}
