package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/invite"
)

func toAuthnInvite(i *invite.Invite) *authn.Invite {
	if i == nil {
		return nil
	}
	return &authn.Invite{
		InviteID: i.InviteID, InviteUUID: i.InviteUUID, TenantID: i.TenantID,
		InvitedEmail: i.InvitedEmail, RegistrationFlowID: i.RegistrationFlowID, MemberRole: i.MemberRole,
		Status: i.Status, ExpiresAt: i.ExpiresAt,
		CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
	}
}

func mapAuthnInvites(items []invite.Invite) []authn.Invite {
	out := make([]authn.Invite, len(items))
	for i := range items {
		out[i] = *toAuthnInvite(&items[i])
	}
	return out
}

// tenantMemberInviter sends tenant-membership invites through the invite
// service (MTN-006); tenant cannot import invite.
type tenantMemberInviter struct{ svc invite.InviteService }

func (t tenantMemberInviter) SendMemberInvite(ctx context.Context, tenantID int64, email string, inviterUserID int64, role string) (uuid.UUID, error) {
	inv, err := t.svc.SendMemberInvite(ctx, tenantID, email, inviterUserID, role)
	if err != nil {
		return uuid.Nil, err
	}
	return inv.InviteUUID, nil
}
