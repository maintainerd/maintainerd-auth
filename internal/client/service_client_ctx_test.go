package client

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-012: a cancelled request must not begin its transaction. Without
// WithContext the transaction ran on context.Background() and the repositories
// (nil here) were reached.
func TestClientService_Update_HonoursCancelledContext(t *testing.T) {
	db, _ := newMockGormDB(t) // no expectations: nothing may reach the database
	svc := &clientService{db: db}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := svc.Update(ctx, uuid.New(), 1, "n", "n", "spa", "", nil, "active", nil, nil, nil, nil, nil, nil, nil, ClientActor{}, nil, nil)

	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}
