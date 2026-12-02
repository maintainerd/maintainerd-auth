package authevent

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-018: public ids on high-insert tables are time-ordered UUIDv7, so the
// unique uuid index takes appends instead of random-page inserts.
func TestAuthEvent_BeforeCreate_UsesUUIDv7(t *testing.T) {
	a, b := &AuthEvent{}, &AuthEvent{}
	require.NoError(t, a.BeforeCreate(nil))
	require.NoError(t, b.BeforeCreate(nil))
	assert.Equal(t, uuid.Version(7), a.AuthEventUUID.Version())
	assert.Less(t, a.AuthEventUUID.String(), b.AuthEventUUID.String(), "v7 ids sort by creation time")
}
