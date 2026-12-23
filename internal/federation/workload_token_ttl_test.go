package federation

import (
	"context"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

type fixedLifetime int

func (f fixedLifetime) AccessTokenTTLSeconds(context.Context, int64, *int) int { return int(f) }

// IAM-018: a workload token never outlives the tenant's access-token policy,
// the hard cap, or the subject token it was exchanged for.
func TestWorkloadTokenTTL(t *testing.T) {
	now := time.Now()
	day := 86400
	longClient := &shared.WorkloadClientRef{AccessTokenTTL: &day}
	farExpiry := now.Add(24 * time.Hour)

	t.Run("tenant policy bounds a long client TTL", func(t *testing.T) {
		s := &workloadIdentityFederationService{lifetime: fixedLifetime(900)}
		if got := s.workloadTokenTTL(context.Background(), 1, longClient, farExpiry, now); got != 900 {
			t.Fatalf("ttl = %d, want 900", got)
		}
	})

	t.Run("hard cap applies when no policy is wired", func(t *testing.T) {
		s := &workloadIdentityFederationService{}
		if got := s.workloadTokenTTL(context.Background(), 1, longClient, farExpiry, now); got != maxWorkloadTokenTTLSeconds {
			t.Fatalf("ttl = %d, want %d", got, maxWorkloadTokenTTLSeconds)
		}
	})

	t.Run("subject token expiry bounds the result", func(t *testing.T) {
		s := &workloadIdentityFederationService{lifetime: fixedLifetime(900)}
		if got := s.workloadTokenTTL(context.Background(), 1, longClient, now.Add(120*time.Second), now); got > 120 {
			t.Fatalf("ttl = %d, want <= 120", got)
		}
	})

	t.Run("an already expired subject token yields no lifetime", func(t *testing.T) {
		s := &workloadIdentityFederationService{lifetime: fixedLifetime(900)}
		if got := s.workloadTokenTTL(context.Background(), 1, longClient, now.Add(-time.Second), now); got > 0 {
			t.Fatalf("ttl = %d, want <= 0", got)
		}
	})
}
