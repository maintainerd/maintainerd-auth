package invite

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// hashInviteToken derives the value stored in invites.invite_token from the raw
// token that only ever exists in the invitee's email link.
//
// SHA-256 rather than bcrypt: the token is 32 bytes of CSPRNG output, so there
// is nothing to brute-force and no need for a slow KDF, and the digest has to be
// deterministic to remain a unique-indexed equality lookup. This mirrors how
// every other bearer token in the system (authorization codes, refresh tokens,
// OTPs, trusted-device tokens) is persisted.
//
// The input is trimmed because the raw token travels through a URL query
// parameter and the registration validator sanitises it before handing it over;
// hashing an untrimmed copy would silently miss the row.
func hashInviteToken(rawToken string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawToken)))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

var ErrInviteAlreadyUsed = errors.New("invite has already been used")

// ErrInviteNotPending is returned when a state-changing write finds the invite
// in a settled state (accepted, revoked, or expired) rather than pending.
var ErrInviteNotPending = errors.New("invite is not pending")

// ErrInviteNotResendable is returned when a resend targets an invite that has
// already been settled by the invitee or an admin.
var ErrInviteNotResendable = errors.New("invite is not resendable")

// statusExpired is the Invite.Status value written when a sweeper ages out a
// pending invite. shared has no constant for it because only invites use it.
const statusExpired = "expired"

// resendableStatuses are the Invite.Status values a resend may act on. An invite
// that is pending — including one whose expires_at has passed, which is the
// whole point of resending — and one already marked expired may be re-issued;
// accepted and revoked are terminal. Resurrecting either would mint a live
// token for an invite the invitee already consumed or an admin withdrew.
var resendableStatuses = []string{shared.StatusPending, statusExpired}

type InviteRepository interface {
	BaseRepositoryMethods[Invite]
	FindAll(ctx context.Context, preloads ...string) ([]Invite, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Invite, error)
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]Invite, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*Invite, error)
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*Invite, error)
	UpdateByID(ctx context.Context, id any, updatedData any) (*Invite, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	DeleteByID(ctx context.Context, id any) error
	Paginate(ctx context.Context, conditions map[string]any, page int, limit int, preloads ...string) (*PaginationResult[Invite], error)
	FindByUUIDAndTenantID(ctx context.Context, inviteUUID uuid.UUID, tenantID int64, preloads ...string) (*Invite, error)
	// FindByToken and FindByTokenForUpdate take the RAW token from the invite
	// link and hash it internally — the repository is the single boundary where a
	// raw invite token is converted to its stored digest, so no caller ever has to
	// know the storage form.
	FindByToken(ctx context.Context, token string) (*Invite, error)
	FindByTokenForUpdate(ctx context.Context, token string) (*Invite, error)
	FindAllByClientID(ctx context.Context, clientID int64) ([]Invite, error)
	FindAllByTenantID(ctx context.Context, tenantID int64) ([]Invite, error)
	MarkAsUsed(ctx context.Context, inviteUUID uuid.UUID) error
	RevokeByUUID(ctx context.Context, inviteUUID uuid.UUID) error
	ResetForResend(ctx context.Context, inviteUUID uuid.UUID, newToken string, newExpiry time.Time) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
	// CountPendingByRegistrationFlowID counts tenantID's live pending invites
	// that redeem through the flow.
	CountPendingByRegistrationFlowID(ctx context.Context, tenantID, registrationFlowID int64) (int64, error)
	// FindPendingByEmail returns, under a lock, tenantID's live pending invite for the address
	// (compared case-insensitively), or nil. An invite past its expiry is not live.
	FindPendingByEmail(ctx context.Context, tenantID int64, email string) (*Invite, error)
}

type inviteRepository struct {
	*BaseRepository[Invite]
}

func NewInviteRepository(db *gorm.DB) InviteRepository {
	return &inviteRepository{
		BaseRepository: database.NewBaseRepository[Invite](db, "invite_uuid", "invite_id"),
	}
}

func (r *inviteRepository) FindByUUIDAndTenantID(ctx context.Context, inviteUUID uuid.UUID, tenantID int64, preloads ...string) (*Invite, error) {
	var invite Invite
	query := r.Conn(ctx).Where("invite_uuid = ?", inviteUUID).Scopes(database.TenantScope(tenantID))

	for _, preload := range preloads {
		query = query.Preload(preload)
	}

	err := query.First(&invite).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &invite, nil
}

func (r *inviteRepository) FindByToken(ctx context.Context, token string) (*Invite, error) {
	// An empty token must never reach the query: it would hash to a fixed digest
	// and turn a caller that simply forgot the parameter into a lookup that could
	// match a row. Fail closed as "not found".
	if strings.TrimSpace(token) == "" {
		return nil, nil
	}
	var invite Invite
	err := r.Conn(ctx).
		Where("invite_token = ?", hashInviteToken(token)).
		First(&invite).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &invite, nil
}

