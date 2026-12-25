package invite

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

// isResendable reports whether an invite in this state may be re-issued. It
// mirrors the predicate ResetForResend applies in SQL so the caller gets a
// specific error instead of a bare "0 rows affected".
func isResendable(status string) bool {
	for _, s := range resendableStatuses {
		if status == s {
			return true
		}
	}
	return false
}

const defaultInviteTTL = 72 * time.Hour

// inviteTTL is the configured invitation lifetime, or the default when none
// (or a non-positive one) was configured.
func (s *inviteService) inviteTTL() time.Duration {
	if s.ttl > 0 {
		return s.ttl
	}
	return defaultInviteTTL
}

type InviteService interface {
	SendInvite(ctx context.Context, tenantID int64, email string, userID int64, registrationFlowUUID *string, callbackURL *string) (*Invite, error)
	// SendMemberInvite invites email to become a member of tenantID with role
	// (MTN-006). The invitee registers a tenant-local account; who may invite
	// is the tenant member service's rule.
	SendMemberInvite(ctx context.Context, tenantID int64, email string, inviterUserID int64, role string) (*Invite, error)
	ResendInvite(ctx context.Context, inviteUUID uuid.UUID, tenantID int64) (*Invite, error)
	ListInvites(ctx context.Context, tenantID int64) ([]Invite, error)
	RevokeInvite(ctx context.Context, inviteUUID uuid.UUID, tenantID int64) error
	GetByUUID(ctx context.Context, inviteUUID uuid.UUID, tenantID int64) (*Invite, error)
	GetByToken(ctx context.Context, inviteToken string) (*Invite, error)
}

type inviteService struct {
	db                *gorm.DB
	inviteRepo        InviteRepository
	clients           ClientReader
	emailTemplateRepo branding.EmailTemplateRepository
	registrationFlows RegistrationFlowReader
	roles             RoleHolder
	users             UserEmailReader
	tenants           TenantSlugReader
	ttl               time.Duration
	audit             *auditlog.Recorder
	mailer            *email.Mailer
}

// InviteServiceDeps are the invite service's collaborators. TTL is the
// invitation lifetime (INVITE_TTL_HOURS, read once by config); zero or less
// means 72 h. Audit is required.
type InviteServiceDeps struct {
	DB                *gorm.DB
	InviteRepo        InviteRepository
	Clients           ClientReader
	EmailTemplateRepo branding.EmailTemplateRepository
	RegistrationFlows RegistrationFlowReader
	Roles             RoleHolder
	Users             UserEmailReader
	Tenants           TenantSlugReader
	TTL               time.Duration
	Audit             *auditlog.Recorder
	Mailer            *email.Mailer
}

// NewInviteService builds the invite service.
func NewInviteService(d InviteServiceDeps) (InviteService, error) {
	if d.Audit == nil {
		return nil, errors.New("invite: invite service needs an audit recorder")
	}
	if d.Users == nil {
		return nil, errors.New("invite: invite service needs a user email reader")
	}
	return &inviteService{
		db:                d.DB,
		inviteRepo:        d.InviteRepo,
		clients:           d.Clients,
		emailTemplateRepo: d.EmailTemplateRepo,
		registrationFlows: d.RegistrationFlows,
		roles:             d.Roles,
		users:             d.Users,
		tenants:           d.Tenants,
		ttl:               d.TTL,
		audit:             d.Audit,
		mailer:            d.Mailer,
	}, nil
}

// recordInvite writes the audit row of a successful admin invite action.
func (s *inviteService) recordInvite(ctx context.Context, tenantID int64, action string, inviteUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "invite",
		ResourceID: inviteUUID.String(), ResourceUUID: &inviteUUID, Change: change,
	})
}

func (s *inviteService) SendInvite(
	ctx context.Context,
	tenantID int64,
	email string,
	userID int64,
	registrationFlowUUID *string,
	callbackURL *string,
) (*Invite, error) {
	inv, err := s.send(ctx, tenantID, email, userID, registrationFlowUUID, callbackURL, nil)
	if err != nil {
		return nil, err
	}
	// After the send, not in the transaction: a failed email removes the invite.
	s.recordInvite(ctx, tenantID, "invite.send", inv.InviteUUID, auditlog.Change{After: newInviteAuditSnapshot(inv)})
	return inv, nil
}

func (s *inviteService) SendMemberInvite(ctx context.Context, tenantID int64, email string, inviterUserID int64, role string) (*Invite, error) {
	return s.send(ctx, tenantID, email, inviterUserID, nil, nil, &role)
}

