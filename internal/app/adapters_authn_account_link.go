package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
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
	// db reaches the account's email and the tenant's mail config for the
	// owner notice; nil sends none.
	db *gorm.DB
	// emailTemplates caches the notice template; nil reads the database.
	emailTemplates *email.TemplateCache
}

func newAccountLinkIdentityLinker(repo user.UserIdentityRepository, db *gorm.DB, emailTemplates *email.TemplateCache) authn.AccountIdentityLinker {
	return &accountLinkIdentityLinker{repo: repo, db: db, emailTemplates: emailTemplates}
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
	// Tell the account holder a new way into the account exists (IDP-003).
	if a.db != nil {
		var to string
		if a.db.Table("users").Select("email").Where("user_id = ?", userID).Scan(&to).Error == nil {
			email.SendSecurityNotice(context.Background(), a.db, a.emailTemplates, tenantID, to, email.NoticeIdentityLinked)
		}
	}
	return nil
}
