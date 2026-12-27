package invite

import (
	"time"

	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// SendInviteRequestDTO represents the payload to invite a user.
type SendInviteRequestDTO struct {
	Email                string  `json:"email"`
	RegistrationFlowUUID *string `json:"registration_flow_id,omitempty"`
	CallbackURL          *string `json:"callback_url,omitempty"`
}

// InviteResponseDTO is the JSON representation of an invitation (admin list view).
type InviteResponseDTO struct {
	InviteID     string     `json:"invite_id"`
	InvitedEmail string     `json:"invited_email"`
	Status       string     `json:"status"`
	ExpiresAt    *time.Time `json:"expires_at"`
	UsedAt       *time.Time `json:"used_at"`
	CreatedAt    time.Time  `json:"created_at"`
	// Optional registration flow attached to the invite (nil = default registration).
	RegistrationFlowID   *string `json:"registration_flow_id,omitempty"`
	RegistrationFlowName string  `json:"registration_flow_name,omitempty"`
}

// shownStatus is the status people see. The clean-up marks an overdue invite as
// expired only later; until then it was listed as pending with a date in the past
// (IDP-053).
func shownStatus(i Invite, now time.Time) string {
	if i.Status == shared.StatusPending && i.ExpiresAt != nil && !i.ExpiresAt.After(now) {
		return statusExpired
	}
	return i.Status
}

func toInviteResponseDTO(i Invite) InviteResponseDTO {
	dto := InviteResponseDTO{
		InviteID:     i.InviteUUID.String(),
		InvitedEmail: i.InvitedEmail,
		Status:       shownStatus(i, time.Now()),
		ExpiresAt:    i.ExpiresAt,
		UsedAt:       i.UsedAt,
		CreatedAt:    i.CreatedAt,
	}
	if i.RegistrationFlow != nil {
		uuidStr := i.RegistrationFlow.RegistrationFlowUUID.String()
		dto.RegistrationFlowID = &uuidStr
		dto.RegistrationFlowName = i.RegistrationFlow.Name
	}
	return dto
}

type InviteContextResponseDTO struct {
	InviteToken string     `json:"invite_token"`
	Email       string     `json:"email"`
	CallbackURL *string    `json:"callback_url,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	Status      string     `json:"status"`
}

// toInviteContextResponseDTO echoes back the RAW token the caller supplied on the
// query string rather than anything read from the record: invites.invite_token
// now holds a digest, and returning that would hand the identity app a value that
// can never be redeemed.
func toInviteContextResponseDTO(i Invite, rawToken string) InviteContextResponseDTO {
	return InviteContextResponseDTO{
		InviteToken: rawToken,
		Email:       i.InvitedEmail,
		CallbackURL: i.CallbackURL,
		ExpiresAt:   i.ExpiresAt,
		Status:      i.Status,
	}
}

// inviteAuditSnapshot is the invite.send audit "after" snapshot (D11). Its keys
// are the ones the audit log has always recorded for an invite; the token digest
// has no field, so it cannot reach the log.
type inviteAuditSnapshot struct {
	InviteID           int64      `json:"InviteID"`
	InviteUUID         uuid.UUID  `json:"InviteUUID"`
	TenantID           int64      `json:"TenantID"`
	ClientID           int64      `json:"ClientID"`
	RegistrationFlowID *int64     `json:"RegistrationFlowID"`
	InvitedByUserID    *int64     `json:"InvitedByUserID"`
	InvitedEmail       string     `json:"InvitedEmail"`
	MemberRole         *string    `json:"MemberRole"`
	CallbackURL        *string    `json:"CallbackURL"`
	Status             string     `json:"Status"`
	ExpiresAt          *time.Time `json:"ExpiresAt"`
	UsedAt             *time.Time `json:"UsedAt"`
	CreatedBy          *int64     `json:"CreatedBy"`
	UpdatedBy          *int64     `json:"UpdatedBy"`
	CreatedAt          time.Time  `json:"CreatedAt"`
	UpdatedAt          time.Time  `json:"UpdatedAt"`
	DeletedAt          *time.Time `json:"DeletedAt"`
}

func newInviteAuditSnapshot(i *Invite) inviteAuditSnapshot {
	snap := inviteAuditSnapshot{
		InviteID: i.InviteID, InviteUUID: i.InviteUUID, TenantID: i.TenantID, ClientID: i.ClientID,
		RegistrationFlowID: i.RegistrationFlowID, InvitedByUserID: i.InvitedByUserID,
		InvitedEmail: i.InvitedEmail, MemberRole: i.MemberRole, CallbackURL: i.CallbackURL,
		Status: i.Status, ExpiresAt: i.ExpiresAt, UsedAt: i.UsedAt,
		CreatedBy: i.CreatedBy, UpdatedBy: i.UpdatedBy, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
	}
	if i.DeletedAt.Valid {
		snap.DeletedAt = &i.DeletedAt.Time
	}
	return snap
}
