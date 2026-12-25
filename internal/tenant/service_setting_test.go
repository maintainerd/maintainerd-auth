package tenant

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func newTenantSettingSvc(repo *mockTenantSettingRepo) TenantSettingService {
	rec, _ := auditlog.NewRecorder(&captureAuditLogger{}, nil)
	svc, _ := NewTenantSettingService(repo, rec)
	return svc
}

func newTenantSetting(tenantID int64) *TenantSetting {
	return &TenantSetting{
		TenantSettingID:   1,
		TenantSettingUUID: uuid.New(),
		TenantID:          tenantID,
		RateLimitConfig:   datatypes.JSON([]byte(`{"max_rps":100}`)),
		AuditConfig:       datatypes.JSON([]byte(`{"enabled":true}`)),
		MaintenanceConfig: datatypes.JSON([]byte(`{"active":false}`)),
	}
}

// ---------------------------------------------------------------------------
// Get
// ---------------------------------------------------------------------------

func TestTenantSettingService_Get(t *testing.T) {
	t.Run("existing record", func(t *testing.T) {
		ts := newTenantSetting(1)
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
		})
		res, err := svc.Get(context.Background(), 1)
		require.NoError(t, err)
		assert.Equal(t, ts.TenantSettingUUID, res.TenantSettingUUID)
		assert.NotNil(t, res.RateLimitConfig)
	})

	t.Run("auto-creates default when not found", func(t *testing.T) {
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return nil, nil },
			createFn: func(e *TenantSetting) (*TenantSetting, error) {
				e.TenantSettingUUID = uuid.New()
				return e, nil
			},
		})
		res, err := svc.Get(context.Background(), 1)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})

	t.Run("FindByTenantID error", func(t *testing.T) {
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return nil, errors.New("db") },
		})
		_, err := svc.Get(context.Background(), 1)
		require.Error(t, err)
	})

	t.Run("create default error", func(t *testing.T) {
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return nil, nil },
			createFn: func(_ *TenantSetting) (*TenantSetting, error) {
				return nil, errors.New("create fail")
			},
		})
		_, err := svc.Get(context.Background(), 1)
		require.Error(t, err)
	})
}

// ---------------------------------------------------------------------------
// GetRateLimitConfig / GetAuditConfig / GetMaintenanceConfig
// ---------------------------------------------------------------------------

func TestTenantSettingService_GetRateLimitConfig(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ts := newTenantSetting(1)
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
		})
		cfg, err := svc.GetRateLimitConfig(context.Background(), 1)
		require.NoError(t, err)
		assert.Equal(t, float64(100), cfg["max_rps"])
	})

	t.Run("repo error", func(t *testing.T) {
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return nil, errors.New("fail") },
		})
		_, err := svc.GetRateLimitConfig(context.Background(), 1)
		require.Error(t, err)
	})

	t.Run("auto-creates when missing", func(t *testing.T) {
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return nil, nil },
			createFn: func(e *TenantSetting) (*TenantSetting, error) {
				e.TenantSettingUUID = uuid.New()
				return e, nil
			},
		})
		cfg, err := svc.GetRateLimitConfig(context.Background(), 1)
		require.NoError(t, err)
		assert.NotNil(t, cfg)
	})
}

func TestTenantSettingService_GetAuditConfig(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ts := newTenantSetting(1)
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
		})
		cfg, err := svc.GetAuditConfig(context.Background(), 1)
		require.NoError(t, err)
		assert.Equal(t, true, cfg["enabled"])
	})

	t.Run("repo error", func(t *testing.T) {
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return nil, errors.New("fail") },
		})
		_, err := svc.GetAuditConfig(context.Background(), 1)
		require.Error(t, err)
	})
}

func TestTenantSettingService_GetMaintenanceConfig(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ts := newTenantSetting(1)
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
		})
		cfg, err := svc.GetMaintenanceConfig(context.Background(), 1)
		require.NoError(t, err)
		assert.Equal(t, false, cfg["active"])
	})

	t.Run("repo error", func(t *testing.T) {
		svc := newTenantSettingSvc(&mockTenantSettingRepo{
			findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return nil, errors.New("fail") },
		})
		_, err := svc.GetMaintenanceConfig(context.Background(), 1)
		require.Error(t, err)
	})
}

// ---------------------------------------------------------------------------
// UpdateRateLimitConfig / UpdateAuditConfig / UpdateMaintenanceConfig
// ---------------------------------------------------------------------------