func (r *inviteRepository) FindByTokenForUpdate(ctx context.Context, token string) (*Invite, error) {
	// Same fail-closed guard as FindByToken: registration consumes the invite
	// through this path, so a blank token must not be able to select a row.
	if strings.TrimSpace(token) == "" {
		return nil, nil
	}
	var invite Invite
	err := r.Conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("invite_token = ?", hashInviteToken(token)).
		First(&invite).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &invite, nil
}

func (r *inviteRepository) FindAllByClientID(ctx context.Context, clientID int64) ([]Invite, error) {
	var invites []Invite
	err := r.Conn(ctx).
		Where("client_id = ?", clientID).
		Find(&invites).Error
	return invites, err
}

func (r *inviteRepository) FindAllByTenantID(ctx context.Context, tenantID int64) ([]Invite, error) {
	var invites []Invite
	err := r.Conn(ctx).
		Scopes(database.TenantScope(tenantID)).
		Preload("RegistrationFlow").
		Find(&invites).Error
	return invites, err
}

func (r *inviteRepository) MarkAsUsed(ctx context.Context, inviteUUID uuid.UUID) error {
	result := r.Conn(ctx).Model(&Invite{}).
		Where("invite_uuid = ? AND status = ?", inviteUUID, shared.StatusPending).
		Updates(map[string]any{
			"status":  shared.StatusAccepted,
			"used_at": gorm.Expr("now()"),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrInviteAlreadyUsed
	}
	return nil
}

// RevokeByUUID revokes an invite that is still pending. The status predicate is
// in the WHERE clause, not just in the caller: without it an already-accepted
// invite flipped to 'revoked' while keeping its used_at timestamp, leaving an
// audit trail that claimed the invite was both used and never honoured.
func (r *inviteRepository) RevokeByUUID(ctx context.Context, inviteUUID uuid.UUID) error {
	result := r.Conn(ctx).Model(&Invite{}).
		Where("invite_uuid = ? AND status = ?", inviteUUID, shared.StatusPending).
		Update("status", shared.StatusRevoked)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrInviteNotPending
	}
	return nil
}

// ResetForResend issues a fresh token and expiry for an invite that has not been
// settled. newToken is the RAW token that goes into the email; only its digest is
// written, matching the lookup path.
//
// The status predicate makes the check atomic with the write: a bare
// invite_uuid filter resurrected revoked and accepted invites — minting a new
// emailed token for an invite an admin had already withdrawn, and clearing the
// used_at that recorded the acceptance.
func (r *inviteRepository) ResetForResend(ctx context.Context, inviteUUID uuid.UUID, newToken string, newExpiry time.Time) error {
	result := r.Conn(ctx).Model(&Invite{}).
		Where("invite_uuid = ? AND status IN ?", inviteUUID, resendableStatuses).
		Updates(map[string]any{
			"invite_token": hashInviteToken(newToken),
			"status":       shared.StatusPending,
			"expires_at":   newExpiry,
			"used_at":      nil,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrInviteNotResendable
	}
	return nil
}

// ExpiredInviteRetention is how long past its expiry the cleanup runner keeps
// an invite before deleting it.
const ExpiredInviteRetention = 30 * 24 * time.Hour

func (r *inviteRepository) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	return database.DeleteInBatches(r.Conn(ctx), &Invite{}, "invite_id", database.CleanupBatchSize,
		"status = 'expired' OR expires_at < ?", before)
}

func (r *inviteRepository) CountPendingByRegistrationFlowID(ctx context.Context, tenantID, registrationFlowID int64) (int64, error) {
	var count int64
	err := r.Conn(ctx).Model(&Invite{}).
		Where("registration_flow_id = ? AND status = ?", registrationFlowID, shared.StatusPending).
		Scopes(database.TenantScope(tenantID)).
		Count(&count).Error
	return count, err
}

func (r *inviteRepository) FindPendingByEmail(ctx context.Context, tenantID int64, email string) (*Invite, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, nil
	}
	// Invitations of one address wait here for each other until the transaction
	// ends: two at once each found none pending and both were sent (IDP-050). No
	// unique index can hold the rule, because it depends on the clock.
	if err := r.Conn(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, ?))",
		"invite:"+strings.ToLower(email), tenantID).Error; err != nil {
		return nil, err
	}
	var invite Invite
	err := r.Conn(ctx).
		Where("lower(invited_email) = lower(?) AND status = ? AND (expires_at IS NULL OR expires_at > ?)",
			email, shared.StatusPending, time.Now()).
		Scopes(database.TenantScope(tenantID)).
		First(&invite).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &invite, nil
}
