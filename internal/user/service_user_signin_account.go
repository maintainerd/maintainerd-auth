package user

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// SignInAccountService serves other domains the shared.UserAccount view of a user
// row and the few writes they make on it (ADR-0005). Every call joins the
// transaction ctx carries (database.RunInTx).
type SignInAccountService interface {
	Create(ctx context.Context, account *shared.UserAccount) (*shared.UserAccount, error)
	FindByID(ctx context.Context, userID int64) (*shared.UserAccount, error)
	FindByUUID(ctx context.Context, userUUID any) (*shared.UserAccount, error)
	FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*shared.UserAccount, error)
	FindByUsernameAndTenantID(ctx context.Context, username string, tenantID int64) (*shared.UserAccount, error)
	FindByPhoneAndTenantID(ctx context.Context, phone string, tenantID int64) (*shared.UserAccount, error)
	FindBySubAndClientID(ctx context.Context, sub, clientID string) (*shared.UserAccount, error)
	FindRoles(ctx context.Context, userID int64) ([]shared.RoleRef, error)
	// UpdateByID sets the given columns on the user row.
	UpdateByID(ctx context.Context, userID int64, fields map[string]any) error
	// FirstIdentityTenantID is the lowest tenant id among the user's identities,
	// 0 when the user has none: the tenant whose MFA policy applies to the user.
	FirstIdentityTenantID(ctx context.Context, userID int64) (int64, error)
}

type signInAccountService struct {
	repo       UserRepository
	identities UserIdentityRepository
}

// NewSignInAccountService builds the sign-in account service over the user and
// user identity repositories.
func NewSignInAccountService(repo UserRepository, identities UserIdentityRepository) SignInAccountService {
	return &signInAccountService{repo: repo, identities: identities}
}

func (s *signInAccountService) Create(ctx context.Context, a *shared.UserAccount) (*shared.UserAccount, error) {
	if a == nil {
		return nil, nil
	}
	u, err := s.repo.Create(ctx, &User{
		UserID: a.UserID, UserUUID: a.UserUUID, TenantID: a.TenantID,
		Username: a.Username, Fullname: a.Fullname, Email: a.Email, Phone: a.Phone,
		Password: a.Password, IsEmailVerified: a.IsEmailVerified, IsPhoneVerified: a.IsPhoneVerified,
		Status: a.Status, ForcePasswordChange: a.ForcePasswordChange,
		PasswordChangedAt: a.PasswordChangedAt, TemporaryPasswordExpiresAt: a.TemporaryPasswordExpiresAt,
		IsTOTPEnabled: a.IsTOTPEnabled, IsWebAuthnEnabled: a.IsWebAuthnEnabled,
		FirstMFAEnrolledAt: a.FirstMFAEnrolledAt, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	})
	return u.Account(), err
}

func (s *signInAccountService) FindByID(ctx context.Context, userID int64) (*shared.UserAccount, error) {
	u, err := s.repo.FindByID(ctx, userID)
	return u.Account(), err
}

func (s *signInAccountService) FindByUUID(ctx context.Context, userUUID any) (*shared.UserAccount, error) {
	u, err := s.repo.FindByUUID(ctx, userUUID)
	return u.Account(), err
}

func (s *signInAccountService) FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*shared.UserAccount, error) {
	u, err := s.repo.FindByEmailAndTenantID(ctx, email, tenantID)
	return u.Account(), err
}

func (s *signInAccountService) FindByUsernameAndTenantID(ctx context.Context, username string, tenantID int64) (*shared.UserAccount, error) {
	u, err := s.repo.FindByUsernameAndTenantID(ctx, username, tenantID)
	return u.Account(), err
}

func (s *signInAccountService) FindByPhoneAndTenantID(ctx context.Context, phone string, tenantID int64) (*shared.UserAccount, error) {
	u, err := s.repo.FindByPhoneAndTenantID(ctx, phone, tenantID)
	return u.Account(), err
}

func (s *signInAccountService) FindBySubAndClientID(ctx context.Context, sub, clientID string) (*shared.UserAccount, error) {
	u, err := s.repo.FindBySubAndClientID(ctx, sub, clientID)
	return u.Account(), err
}

func (s *signInAccountService) FindRoles(ctx context.Context, userID int64) ([]shared.RoleRef, error) {
	roles, err := s.repo.FindRoles(ctx, userID)
	out := make([]shared.RoleRef, len(roles))
	for i := range roles {
		out[i] = shared.RoleRef{RoleID: roles[i].RoleID, TenantID: roles[i].TenantID, Name: roles[i].Name}
	}
	return out, err
}

func (s *signInAccountService) UpdateByID(ctx context.Context, userID int64, fields map[string]any) error {
	_, err := s.repo.UpdateByID(ctx, userID, fields)
	return err
}

func (s *signInAccountService) FirstIdentityTenantID(ctx context.Context, userID int64) (int64, error) {
	identities, err := s.identities.FindByUserID(ctx, userID)
	if err != nil {
		return 0, err
	}
	var tenantID int64
	for i, identity := range identities {
		if i == 0 || identity.TenantID < tenantID {
			tenantID = identity.TenantID
		}
	}
	return tenantID, nil
}

// Account returns the shared.UserAccount view of u, or nil for a nil u.
func (u *User) Account() *shared.UserAccount {
	if u == nil {
		return nil
	}
	return &shared.UserAccount{
		UserID: u.UserID, UserUUID: u.UserUUID, TenantID: u.TenantID,
		Username: u.Username, Fullname: u.Fullname, Email: u.Email, Phone: u.Phone,
		Password: u.Password, IsEmailVerified: u.IsEmailVerified, IsPhoneVerified: u.IsPhoneVerified,
		Status: u.Status, ForcePasswordChange: u.ForcePasswordChange,
		PasswordChangedAt: u.PasswordChangedAt, TemporaryPasswordExpiresAt: u.TemporaryPasswordExpiresAt,
		IsTOTPEnabled: u.IsTOTPEnabled, IsWebAuthnEnabled: u.IsWebAuthnEnabled,
		FirstMFAEnrolledAt: u.FirstMFAEnrolledAt, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}
