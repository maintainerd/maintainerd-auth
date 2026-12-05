package email

import (
	"os"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/outbound"
)

// TestMain opens 127.0.0.1 the way an operator lists an internal relay in
// OUTBOUND_ALLOWED_CIDRS: the mock SMTP servers listen there, and the SMTP
// dial goes through the outbound policy (D4).
func TestMain(m *testing.M) {
	if err := outbound.Configure("production", "127.0.0.1", ""); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
