package mfa

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TrustedDeviceValid reports whether a presented trusted-device token is valid
// for userID *in tenantID*. The plaintext token is never stored;
// user_trusted_devices holds a deterministic hash (device_token_hash) so lookup
// can be exact.
//
// The tenant predicate is load-bearing. Trust is granted per tenant (the row
// stores the tenant it was issued under and the trust period comes from that
// tenant's MFA policy), but the lookup used to filter on user/hash/expiry only.
// A user who ticked "trust this browser" in a lax tenant therefore skipped MFA
// in a strict `mode: enforced` tenant on the same account.
func (s *mfaService) TrustedDeviceValid(ctx context.Context, userID, tenantID int64, token string) (bool, error) {
	if s.db == nil || strings.TrimSpace(token) == "" {
		return false, nil
	}
	now := clock.Now(s.clock)
	hash := crypto.HashAuthorizationCode(strings.TrimSpace(token))
	var rec trustedDeviceRecord
	err := s.db.WithContext(ctx).
		Where("user_id = ? AND tenant_id = ? AND device_token_hash = ? AND deleted_at IS NULL AND trusted_until > ?",
			userID, tenantID, hash, now).
		First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, apperror.NewInternal("trusted device lookup failed", err)
	}
	_ = s.db.WithContext(ctx).
		Model(&trustedDeviceRecord{}).
		Where("user_trusted_device_id = ?", rec.UserTrustedDeviceID).
		Updates(map[string]any{"last_seen_at": now, "updated_at": now}).Error
	return true, nil
}

// IssueTrustedDevice records userID's current device as trusted for periodDays
// and returns the one-time plaintext secret for the client to store. A device is
// keyed by a (user, deviceID) fingerprint (falling back to the User-Agent when
// no per-browser deviceID is supplied): re-trusting the same device rotates the
// secret and extends the window on the existing row rather than piling up
// duplicates. The opaque secret — not the fingerprint — is the trust credential.
//
// The write is a single atomic upsert (INSERT ... ON CONFLICT) against the
// partial unique index, so concurrent logins from the same device can't race
// into a duplicate-key error or two rows.
func (s *mfaService) IssueTrustedDevice(ctx context.Context, userID, tenantID int64, deviceID string, periodDays int) (string, error) {
	if s.db == nil || periodDays <= 0 {
		return "", nil
	}
	raw, err := crypto.GenerateRandomString(32)
	if err != nil {
		return "", apperror.NewInternal("trusted device token generation failed", err)
	}

	now := clock.Now(s.clock)
	ip := middleware.ClientIPFromContext(ctx)
	fingerprint := deviceFingerprint(userID, deviceID, middleware.UserAgentFromContext(ctx))
	rec := &trustedDeviceRecord{
		UserTrustedDeviceUUID: uuid.New(),
		UserID:                userID,
		TenantID:              tenantID,
		DeviceFingerprint:     fingerprint,
		DeviceTokenHash:       crypto.HashAuthorizationCode(raw),
		UserAgent:             ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		IPAddress:             inetOrNil(ip),
		Location:              s.resolveLocation(ip),
		TrustedUntil:          now.Add(time.Duration(periodDays) * 24 * time.Hour),
		LastSeenAt:            &now,
	}

	// ON CONFLICT targets the partial unique index
	// uq_user_trusted_devices_user_fingerprint (WHERE deleted_at IS NULL), so the
	// TargetWhere predicate must match that index exactly. Trust is one row per
	// tenant: re-trusting in another tenant must not overwrite this tenant's row
	// (AUN-014), so tenant_id is part of the key and never updated.
	err = s.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:     []clause.Column{{Name: "user_id"}, {Name: "tenant_id"}, {Name: "device_fingerprint"}},
			TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "deleted_at IS NULL"}}},
			DoUpdates: clause.Assignments(map[string]any{
				"device_token_hash": rec.DeviceTokenHash,
				"user_agent":        rec.UserAgent,
				"ip_address":        rec.IPAddress,
				"location":          rec.Location,
				"trusted_until":     rec.TrustedUntil,
				"last_seen_at":      now,
				"updated_at":        now,
			}),
		}).
		Create(rec).Error
	if err != nil {
		return "", apperror.NewInternal("trusted device storage failed", err)
	}
	return raw, nil
}

// RevokeTrustedDeviceByToken soft-deletes the trusted-device row matching the
// presented opaque token, if any. Used when a browser explicitly forgets its
// trust (e.g. "sign out of this device"); safe to call with an unknown token.
func (s *mfaService) RevokeTrustedDeviceByToken(ctx context.Context, token string) error {
	if s.db == nil || strings.TrimSpace(token) == "" {
		return nil
	}
	hash := crypto.HashAuthorizationCode(strings.TrimSpace(token))
	err := s.db.WithContext(ctx).
		Where("device_token_hash = ? AND deleted_at IS NULL", hash).
		Delete(&trustedDeviceRecord{}).Error
	if err != nil {
		return apperror.NewInternal("trusted device revoke failed", err)
	}
	return nil
}

// RevokeAllTrustedDevices soft-deletes every trusted-device row for userID, so
// every browser is challenged for MFA again. Called when the credentials the
// trust was granted under are reset: MFA resets here, password reset in authn.
func (s *mfaService) RevokeAllTrustedDevices(ctx context.Context, userID int64) error {
	if s.db == nil {
		return nil
	}
	// Conn joins the caller's transaction (the password reset runs this inside
	// one); a handle of its own would need a second pool connection (OAU-041).
	if err := database.Conn(ctx, s.db).
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Delete(&trustedDeviceRecord{}).Error; err != nil {
		return apperror.NewInternal("trusted device revoke failed", err)
	}
	return nil
}

// resolveLocation returns a coarse "City, Country" label for ip via the injected
// GeoIP resolver, or nil when unavailable (no resolver, private IP, or unknown).
func (s *mfaService) resolveLocation(ip string) *string {
	if s.geo == nil {
		return nil
	}
	if loc, ok := s.geo.Lookup(ip); ok {
		return &loc
	}
	return nil
}

// deviceFingerprint derives a stable per-(user, device) key used to dedupe
// trusted-device rows. It is not a secret and must never be used on its own to
// grant trust — the opaque device_token_hash is the credential. It prefers the
// per-browser deviceID (distinct per browser) and falls back to the User-Agent
// only when no deviceID is available (e.g. non-cookie bearer clients).
func deviceFingerprint(userID int64, deviceID, userAgent string) string {
	seed := strings.TrimSpace(deviceID)
	if seed == "" {
		seed = strings.TrimSpace(userAgent)
	}
	return crypto.HashAuthorizationCode(fmt.Sprintf("%d|%s", userID, seed))
}

// inetOrNil returns a pointer to ip only when it parses as a valid IP address,
// so a malformed value never breaks the INET column insert. Empty/invalid → nil.
func inetOrNil(ip string) *string {
	ip = strings.TrimSpace(ip)
	if ip == "" || net.ParseIP(ip) == nil {
		return nil
	}
	return &ip
}
