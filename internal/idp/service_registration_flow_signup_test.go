package idp

import (
	"context"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The /authorize signup pre-check and the register endpoint refuse the same
// flows: unknown, system (invite-only) and inactive ones.
func TestRegistrationFlowService_SignupFlowID(t *testing.T) {
	cases := []struct {
		name   string
		flow   *RegistrationFlow
		err    error
		wantID int64
		wantOK bool
	}{
		{"active self-service flow", &RegistrationFlow{RegistrationFlowID: 9, Status: shared.StatusActive}, nil, 9, true},
		{"unknown flow", nil, nil, 0, false},
		{"system flow is invite-only", &RegistrationFlow{RegistrationFlowID: 9, Status: shared.StatusActive, IsSystem: true}, nil, 0, false},
		{"inactive flow", &RegistrationFlow{RegistrationFlowID: 9, Status: shared.StatusInactive}, nil, 0, false},
		{"read error", nil, assert.AnError, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newRFSvcMocks()
			var got []any
			m.flowRepo.findByNameAndClientTenantFn = func(name string, clientID, tenantID int64) (*RegistrationFlow, error) {
				got = []any{name, clientID, tenantID}
				return tc.flow, tc.err
			}
			id, ok, err := m.svc(nil).SignupFlowID(context.Background(), 10, 1, "Partners")
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantID, id)
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, []any{"Partners", int64(10), int64(1)}, got)
		})
	}
}
