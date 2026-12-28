package invite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// IDP-053: an overdue invite reads "expired" before the clean-up gets to it.
func TestInviteResponseShowsAnOverdueInviteAsExpired(t *testing.T) {
	past, future := time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
	for name, c := range map[string]struct {
		invite Invite
		want   string
	}{
		"overdue":          {Invite{Status: shared.StatusPending, ExpiresAt: &past}, statusExpired},
		"still open":       {Invite{Status: shared.StatusPending, ExpiresAt: &future}, shared.StatusPending},
		"without an end":   {Invite{Status: shared.StatusPending}, shared.StatusPending},
		"accepted earlier": {Invite{Status: shared.StatusAccepted, ExpiresAt: &past}, shared.StatusAccepted},
	} {
		assert.Equal(t, c.want, toInviteResponseDTO(c.invite).Status, name)
	}
}
