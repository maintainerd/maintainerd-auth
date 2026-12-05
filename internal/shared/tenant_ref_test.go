package shared

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

type fakeTenantRefs struct {
	byID      map[int64]uuid.UUID
	byUUID    map[uuid.UUID]int64
	idCalls   int
	uuidCalls int
}

func (f *fakeTenantRefs) TenantUUIDByID(_ context.Context, id int64) (uuid.UUID, bool) {
	f.idCalls++
	u, ok := f.byID[id]
	return u, ok
}

func (f *fakeTenantRefs) TenantIDByUUID(_ context.Context, u uuid.UUID) (int64, bool) {
	f.uuidCalls++
	id, ok := f.byUUID[u]
	return id, ok
}

func TestTenantRefs(t *testing.T) {
	known := uuid.MustParse("6f1c2c7e-1d7a-4d0e-9b1a-3a2b1c0d9e8f")
	unknown := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	newCtx := func() (context.Context, *fakeTenantRefs) {
		f := &fakeTenantRefs{byID: map[int64]uuid.UUID{7: known}, byUUID: map[uuid.UUID]int64{known: 7}}
		return WithTenantRefs(context.Background(), f), f
	}

	t.Run("TenantUUIDByID resolves a known id", func(t *testing.T) {
		ctx, f := newCtx()
		assert.Equal(t, known, TenantUUIDByID(ctx, 7))
		assert.Equal(t, 1, f.idCalls)
	})
	t.Run("TenantUUIDByID unknown id is Nil", func(t *testing.T) {
		ctx, _ := newCtx()
		assert.Equal(t, uuid.Nil, TenantUUIDByID(ctx, 8))
	})
	t.Run("TenantUUIDByID non-positive id short-circuits", func(t *testing.T) {
		ctx, f := newCtx()
		assert.Equal(t, uuid.Nil, TenantUUIDByID(ctx, 0))
		assert.Equal(t, uuid.Nil, TenantUUIDByID(ctx, -1))
		assert.Zero(t, f.idCalls, "resolver must not be consulted")
	})
	t.Run("TenantUUIDByID without resolver is Nil", func(t *testing.T) {
		assert.Equal(t, uuid.Nil, TenantUUIDByID(context.Background(), 7))
	})

	t.Run("TenantUUIDStringByID known id", func(t *testing.T) {
		ctx, _ := newCtx()
		assert.Equal(t, known.String(), TenantUUIDStringByID(ctx, 7))
	})
	t.Run("TenantUUIDStringByID unresolved is empty, not a zero uuid", func(t *testing.T) {
		ctx, _ := newCtx()
		assert.Equal(t, "", TenantUUIDStringByID(ctx, 8))
	})

	t.Run("TenantIDByUUID resolves a known uuid", func(t *testing.T) {
		ctx, _ := newCtx()
		assert.Equal(t, int64(7), TenantIDByUUID(ctx, known))
	})
	t.Run("TenantIDByUUID unknown uuid is 0", func(t *testing.T) {
		ctx, _ := newCtx()
		assert.Equal(t, int64(0), TenantIDByUUID(ctx, unknown))
	})
	t.Run("TenantIDByUUID Nil short-circuits", func(t *testing.T) {
		ctx, f := newCtx()
		assert.Equal(t, int64(0), TenantIDByUUID(ctx, uuid.Nil))
		assert.Zero(t, f.uuidCalls)
	})
	t.Run("TenantIDByUUID without resolver is 0", func(t *testing.T) {
		assert.Equal(t, int64(0), TenantIDByUUID(context.Background(), known))
	})

	t.Run("TenantIDByUUIDString known uuid", func(t *testing.T) {
		ctx, _ := newCtx()
		assert.Equal(t, int64(7), TenantIDByUUIDString(ctx, known.String()))
	})
	t.Run("TenantIDByUUIDString empty is 0", func(t *testing.T) {
		ctx, f := newCtx()
		assert.Equal(t, int64(0), TenantIDByUUIDString(ctx, ""))
		assert.Zero(t, f.uuidCalls)
	})
	t.Run("TenantIDByUUIDString invalid uuid is 0", func(t *testing.T) {
		ctx, f := newCtx()
		assert.Equal(t, int64(0), TenantIDByUUIDString(ctx, "7"), "an internal id must not be accepted as a claim")
		assert.Zero(t, f.uuidCalls)
	})
}