func (s *inviteService) send(
	ctx context.Context,
	tenantID int64,
	email string,
	userID int64,
	registrationFlowUUID *string,
	callbackURL *string,
	memberRole *string,
) (*Invite, error) {
	ctx, span := tracer.Start(ctx, "invite.send")
	defer span.End()

	// An invite is an email (TEN-030). A human inviter (console, REST) gets a 4xx
	// naming the fix before anything is created. The control plane's service
	// principal (userID 0, core's InviteTenantOwner, ECO-038) provisions a
	// tenant before any email config exists, and its contract is unchanged: it
	// is not refused up front; a send that then fails still removes the invite.
	if userID != 0 {
		if err := s.requireEmailDelivery(ctx, tenantID); err != nil {
			span.RecordError(err)
			return nil, err
		}
	}

	var invite *Invite
	var clientIdentifier string
	// 0 is a service principal (ECO-038): there is no user to name.
	var invitedBy *int64
	if userID != 0 {
		invitedBy = &userID
	}
	// The raw token never reaches the database — it is held here only to build the
	// signed link that goes into the invite email.
	var inviteToken string

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Resolve the *initiating* tenant's system identity client. The invite
		// email links to the identity app, and the tenant subdomain the link
		// points to is derived from this tenant below — so a regular tenant's
		// invite correctly lands on {tenant}.identity..., and the system tenant on
		// the bare host.
		identityClient, err := s.clients.SystemIdentityClient(txCtx, tenantID)
		if err != nil {
			return err
		}
		if identityClient == nil ||
			identityClient.Status != shared.StatusActive ||
			identityClient.Identifier == "" ||
			identityClient.TenantID != tenantID {
			return apperror.NewValidation("no active system identity client for this tenant")
		}
		clientIdentifier = identityClient.Identifier

		inviteToken, err = crypto.GenerateIdentifier(32)
		if err != nil {
			return err
		}
		expiresAt := ptr.TimePtr(time.Now().Add(s.inviteTTL()))

		// Only the digest is persisted; inviteToken (the raw value) stays in memory
		// just long enough to build the emailed link below.
		invite = &Invite{
			TenantID:        tenantID,
			ClientID:        identityClient.ClientID,
			InvitedEmail:    email,
			MemberRole:      memberRole,
			InvitedByUserID: invitedBy,
			InviteTokenHash: hashInviteToken(inviteToken),
			Status:          shared.StatusPending,
			ExpiresAt:       expiresAt,
		}

		if registrationFlowUUID != nil && *registrationFlowUUID != "" {
			registrationFlowUUIDParsed, err := uuid.Parse(*registrationFlowUUID)
			if err != nil {
				return apperror.NewValidation("invalid registration flow UUID")
			}
			registrationFlow, err := s.registrationFlows.InviteFlow(txCtx, registrationFlowUUIDParsed, tenantID)
			if err != nil || registrationFlow == nil {
				return apperror.NewNotFoundWithReason("registration flow not found")
			}
			if registrationFlow.Status != shared.StatusActive {
				return apperror.NewValidation("registration flow is inactive")
			}
			invite.RegistrationFlowID = &registrationFlow.RegistrationFlowID

			// Use the flow's client for callback/branding resolution. A deleted
			// client is a miss (DAT-004).
			flowClient, err := s.clients.ClientRef(txCtx, registrationFlow.ClientID)
			if err != nil || flowClient == nil || flowClient.TenantID != invite.TenantID {
				return apperror.NewNotFound("registration flow client")
			}
			invite.ClientID = flowClient.ClientID
			if flowClient.Identifier != "" {
				clientIdentifier = flowClient.Identifier
			}
		}

		if invite.RegistrationFlowID != nil {
			registrationFlowID := *invite.RegistrationFlowID
			flowRoleIDs, err := s.registrationFlows.FlowRoleIDs(txCtx, registrationFlowID)
			if err != nil {
				return err
			}
			for _, roleID := range flowRoleIDs {
				held, err := s.roles.HoldsRole(txCtx, userID, roleID)
				if err != nil {
					return err
				}
				if !held {
					return apperror.NewValidation("you cannot grant roles you do not possess")
				}
			}
		}

		if callbackURL != nil && *callbackURL != "" {
			mismatch, err := s.clients.MatchRedirectURI(txCtx, invite.TenantID, invite.ClientID, *callbackURL)
			if err != nil {
				return err
			}
			if mismatch != nil {
				return apperror.NewValidation("invalid callback URL: " + mismatch.Error())
			}
			invite.CallbackURL = callbackURL
		}

		// An address that already has an account cannot register again (IDP-040),
		// and one that already has a live pending invitation is not invited a
		// second time, in any letter case (IDP-039): resend refreshes the link.
		taken, err := s.users.EmailTaken(txCtx, tenantID, email)
		if err != nil {
			return err
		}
		if taken {
			return apperror.NewConflict("a user with this email already exists")
		}
		pending, err := s.inviteRepo.FindPendingByEmail(txCtx, tenantID, email)
		if err != nil {
			return err
		}
		if pending != nil {
			return apperror.NewConflict("this email already has a pending invitation; resend it instead")
		}

		if _, err := s.inviteRepo.Create(txCtx, invite); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "transaction failed")
		return nil, err
	}

	// Generate signed invite URL (API domain) — all invites go to the identity app.
	// The tenant is identified by the identity subdomain (below), never a query
	// param. The link always carries client_id (the identity app is the public
	// surface, which requires client_id), plus email, the invite token, the
	// callback URL (when set), and the signed-URL fields (expires + signature).
	params := map[string]string{
		"invite_token": inviteToken,
		"email":        invite.InvitedEmail,
		"client_id":    clientIdentifier,
	}
	if invite.CallbackURL != nil && *invite.CallbackURL != "" {
		params["callback_url"] = *invite.CallbackURL
	}
	// Resolve the invite tenant — its name is the DNS slug for the per-tenant
	// identity subdomain the invite email links to.
	tenantName, tenantIsSystem, err := s.inviteTenant(ctx, invite.TenantID)
	if err != nil {
		return nil, err
	}
	apiBaseURL := config.AppPrivateHostname + "/register/invite"
	signedAPIURL, err := signedurl.GenerateSignedURL(signedurl.PurposeInvite, apiBaseURL, params, s.inviteTTL())
	if err != nil {
		return nil, apperror.NewInternal("failed to generate signed invite URL", err)
	}

	frontendBaseURL := shared.FrontendURL(shared.FrontendSurfaceIdentity, tenantName, tenantIsSystem, "/register/invite")
	inviteURL, err := signedurl.ConvertToFrontendURL(signedAPIURL, frontendBaseURL)
	if err != nil {
		return nil, apperror.NewInternal("failed to convert invite URL", err)
	}

	// Send invite email (scoped to the invite's tenant — from the request context)
	if err := s.sendInviteEmail(ctx, tenantID, email, inviteURL); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to send invite email")
		// The invitee was never told: do not leave the invite pending (TEN-030).
		if delErr := s.inviteRepo.DeleteByUUID(context.WithoutCancel(ctx), invite.InviteUUID); delErr != nil {
			slog.WarnContext(ctx, "could not remove an invite whose email failed to send", "invite_id", invite.InviteUUID, "error", delErr)
		}
		return nil, apperror.NewInternal("failed to send invite email", err)
	}

	span.SetStatus(codes.Ok, "")
	return invite, nil
}