func TestTenantSettingService_UpdateConfigSections(t *testing.T) {
	sections := []struct {
		name   string
		column string
		update func(TenantSettingService, map[string]any) (*TenantSettingServiceDataResult, error)
	}{
		{"rate limit", "rate_limit_config", func(s TenantSettingService, c map[string]any) (*TenantSettingServiceDataResult, error) {
			return s.UpdateRateLimitConfig(context.Background(), 1, c)
		}},
		{"audit", "audit_config", func(s TenantSettingService, c map[string]any) (*TenantSettingServiceDataResult, error) {
			return s.UpdateAuditConfig(context.Background(), 1, c)
		}},
		{"maintenance", "maintenance_config", func(s TenantSettingService, c map[string]any) (*TenantSettingServiceDataResult, error) {
			return s.UpdateMaintenanceConfig(context.Background(), 1, c)
		}},
	}
	for _, sec := range sections {
		t.Run(sec.name+" success merges only the posted keys into its column", func(t *testing.T) {
			ts := newTenantSetting(1)
			var gotColumn, gotPatch string
			svc := newTenantSettingSvc(&mockTenantSettingRepo{
				findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
				mergeConfigFn: func(tid int64, column string, patch []byte) (*TenantSetting, error) {
					assert.Equal(t, int64(1), tid)
					gotColumn, gotPatch = column, string(patch)
					return ts, nil
				},
				createOrUpdateFn: func(*TenantSetting) (*TenantSetting, error) {
					t.Fatal("a section save must not write the whole row back (DAT-013)")
					return nil, nil
				},
			})
			res, err := sec.update(svc, map[string]any{"k": 1})
			require.NoError(t, err)
			assert.NotNil(t, res)
			assert.Equal(t, sec.column, gotColumn)
			assert.JSONEq(t, `{"k":1}`, gotPatch)
		})

		t.Run(sec.name+" nil payload merges an empty object", func(t *testing.T) {
			ts := newTenantSetting(1)
			var gotPatch string
			svc := newTenantSettingSvc(&mockTenantSettingRepo{
				findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
				mergeConfigFn: func(_ int64, _ string, patch []byte) (*TenantSetting, error) {
					gotPatch = string(patch)
					return ts, nil
				},
			})
			_, err := sec.update(svc, nil)
			require.NoError(t, err)
			assert.Equal(t, `{}`, gotPatch)
		})

		t.Run(sec.name+" getOrCreate error", func(t *testing.T) {
			svc := newTenantSettingSvc(&mockTenantSettingRepo{
				findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return nil, errors.New("db") },
			})
			_, err := sec.update(svc, map[string]any{})
			require.Error(t, err)
		})

		t.Run(sec.name+" merge error", func(t *testing.T) {
			ts := newTenantSetting(1)
			svc := newTenantSettingSvc(&mockTenantSettingRepo{
				findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
				mergeConfigFn: func(int64, string, []byte) (*TenantSetting, error) {
					return nil, errors.New("save")
				},
			})
			_, err := sec.update(svc, map[string]any{})
			require.Error(t, err)
		})

		t.Run(sec.name+" row gone before the merge is not found", func(t *testing.T) {
			ts := newTenantSetting(1)
			svc := newTenantSettingSvc(&mockTenantSettingRepo{
				findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
				mergeConfigFn:    func(int64, string, []byte) (*TenantSetting, error) { return nil, nil },
			})
			_, err := sec.update(svc, map[string]any{})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "not found")
		})
	}
}

// ---------------------------------------------------------------------------
// updateConfig — invalid configType (covers the default switch branch)
// ---------------------------------------------------------------------------

func TestTenantSettingService_updateConfig_invalidConfigType(t *testing.T) {
	ts := newTenantSetting(1)
	repo := &mockTenantSettingRepo{
		findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
	}

	// Access the concrete type to call the unexported helper directly.
	svc := &tenantSettingService{tenantSettingRepo: repo}
	_, err := svc.updateConfig(context.Background(), 1, "bogus", map[string]any{"x": 1})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid config type")
}

func TestTenantSettingService_updateConfig_marshalError(t *testing.T) {
	ts := newTenantSetting(1)
	repo := &mockTenantSettingRepo{
		findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return ts, nil },
	}

	svc := &tenantSettingService{tenantSettingRepo: repo}
	// A channel value cannot be marshalled to JSON.
	_, err := svc.updateConfig(context.Background(), 1, "rate_limit", map[string]any{"bad": make(chan int)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid config payload")
}

// ARC-002: a settings update records the changed section before and after,
// whatever the transport; a failed merge records nothing.
func TestTenantSettingService_RecordsAudit(t *testing.T) {
	before := newTenantSetting(7)
	after := newTenantSetting(7)
	after.RateLimitConfig = datatypes.JSON([]byte(`{"max_rps":5}`))
	var mergeErr error
	repo := &mockTenantSettingRepo{
		findByTenantIDFn: func(_ int64) (*TenantSetting, error) { return before, nil },
		mergeConfigFn: func(int64, string, []byte) (*TenantSetting, error) {
			if mergeErr != nil {
				return nil, mergeErr
			}
			return after, nil
		},
	}
	rec, audit := testAudit(t)
	svc, err := NewTenantSettingService(repo, rec)
	require.NoError(t, err)

	_, err = svc.UpdateRateLimitConfig(context.Background(), 7, map[string]any{"max_rps": 5})
	require.NoError(t, err)
	require.Len(t, audit.entries, 1)
	e := audit.entries[0]
	assert.Equal(t, "tenant_setting.update_rate_limit", e.Action)
	assert.Equal(t, "tenant_setting", e.ResourceType)
	assert.Equal(t, int64(7), e.TenantID)
	assert.Equal(t, "7", e.ResourceID)
	assert.JSONEq(t, `{"before":{"max_rps":100},"after":{"max_rps":5}}`, e.Changes)

	mergeErr = errors.New("db down")
	_, err = svc.UpdateRateLimitConfig(context.Background(), 7, map[string]any{"max_rps": 5})
	require.Error(t, err)
	assert.Len(t, audit.entries, 1, "a failed update records nothing")

	_, err = NewTenantSettingService(repo, nil)
	require.Error(t, err, "the audit recorder is required")
}
