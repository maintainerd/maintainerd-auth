package tenant

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// MTN-018: a slug released by a rename or a delete is reserved for
// SlugReservationPeriod for the tenant that released it, and a tenant is
// always created pending.
func TestTenantService_SlugReservation(t *testing.T) {
	// reservedBy says slug "acme" was released by tenant 1 within the window.
	reservedBy := func(slug string, tenantID int64, since time.Time) (bool, error) {
		assert.WithinDuration(t, time.Now().Add(-SlugReservationPeriod), since, time.Minute)
		return slug == "acme" && tenantID != 1, nil
	}
	direct := func(repo *mockTenantRepo) TenantService {
		return newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
		})
	}

	t.Run("create refuses a slug another tenant released", func(t *testing.T) {
		repo := &mockTenantRepo{slugReservedFn: reservedBy, createOrUpdateFn: func(*Tenant) (*Tenant, error) {
			t.Fatal("must not create")
			return nil, nil
		}}
		_, err := direct(repo).Create(context.Background(), "acme", "Acme", "desc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reserved")
	})

	t.Run("create starts pending whatever the caller wanted", func(t *testing.T) {
		var saved *Tenant
		repo := &mockTenantRepo{
			slugReservedFn:   reservedBy,
			createOrUpdateFn: func(e *Tenant) (*Tenant, error) { saved = e; return e, nil },
			findByUUIDFn:     func(any, ...string) (*Tenant, error) { return saved, nil },
		}
		res, err := direct(repo).Create(context.Background(), "globex", "Globex", "desc")
		require.NoError(t, err)
		assert.Equal(t, shared.StatusPending, res.Status)
	})

	current := func(id int64, name string) *mockTenantRepo {
		return &mockTenantRepo{slugReservedFn: reservedBy, findByUUIDFn: func(any, ...string) (*Tenant, error) {
			return &Tenant{TenantID: id, TenantUUID: uuid.New(), Name: name, Status: shared.StatusActive}, nil
		}}
	}

	t.Run("a rename releases the old slug", func(t *testing.T) {
		repo := current(2, "initech")
		_, err := direct(repo).Update(context.Background(), uuid.New(), "initrode", "Initrode", "desc", shared.StatusActive)
		require.NoError(t, err)
		assert.Equal(t, []string{"initech"}, repo.released)
	})

	t.Run("a rename to a slug another tenant released is refused", func(t *testing.T) {
		repo := current(2, "initech")
		_, err := direct(repo).Update(context.Background(), uuid.New(), "acme", "Acme", "desc", shared.StatusActive)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reserved")
		assert.Empty(t, repo.released)
	})

	t.Run("the tenant that released a slug may take it back", func(t *testing.T) {
		repo := current(1, "acme-new")
		_, err := direct(repo).Update(context.Background(), uuid.New(), "acme", "Acme", "desc", shared.StatusActive)
		require.NoError(t, err)
	})

	t.Run("a delete releases the slug", func(t *testing.T) {
		repo := current(3, "umbrella")
		_, err := direct(repo).DeleteByUUID(context.Background(), uuid.New(), 1)
		require.NoError(t, err)
		assert.Equal(t, []string{"umbrella"}, repo.released)
	})
}

// MTN-022: the root tenant keeps its (reserved) slug and may edit its display
// name; its slug and status still cannot change, and no tenant is renamed to
// a reserved slug.
func TestTenantService_RootDisplayNameEditable(t *testing.T) {
	root := func() *mockTenantRepo {
		return &mockTenantRepo{findByUUIDFn: func(any, ...string) (*Tenant, error) {
			return &Tenant{TenantID: 999, IsSystem: true, Name: "system", Status: shared.StatusActive}, nil
		}}
	}
	require.NoError(t, TenantUpdateRequestDTO{Name: "system", DisplayName: "Platform IT", Description: "the root tenant", Status: shared.StatusActive}.Validate(),
		"the DTO accepts the root's own reserved name")

	res, err := newTestTenantService(t, TenantServiceDeps{
		TenantRepo: root(),
	}).Update(context.Background(), uuid.New(), "system", "Platform IT", "the root tenant", shared.StatusActive)
	require.NoError(t, err)
	assert.Equal(t, "Platform IT", res.DisplayName)

	_, err = newTestTenantService(t, TenantServiceDeps{
		TenantRepo: root(),
	}).Update(context.Background(), uuid.New(), "platform", "Platform IT", "the root tenant", shared.StatusActive)
	require.Error(t, err, "the root's slug")
	_, err = newTestTenantService(t, TenantServiceDeps{
		TenantRepo: root(),
	}).Update(context.Background(), uuid.New(), "system", "Platform IT", "the root tenant", shared.StatusSuspended)
	require.Error(t, err, "the root's status")

	regular := &mockTenantRepo{findByUUIDFn: func(any, ...string) (*Tenant, error) {
		return &Tenant{TenantID: 5, Name: "acme", Status: shared.StatusActive}, nil
	}}
	_, err = newTestTenantService(t, TenantServiceDeps{
		TenantRepo: regular,
	}).Update(context.Background(), uuid.New(), "console", "Acme", "desc", shared.StatusActive)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reserved")
}
