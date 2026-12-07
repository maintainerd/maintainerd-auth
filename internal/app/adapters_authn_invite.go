package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/maintainerd/maintainerd-auth/internal/invite"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// ---------------------------------------------------------------------------
// authn.RegistrationFlowRoleRepository adapter — wraps idp.RegistrationFlowRepository
// ---------------------------------------------------------------------------

// authnRegistrationFlowRoleRepoAdapter maps idp's flow rows to authn's; the
// grant cap's reads are idp.RegistrationFlowService (FlowRoleIDs) and
// iam.RoleService (the role reads), embedded as they are (ADR-0005).
type authnRegistrationFlowRoleRepoAdapter struct {
	flowRepo idp.RegistrationFlowRepository
	flowRoleLister
	grantRoleReader
}

type flowRoleLister interface {
	FlowRoleIDs(ctx context.Context, registrationFlowID int64) ([]int64, error)
}

type grantRoleReader interface {
	ActiveNonSystemRoles(ctx context.Context, tenantID int64, roleIDs []int64) ([]shared.RoleRef, error)
	PermissionNamesByRoleID(ctx context.Context, roleID int64) ([]string, error)
}

func newAuthnRegistrationFlowRoleRepoAdapter(flowRepo idp.RegistrationFlowRepository, flowRoles flowRoleLister, roles grantRoleReader) authn.RegistrationFlowRoleRepository {
	return &authnRegistrationFlowRoleRepoAdapter{flowRepo: flowRepo, flowRoleLister: flowRoles, grantRoleReader: roles}
}

func (a *authnRegistrationFlowRoleRepoAdapter) FindByID(ctx context.Context, registrationFlowID int64) (*authn.RegistrationFlow, error) {
	flow, err := a.flowRepo.FindByID(ctx, registrationFlowID)
	if err != nil {
		return nil, err
	}
	return toAuthnRegistrationFlow(flow), nil
}

func (a *authnRegistrationFlowRoleRepoAdapter) FindByNameAndClientTenant(ctx context.Context, name string, clientID, tenantID int64) (*authn.RegistrationFlow, error) {
	flow, err := a.flowRepo.FindByNameAndClientTenant(ctx, name, clientID, tenantID)
	if err != nil {
		return nil, err
	}
	return toAuthnRegistrationFlow(flow), nil
}

func toAuthnRegistrationFlow(flow *idp.RegistrationFlow) *authn.RegistrationFlow {
	if flow == nil {
		return nil
	}
	return &authn.RegistrationFlow{
		RegistrationFlowID:   flow.RegistrationFlowID,
		TenantID:             flow.TenantID,
		ClientID:             flow.ClientID,
		Status:               flow.Status,
		VerificationRequired: flow.VerificationRequired,
		RequiredFields:       flow.RequiredFields,
		IsSystem:             flow.IsSystem,
	}
}

// ---------------------------------------------------------------------------
// authn.InviteRepository adapter
// ---------------------------------------------------------------------------

type authnInviteRepoAdapter struct {
	repo invite.InviteRepository
}

func newAuthnInviteRepoAdapter(repo invite.InviteRepository) authn.InviteRepository {
	return &authnInviteRepoAdapter{repo: repo}
}

func (a *authnInviteRepoAdapter) FindByToken(ctx context.Context, token string) (*authn.Invite, error) {
	r, err := a.repo.FindByToken(ctx, token)
	return toAuthnInvite(r), err
}

func (a *authnInviteRepoAdapter) FindByTokenForUpdate(ctx context.Context, token string) (*authn.Invite, error) {
	r, err := a.repo.FindByTokenForUpdate(ctx, token)
	return toAuthnInvite(r), err
}

func (a *authnInviteRepoAdapter) MarkAsUsed(ctx context.Context, inviteUUID uuid.UUID) error {
	return a.repo.MarkAsUsed(ctx, inviteUUID)
}