func (s *inviteService) ResendInvite(
	ctx context.Context,
	inviteUUID uuid.UUID,
	tenantID int64,
) (*Invite, error) {
	ctx, span := tracer.Start(ctx, "invite.resend")
	defer span.End()

	existing, err := s.inviteRepo.FindByUUIDAndTenantID(ctx, inviteUUID, tenantID)
	if err != nil || existing == nil {
		return nil, apperror.NewNotFoundWithReason("invite not found")
	}

	// Only an unsettled invite may be resent. Resending an accepted invite wiped
	// its used_at (destroying the acceptance record) and handed the invitee a
	// live token again; resending a revoked one silently undid the revocation.
	// A pending invite past its expiry is still resendable — that is the reason
	// resend exists.
	if !isResendable(existing.Status) {
		span.SetStatus(codes.Error, "invite is not resendable")
		return nil, apperror.NewConflict("invite is " + existing.Status + " and cannot be resent")
	}

	inviteToken, err := crypto.GenerateIdentifier(32)
	if err != nil {
		return nil, err
	}
	expiresAt := ptr.TimePtr(time.Now().Add(s.inviteTTL()))

	if err := s.replaceToken(ctx, inviteUUID, tenantID, inviteToken, *expiresAt); err != nil {
		return nil, err
	}

	params := map[string]string{
		"invite_token": inviteToken,
		"email":        existing.InvitedEmail,
	}

	// Mirror SendInvite: the link always carries client_id (tenant comes from the
	// subdomain, never a query param) plus the callback when set. Use the invite's
	// flow client when it has a registration flow, otherwise the initiating
	// tenant's system identity client.
	var clientIdentifier string
	if existing.RegistrationFlowID != nil {
		c, err := s.clients.ClientRef(ctx, existing.ClientID)
		if err != nil || c == nil || c.Identifier == "" {
			return nil, apperror.NewInternal("failed to resolve invite client", err)
		}
		clientIdentifier = c.Identifier
	} else {
		c, err := s.clients.SystemIdentityClient(ctx, existing.TenantID)
		if err != nil {
			return nil, err
		}
		if c == nil || c.Identifier == "" {
			return nil, apperror.NewValidation("no active system identity client for this tenant")
		}
		clientIdentifier = c.Identifier
	}
	params["client_id"] = clientIdentifier
	if existing.CallbackURL != nil && *existing.CallbackURL != "" {
		params["callback_url"] = *existing.CallbackURL
	}

	tenantName, tenantIsSystem, err := s.inviteTenant(ctx, existing.TenantID)
	if err != nil {
		return nil, err
	}
	frontendBaseURL := shared.FrontendURL(shared.FrontendSurfaceIdentity, tenantName, tenantIsSystem, "/register/invite")
	apiBaseURL := config.AppPrivateHostname + "/register/invite"
	signedAPIURL, err := signedurl.GenerateSignedURL(signedurl.PurposeInvite, apiBaseURL, params, s.inviteTTL())
	if err != nil {
		return nil, apperror.NewInternal("failed to generate signed invite URL", err)
	}
	inviteURL, err := signedurl.ConvertToFrontendURL(signedAPIURL, frontendBaseURL)
	if err != nil {
		return nil, apperror.NewInternal("failed to convert invite URL", err)
	}

	if err := s.sendInviteEmail(ctx, existing.TenantID, existing.InvitedEmail, inviteURL); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to send invite email", err)
	}

	span.SetStatus(codes.Ok, "")
	existing.InviteTokenHash = hashInviteToken(inviteToken)
	existing.ExpiresAt = expiresAt
	existing.Status = shared.StatusPending
	return existing, nil
}

