package oauth

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	jwtplatform "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// captureAuditLogger keeps every audit row a service writes.
type captureAuditLogger struct{ entries []auditlog.LogEntry }

func (c *captureAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	return nil
}

// newKeyRotationSvc builds the service, with a discarding recorder when the
// test sets none.
func newKeyRotationSvc(t testing.TB, d KeyRotationServiceDeps) KeyRotationService {
	t.Helper()
	if d.Audit == nil {
		rec, err := auditlog.NewRecorder(&captureAuditLogger{}, nil)
		require.NoError(t, err)
		d.Audit = rec
	}
	svc, err := NewKeyRotationService(d)
	require.NoError(t, err)
	return svc
}

func TestNewKeyRotationService_RequiresAnAuditRecorder(t *testing.T) {
	_, err := NewKeyRotationService(KeyRotationServiceDeps{Repo: &fakeSigningKeyRepo{}})
	require.Error(t, err)
}

func TestKeyRotationService_RecordsAudit(t *testing.T) {
	operator := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{
		User: &authctx.AuthUser{UserID: 11}, Tenant: &authctx.AuthTenant{TenantID: 4},
	})
	recorder := func(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
		l := &captureAuditLogger{}
		rec, err := auditlog.NewRecorder(l, nil)
		require.NoError(t, err)
		return rec, l
	}
	after := func(t *testing.T, e auditlog.LogEntry) map[string]any {
		var c map[string]map[string]any
		require.NoError(t, json.Unmarshal([]byte(e.Changes), &c))
		return c["after"]
	}

	t.Run("rotate names the new and the previous key", func(t *testing.T) {
		rec, logs := recorder(t)
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, nowForTest())}}
		previous := jwtplatform.ActiveKID()
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo, DB: &gorm.DB{}, Audit: rec})

		require.NoError(t, svc.Rotate(operator))

		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, "signing_key.rotate", e.Action)
		assert.Equal(t, "signing_key", e.ResourceType)
		assert.Equal(t, int64(4), e.TenantID, "global keys are audited in the operator's tenant")
		require.NotNil(t, e.ActorUserID)
		assert.Equal(t, int64(11), *e.ActorUserID)
		assert.Equal(t, repo.created[0].KID, e.ResourceID)
		assert.Equal(t, previous, after(t, e)["previous_kid"])
		assert.NotContains(t, e.Changes, "PRIVATE KEY")
	})

	t.Run("compromising the signer records its replacement", func(t *testing.T) {
		rec, logs := recorder(t)
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, nowForTest())}}
		leakedKID := tokenKID(t, mintTestAccessToken(t))
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo, Audit: rec})

		require.NoError(t, svc.MarkCompromised(operator, leakedKID))

		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, "signing_key.mark_compromised", e.Action)
		assert.Equal(t, leakedKID, e.ResourceID)
		assert.Equal(t, "success", e.Outcome)
		a := after(t, e)
		assert.Equal(t, true, a["was_signing"])
		assert.Equal(t, jwtplatform.ActiveKID(), a["replaced_by"])
	})

	t.Run("retire", func(t *testing.T) {
		rec, logs := recorder(t)
		env := envKeyRow(t, nowForTest())
		repo := &fakeSigningKeyRepo{keys: []SigningKey{env}}
		require.NoError(t, rotateGlobalSigningKey(context.Background(), repo))
		agePastRetention(repo)
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo, Audit: rec})

		require.NoError(t, svc.Retire(operator, env.KID))

		require.Len(t, logs.entries, 1)
		assert.Equal(t, "signing_key.retire", logs.entries[0].Action)
		assert.Equal(t, env.KID, logs.entries[0].ResourceID)
		assert.Equal(t, "retired", after(t, logs.entries[0])["status"])
	})

	t.Run("a refused retire records nothing", func(t *testing.T) {
		rec, logs := recorder(t)
		env := envKeyRow(t, nowForTest())
		repo := &fakeSigningKeyRepo{keys: []SigningKey{env}}
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo, Audit: rec})

		require.Error(t, svc.Retire(operator, env.KID), "the last active key cannot be retired")
		assert.Empty(t, logs.entries)
	})
}
