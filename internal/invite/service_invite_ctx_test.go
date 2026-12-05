package invite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-012: the service transaction is opened with the request context, so a
// cancelled request (client gone, router timeout) does no database work.
func TestInviteService_SendInvite_HonoursCancelledContext(t *testing.T) {
	db, _ := newMockGormDB(t) // no expectations: nothing may reach the database
	repo := &capturingInviteRepo{}
	svc := &inviteService{audit: noopAudit(t), 
		db:                   db,
		inviteRepo:           repo,
		clientRepo:           activeIdentityClientRepo{tenantID: 7},
		registrationFlowRepo: noopRegistrationFlowRepo{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := svc.SendInvite(ctx, 7, "ada@example.com", 2, nil, nil)

	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, repo.created, "no invite may be written for a cancelled request")
}