// replaceToken gives an unsettled invite a new token and expiry. That ends the
// old link whether or not the email then goes out, so the audit row commits
// with it. The repository re-checks the status in its WHERE clause, so an
// acceptance since the caller's read wins rather than being overwritten.
func (s *inviteService) replaceToken(ctx context.Context, inviteUUID uuid.UUID, tenantID int64, token string, expiresAt time.Time) error {
	err := database.RunInTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.inviteRepo.ResetForResend(ctx, inviteUUID, token, expiresAt); err != nil {
			return err
		}
		s.recordInvite(ctx, tenantID, "invite.resend", inviteUUID, auditlog.Change{After: map[string]any{"invite_id": inviteUUID.String()}})
		return nil
	})
	if errors.Is(err, ErrInviteNotResendable) {
		return apperror.NewConflict("invite was settled before it could be resent")
	}
	return err
}

// requireEmailDelivery refuses an invite when no email delivery is set up.
// Without it the send fails after the invite row is committed, leaving a
// pending invite nobody was told about and a bare 500: the answer names what to
// fix, before anything is created (TEN-030).
func (s *inviteService) requireEmailDelivery(ctx context.Context, tenantID int64) error {
	err := email.CheckConfigured(ctx, s.mailer, tenantID)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, email.ErrNotConfigured):
		return apperror.NewValidation("email delivery is not set up for this tenant, so the invitation cannot be sent: configure an email provider in the tenant's email settings, then invite again")
	default:
		return apperror.NewInternal("failed to check email delivery", err)
	}
}

func (s *inviteService) sendInviteEmail(ctx context.Context, tenantID int64, to, inviteURL string) error {
	var templateEntity *branding.EmailTemplate
	var err error
	templateEntity, err = s.emailTemplateRepo.FindByNameAndTenantID(ctx, "user:invite", tenantID)
	if err != nil || templateEntity == nil {
		templateEntity, err = s.emailTemplateRepo.FindByName(ctx, "user:invite")
	}
	if err != nil {
		return apperror.NewInternal("failed to fetch invite email template", err)
	}

	data := struct {
		InviteURL string
		LogoURL   string
	}{
		InviteURL: inviteURL,
	}

	tmpl, err := template.New("invite_html").Parse(templateEntity.BodyHTML)
	if err != nil {
		return apperror.NewInternal("failed to parse HTML invite template", err)
	}
	var bodyHTML bytes.Buffer
	if err := tmpl.Execute(&bodyHTML, data); err != nil {
		return apperror.NewInternal("failed to execute HTML invite template", err)
	}

	var bodyPlainStr string
	if templateEntity.BodyPlain != nil {
		tmplPlain, err := template.New("invite_plain").Parse(*templateEntity.BodyPlain)
		if err != nil {
			return apperror.NewInternal("failed to parse plain invite template", err)
		}
		var bodyPlain bytes.Buffer
		if err := tmplPlain.Execute(&bodyPlain, data); err != nil {
			return apperror.NewInternal("failed to execute plain invite template", err)
		}
		bodyPlainStr = bodyPlain.String()
	}

	return email.SendEmail(ctx, s.mailer, email.SendEmailParams{
		TenantID:  tenantID,
		To:        to,
		Subject:   templateEntity.Subject,
		BodyHTML:  bodyHTML.String(),
		BodyPlain: bodyPlainStr,
	})
}

