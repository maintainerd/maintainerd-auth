package federation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// auditWIFRepo holds one federation and records the writes made to it.
type auditWIFRepo struct {
	WorkloadIdentityFederationRepository
	fed       WorkloadIdentityFederation
	updateErr error
	deleteErr error
}

func (r *auditWIFRepo) FindByUUIDAndTenantID(_ context.Context, id uuid.UUID, tenantID int64) (*WorkloadIdentityFederation, error) {
	if id != r.fed.WorkloadIdentityFederationUUID || tenantID != r.fed.TenantID {
		return nil, nil
	}
	f := r.fed
	return &f, nil
}

func (r *auditWIFRepo) UpdateByUUID(_ context.Context, _ any, data any) (*WorkloadIdentityFederation, error) {
	if r.updateErr != nil {
		return nil, r.updateErr
	}
	f := r.fed
	f.Name = data.(map[string]any)["name"].(string)
	return &f, nil
}

func (r *auditWIFRepo) DeleteByUUID(context.Context, any) error { return r.deleteErr }

// clientsFor answers the client lookup behind the result's client UUID.
func clientsFor(clientUUID uuid.UUID) *fakeClients {
	return &fakeClients{byID: map[int64]*shared.WorkloadClientRef{9: {ClientID: 9, ClientUUID: clientUUID, TenantID: 4, Status: "active"}}}
}

// ARC-002: the service, not the handler, records the management audit row, so
// REST and gRPC are audited alike. The actor comes from the verified context.
func TestWorkloadFederation_ServiceRecordsAudit(t *testing.T) {
	fedUUID, clientUUID := uuid.New(), uuid.New()
	fed := WorkloadIdentityFederation{
		WorkloadIdentityFederationUUID: fedUUID, TenantID: 4, ClientID: 9, Name: "ci",
		IssuerURL: "https://token.actions.githubusercontent.com", Audience: "orders-api", SubjectClaim: "sub",
	}
	ctx := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{User: &authctx.AuthUser{UserID: 42}})

	t.Run("update records before and after", func(t *testing.T) {
		rec, audit := testRecorder(t)
		svc := newTestWIFService(t, WorkloadIdentityFederationDeps{Clients: clientsFor(clientUUID), Repo: &auditWIFRepo{fed: fed}, Audiences: allowAudience{}, Audit: rec})
		_, err := svc.Update(ctx, 4, fedUUID, WorkloadIdentityFederationUpdateInput{Name: "ci-renamed", IssuerURL: fed.IssuerURL, Audience: fed.Audience})
		require.NoError(t, err)

		require.Len(t, audit.entries, 1)
		e := audit.entries[0]
		assert.Equal(t, "update", e.Action)
		assert.Equal(t, wifAuditResource, e.ResourceType)
		assert.Equal(t, fedUUID.String(), e.ResourceID)
		assert.Equal(t, "success", e.Outcome)
		require.NotNil(t, e.ActorUserID)
		assert.Equal(t, int64(42), *e.ActorUserID)
		var changes struct{ Before, After map[string]any }
		require.NoError(t, json.Unmarshal([]byte(e.Changes), &changes))
		assert.Equal(t, "ci", changes.Before["name"])
		assert.Equal(t, "ci-renamed", changes.After["name"])
		assert.Equal(t, clientUUID.String(), changes.After["client_id"])
	})

	t.Run("delete records the removed federation", func(t *testing.T) {
		rec, audit := testRecorder(t)
		svc := newTestWIFService(t, WorkloadIdentityFederationDeps{Clients: clientsFor(clientUUID), Repo: &auditWIFRepo{fed: fed}, Audiences: allowAudience{}, Audit: rec})
		_, err := svc.Delete(ctx, 4, fedUUID)
		require.NoError(t, err)

		require.Len(t, audit.entries, 1)
		e := audit.entries[0]
		assert.Equal(t, "delete", e.Action)
		assert.Equal(t, "success", e.Outcome)
		var changes map[string]map[string]any
		require.NoError(t, json.Unmarshal([]byte(e.Changes), &changes))
		assert.Equal(t, "ci", changes["before"]["name"])
		assert.NotContains(t, changes, "after")
	})

	t.Run("a failed delete is recorded without a payload", func(t *testing.T) {
		rec, audit := testRecorder(t)
		svc := newTestWIFService(t, WorkloadIdentityFederationDeps{Clients: clientsFor(clientUUID), Repo: &auditWIFRepo{fed: fed, deleteErr: errors.New("db down")}, Audiences: allowAudience{}, Audit: rec})
		_, err := svc.Delete(ctx, 4, fedUUID)
		require.ErrorContains(t, err, "db down")

		require.Len(t, audit.entries, 1)
		assert.Equal(t, "failure", audit.entries[0].Outcome)
		assert.Equal(t, fedUUID.String(), audit.entries[0].ResourceID)
		assert.Empty(t, audit.entries[0].Changes)
	})

	t.Run("a failed update is answered and recorded as a failure", func(t *testing.T) {
		for name, tc := range map[string]struct {
			save error
			want string
		}{
			"database error": {errors.New("db down"), "db down"},
			"trust taken":    {fmt.Errorf("%w: %w", gorm.ErrDuplicatedKey, &pgconn.PgError{ConstraintName: "uq_workload_identity_federations_trust_key"}), "another federation already trusts this subject pattern"},
			"name taken":     {gorm.ErrDuplicatedKey, "a workload identity federation with this name already exists"},
		} {
			rec, audit := testRecorder(t)
			svc := newTestWIFService(t, WorkloadIdentityFederationDeps{Clients: clientsFor(clientUUID), Repo: &auditWIFRepo{fed: fed, updateErr: tc.save}, Audiences: allowAudience{}, Audit: rec})
			_, err := svc.Update(ctx, 4, fedUUID, WorkloadIdentityFederationUpdateInput{Name: "x", IssuerURL: fed.IssuerURL, Audience: fed.Audience})
			require.ErrorContains(t, err, tc.want, name)
			require.Len(t, audit.entries, 1, name)
			assert.Equal(t, "failure", audit.entries[0].Outcome, name)
		}
	})

	t.Run("the constructor refuses a missing recorder", func(t *testing.T) {
		_, err := NewWorkloadIdentityFederationService(WorkloadIdentityFederationDeps{Audiences: allowAudience{}})
		require.Error(t, err)
	})
}
