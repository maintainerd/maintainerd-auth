package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// accountLinkIdentityLinker adapts the user_identities repository to the narrow
// authn.AccountIdentityLinker interface used by the account-link confirmation
// flow. It creates identity links against the provider that issued them, since an
// identity link is user data, not client data.
type accountLinkIdentityLinker struct {
	repo user.UserIdentityRepository
	// accounts reads the account's email for the owner notice
	// (user.SignInAccountService, ADR-0005).
	accounts interface {
		FindByID(ctx context.Context, userID int64) (*shared.UserAccount, error)
	}
	// db reaches the tenant's mail config for the owner notice; nil sends none.
	db *gorm.DB
	// emailTemplates caches the notice template; nil reads the database.
	emailTemplates *email.TemplateCache
}

func newAccountLinkIdentityLinker(repo user.UserIdentityRepository, accounts user.SignInAccountService, db *gorm.DB, emailTemplates *email.TemplateCache) authn.AccountIdentityLinker {
	return &accountLinkIdentityLinker{repo: repo, accounts: accounts, db: db, emailTemplates: emailTemplates}
}

func (a *accountLinkIdentityLinker) FindLinkedUserID(ctx context.Context, tenantID int64, provider, sub string) (int64, bool, error) {
	identity, err := a.repo.FindByTenantProviderAndSub(ctx, tenantID, provider, sub)
	if err != nil {
		return 0, false, err
	}
	if identity == nil {
		return 0, false, nil
	}
	return identity.UserID, true, nil
}

func (a *accountLinkIdentityLinker) LinkIdentity(ctx context.Context, tenantID, userID, identityProviderID int64, provider, sub string, claims []byte) error {
	if len(claims) == 0 {
		claims = []byte("{}")
	}
	if _, err := a.repo.Create(ctx, &user.UserIdentity{
		TenantID:           tenantID,
		UserID:             userID,
		IdentityProviderID: identityProviderID,
		Provider:           provider,
		Sub:                sub,
		Metadata:           datatypes.JSON(claims),
	}); err != nil {
		return err
	}
	a.noticeOwner(ctx, tenantID, userID)
	return nil
}

// noticeOwner tells the account holder a new way into the account exists
// (IDP-003). A failed read sends nothing.
func (a *accountLinkIdentityLinker) noticeOwner(ctx context.Context, tenantID, userID int64) {
	if a.db == nil {
		return
	}
	if account, err := a.accounts.FindByID(ctx, userID); err == nil && account != nil {
		email.SendSecurityNotice(context.Background(), a.db, a.emailTemplates, tenantID, account.Email, email.NoticeIdentityLinked)
	}
}
