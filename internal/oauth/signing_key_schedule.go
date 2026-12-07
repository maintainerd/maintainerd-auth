package oauth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// Scheduled signing-key rotation (PLT-039, SIGNING_KEY_ROTATION_DAYS). Once
// the signer has signed for the period, the replica holding
// signingKeyRotationLockKey stores the next key as an active row whose
// created_at is signingKeyPublishLead ahead. JWKS publishes every active row,
// so relying parties can fetch it at once; every replica's key sync makes it
// the signer once that time has passed. A superseded key stays published until
// retireNotBefore, then the next rotation retires it.

// signingKeyPublishLead is how long a scheduled key is published before it
// signs: relying parties may cache JWKS for an hour (Cache-Control
// max-age=3600), and replicas reload the key set every SigningKeySyncInterval.
const signingKeyPublishLead = time.Hour + SigningKeySyncInterval

// SigningKeyRotationCheckInterval is how often the scheduled-rotation worker
// looks at the key set.
const SigningKeyRotationCheckInterval = 10 * time.Minute

// signingKeyRotationLockKey keeps scheduled rotation on one replica.
const signingKeyRotationLockKey int64 = 0x6d61696e746b6579 // "maintkey"

// errNoKeyDatabase is why rotation is unavailable on a service built without
// a database handle.
var errNoKeyDatabase = errors.New("no database handle")

// SigningKeyScheduler is what the scheduled-rotation worker needs;
// KeyRotationService satisfies it.
type SigningKeyScheduler interface {
	RotateIfDue(ctx context.Context, period time.Duration) error
}

// StartSigningKeyRotation checks every interval whether the signer is period
// old and publishes its successor, until ctx is cancelled. A period of zero
// (SIGNING_KEY_ROTATION_DAYS unset) turns it off.
func StartSigningKeyRotation(ctx context.Context, keys SigningKeyScheduler, period, interval time.Duration) {
	if period <= 0 {
		return
	}
	if keys == nil {
		slog.ErrorContext(ctx, "signing key rotation: no key service; scheduled rotation is not running")
		return
	}
	slog.InfoContext(ctx, "signing key rotation: scheduled", "period", period.String(), "publish_lead", signingKeyPublishLead.String())
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := keys.RotateIfDue(ctx, period); err != nil {
				slog.ErrorContext(ctx, "signing key rotation failed", "error", err)
			}
		}
	}
}

// rotateIfDue publishes the signer's successor when the signer has signed for
// period at now, and returns its kid ("" when nothing was due).
func rotateIfDue(ctx context.Context, repo SigningKeyRepository, period time.Duration, now time.Time) (string, error) {
	rows, err := repo.FindActiveByTenantID(ctx, 0)
	if err != nil {
		return "", fmt.Errorf("signing key: query DB: %w", err)
	}
	// Newest first: a newest row still ahead of now is a successor already
	// published; otherwise the newest row is the signer.
	if len(rows) > 0 && (rows[0].CreatedAt.After(now) || now.Sub(rows[0].CreatedAt) < period) {
		return "", nil
	}
	signsFrom := now.Add(signingKeyPublishLead)
	kid, err := storeNewSigningKey(ctx, repo, signsFrom)
	if err != nil {
		return "", err
	}
	retireSuperseded(ctx, repo, rows, signsFrom, now)
	// This replica verifies with it at once; the others within a sync interval.
	if err := syncSigningKeys(ctx, repo); err != nil {
		return kid, fmt.Errorf("signing key: install published key: %w", err)
	}
	slog.InfoContext(ctx, "signing key rotation: next key published", "kid", kid, "signs_from", signsFrom)
	return kid, nil
}
