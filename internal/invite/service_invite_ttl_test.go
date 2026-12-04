package invite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// ARC-020: the invitation lifetime is a constructor argument read once from
// config, not an environment read inside the service.
func TestInviteService_TTLIsInjected(t *testing.T) {
	t.Setenv("INVITE_TTL_HOURS", "1") // ignored: config owns the env

	svc := NewInviteService(nil, nil, nil, nil, nil, 5*time.Hour).(*inviteService)
	assert.Equal(t, 5*time.Hour, svc.inviteTTL())

	svc = NewInviteService(nil, nil, nil, nil, nil, 0).(*inviteService)
	assert.Equal(t, defaultInviteTTL, svc.inviteTTL(), "no configured TTL means the default")

	svc = NewInviteService(nil, nil, nil, nil, nil, -time.Hour).(*inviteService)
	assert.Equal(t, defaultInviteTTL, svc.inviteTTL(), "a non-positive TTL means the default, as before")
}