// ListInvites returns all invitations for a tenant (admin view).
func (s *inviteService) ListInvites(ctx context.Context, tenantID int64) ([]Invite, error) {
	ctx, span := tracer.Start(ctx, "invite.list")
	defer span.End()
	return s.inviteRepo.FindAllByTenantID(ctx, tenantID)
}

func (s *inviteService) GetByUUID(ctx context.Context, inviteUUID uuid.UUID, tenantID int64) (*Invite, error) {
	// Preload the flow like the list does, so both routes answer the same DTO (IDP-041).
	invite, err := s.inviteRepo.FindByUUIDAndTenantID(ctx, inviteUUID, tenantID, "RegistrationFlow")
	if err != nil {
		return nil, err
	}
	if invite == nil {
		return nil, apperror.NewNotFound("invite")
	}
	return invite, nil
}

// RevokeInvite marks a pending invitation as revoked. Scoped to the tenant so an
// admin can only revoke invites belonging to their own tenant.
func (s *inviteService) RevokeInvite(ctx context.Context, inviteUUID uuid.UUID, tenantID int64) error {
	return database.RunInTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.revokeInvite(ctx, inviteUUID, tenantID); err != nil {
			return err
		}
		s.recordInvite(ctx, tenantID, "invite.revoke", inviteUUID, auditlog.Change{Before: map[string]any{"id": inviteUUID.String()}})
		return nil
	})
}

func (s *inviteService) revokeInvite(ctx context.Context, inviteUUID uuid.UUID, tenantID int64) error {
	ctx, span := tracer.Start(ctx, "invite.revoke")
	defer span.End()

	existing, err := s.inviteRepo.FindByUUIDAndTenantID(ctx, inviteUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		return err
	}
	if existing == nil {
		return apperror.NewNotFoundWithReason("invite not found")
	}
	// Only a pending invite can be revoked. Revoking an accepted one flipped the
	// status while leaving used_at set, so the audit trail claimed the invite was
	// simultaneously consumed and withdrawn — and revoking again after a revoke
	// is a no-op the caller should hear about.
	if existing.Status != shared.StatusPending {
		span.SetStatus(codes.Error, "invite is not pending")
		return apperror.NewConflict("invite is " + existing.Status + " and cannot be revoked")
	}
	if err := s.inviteRepo.RevokeByUUID(ctx, inviteUUID); err != nil {
		// Lost a race with an acceptance or another revoke between the read and
		// the write; the repository's status predicate refused the update.
		if errors.Is(err, ErrInviteNotPending) {
			span.SetStatus(codes.Error, "invite is not pending")
			return apperror.NewConflict("invite was settled before it could be revoked")
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, "revoke invite failed")
		return apperror.NewInternal("failed to revoke invite", err)
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *inviteService) GetByToken(ctx context.Context, inviteToken string) (*Invite, error) {
	ctx, span := tracer.Start(ctx, "invite.get_by_token")
	defer span.End()
	invite, err := s.inviteRepo.FindByToken(ctx, inviteToken)
	if err != nil {
		return nil, err
	}
	if invite == nil {
		return nil, apperror.NewNotFoundWithReason("invite not found")
	}
	return invite, nil
}

// inviteTenant names the invite's tenant: its name is the DNS slug of the
// per-tenant identity subdomain the invite email links to.
func (s *inviteService) inviteTenant(ctx context.Context, tenantID int64) (name string, isSystem bool, err error) {
	name, isSystem, err = s.tenants.TenantSlug(ctx, tenantID)
	if err != nil || name == "" {
		return "", false, apperror.NewInternal("failed to resolve invite tenant", err)
	}
	return name, isSystem, nil
}
