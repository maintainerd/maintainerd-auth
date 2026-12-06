package idp

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An invite reads its flow through the owner: the tenant's live flow by uuid,
// with the client it registers into.
func TestRegistrationFlowService_InviteFlow(t *testing.T) {
	flowUUID := uuid.New()
	cases := []struct {
		name string
		flow *RegistrationFlow
		err  error
		want *shared.RegistrationFlowRef
	}{
		{"found", &RegistrationFlow{RegistrationFlowID: 3, ClientID: 9, Status: shared.StatusActive},
			nil, &shared.RegistrationFlowRef{RegistrationFlowID: 3, ClientID: 9, Status: shared.StatusActive}},
		{"miss", nil, nil, nil},
		{"read error", nil, assert.AnError, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newRFSvcMocks()
			var got []any
			m.flowRepo.findByUUIDAndTenantIDFn = func(id uuid.UUID, tenantID int64, preloads ...string) (*RegistrationFlow, error) {
				got = []any{id, tenantID, len(preloads)}
				return tc.flow, tc.err
			}
			ref, err := m.svc(nil).InviteFlow(context.Background(), flowUUID, 7)
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, ref)
			assert.Equal(t, []any{flowUUID, int64(7), 0}, got)
		})
	}
}

func TestRegistrationFlowService_FlowRoleIDs(t *testing.T) {
	m := newRFSvcMocks()
	m.flowRoleRepo.findRoleIDsByRegistrationFlowIDFn = func(id int64) ([]int64, error) {
		assert.Equal(t, int64(3), id)
		return []int64{11, 12}, assert.AnError
	}
	ids, err := m.svc(nil).FlowRoleIDs(context.Background(), 3)
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []int64{11, 12}, ids)
}

// The role ids come from registration_flow_roles alone, with no preload.
func TestRegistrationFlowRoleRepository_FindRoleIDsByRegistrationFlowID(t *testing.T) {
	const q = `SELECT "role_id" FROM "registration_flow_roles" WHERE registration_flow_id = \$1$`
	t.Run("ids", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q).WithArgs(int64(3)).
			WillReturnRows(sqlmock.NewRows([]string{"role_id"}).AddRow(int64(11)).AddRow(int64(12)))
		ids, err := NewRegistrationFlowRoleRepository(db).FindRoleIDsByRegistrationFlowID(context.Background(), 3)
		require.NoError(t, err)
		assert.Equal(t, []int64{11, 12}, ids)
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("query error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q).WithArgs(int64(3)).WillReturnError(assert.AnError)
		_, err := NewRegistrationFlowRoleRepository(db).FindRoleIDsByRegistrationFlowID(context.Background(), 3)
		require.ErrorIs(t, err, assert.AnError)
	})
}
