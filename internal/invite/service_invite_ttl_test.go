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

	svc := newTestInviteService(t, InviteServiceDeps{TTL: 5 * time.Hour})
	assert.Equal(t, 5*time.Hour, svc.inviteTTL())

	svc = newTestInviteService(t, InviteServiceDeps{TTL: 0})
	assert.Equal(t, defaultInviteTTL, svc.inviteTTL(), "no configured TTL means the default")

	svc = newTestInviteService(t, InviteServiceDeps{TTL: -time.Hour})
	assert.Equal(t, defaultInviteTTL, svc.inviteTTL(), "a non-positive TTL means the default, as before")
}

func TestNewInviteService_RequiresAnAuditRecorder(t *testing.T) {
	_, err := NewInviteService(InviteServiceDeps{})
	assert.Error(t, err)
}
