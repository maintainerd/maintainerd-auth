package user

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// The user service's audited mutations (ARC-002). Each public method runs the
// write and, when it succeeds, records the row the admin handler used to
// write, so the REST and gRPC transports are audited the same way. A refused
// or failed call records nothing; the route backstop's floor row covers it.

// userSnapshot is the one flat shape both snapshots below take.
func userSnapshot(username, email, phone, status string, emailVerified, phoneVerified bool) map[string]any {
	return map[string]any{
		auditKeyUsername: username, auditKeyEmail: email, auditKeyPhone: phone, auditKeyStatus: status,
		auditKeyEmailVerified: emailVerified, auditKeyPhoneVerified: phoneVerified,
	}
}

// Keys of the user audit snapshots.
const (
	auditKeyUsername      = "username"
	auditKeyEmail         = "email"
	auditKeyPhone         = "phone"
	auditKeyStatus        = "status"
	auditKeyEmailVerified = "is_email_verified"
	auditKeyPhoneVerified = "is_phone_verified"
)

// userAuditSnapshot is the audited view of a user: one flat snake_case map of the
// non-secret fields a reviewer compares. It replaces a dump of the service result
// (capitalised keys, a nested tenant, login counters) and uses the same key style
// as the role rows (PLT-043).
func userAuditSnapshot(u *UserServiceDataResult) map[string]any {
	if u == nil {
		return nil
	}
	return userSnapshot(u.Username, u.Email, u.Phone, u.Status, u.IsEmailVerified, u.IsPhoneVerified)
}

// userModelAuditSnapshot is userAuditSnapshot for a stored user, taken before an
// update so the audit row can say what it replaced.
func userModelAuditSnapshot(u *User) map[string]any {
	if u == nil {
		return nil
	}
	return userSnapshot(u.Username, u.Email, u.Phone, u.Status, u.IsEmailVerified, u.IsPhoneVerified)
}

// recordUser writes the audit row of a successful change to a user.
func (s *userService) recordUser(ctx context.Context, tenantID int64, action string, userUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "user",
		ResourceID: userUUID.String(), ResourceUUID: &userUUID, Change: change,
	})
}

func (s *userService) Create(ctx context.Context, username string, email *string, phone *string, password string, status string, metadata datatypes.JSON, tenantUUID string, creatorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	result, tenantID, err := s.createUser(ctx, username, email, phone, password, status, metadata, tenantUUID, creatorUserUUID)
	if err != nil {
		return nil, err
	}
	s.recordUser(ctx, tenantID, "user.create", result.UserUUID, auditlog.Change{After: userAuditSnapshot(result)})
	return result, nil
}

func (s *userService) Update(ctx context.Context, userUUID uuid.UUID, tenantID int64, username string, email *string, phone *string, status string, metadata datatypes.JSON, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	result, before, err := s.updateUser(ctx, userUUID, tenantID, username, email, phone, status, metadata, updaterUserUUID)
	if err != nil {
		return nil, err
	}
	s.recordUser(ctx, tenantID, "user.update", userUUID, auditlog.Change{Before: before, After: userAuditSnapshot(result)})
	return result, nil
}

func (s *userService) SetStatus(ctx context.Context, userUUID uuid.UUID, tenantID int64, status string, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	result, previousStatus, err := s.setUserStatus(ctx, userUUID, tenantID, status, updaterUserUUID)
	if err != nil {
		return nil, err
	}
	s.recordUser(ctx, tenantID, "user.set_status", userUUID, auditlog.Change{
		Before: map[string]any{auditKeyStatus: previousStatus}, After: map[string]any{auditKeyStatus: status},
	})
	return result, nil
}

func (s *userService) VerifyEmail(ctx context.Context, userUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	result, err := s.verifyUserEmail(ctx, userUUID, tenantID, actorUserUUID)
	if err != nil {
		return nil, err
	}
	s.recordUser(ctx, tenantID, "user.verify_email", userUUID, auditlog.Change{After: map[string]any{"is_email_verified": true}})
	return result, nil
}

func (s *userService) VerifyPhone(ctx context.Context, userUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	result, err := s.verifyUserPhone(ctx, userUUID, tenantID, actorUserUUID)
	if err != nil {
		return nil, err
	}
	s.recordUser(ctx, tenantID, "user.verify_phone", userUUID, auditlog.Change{After: map[string]any{"is_phone_verified": true}})
	return result, nil
}

func (s *userService) SetPassword(ctx context.Context, userUUID uuid.UUID, tenantID int64, newPassword string, temporary bool, actorUserUUID uuid.UUID) error {
	if err := s.setUserPassword(ctx, userUUID, tenantID, newPassword, temporary, actorUserUUID); err != nil {
		return err
	}
	// No password material of any kind reaches the row.
	s.recordUser(ctx, tenantID, "user.set_password", userUUID, auditlog.Change{After: map[string]any{"password_set": true, "temporary": temporary}})
	return nil
}

func (s *userService) DeleteByUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64, deleterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	result, err := s.deleteUser(ctx, userUUID, tenantID, deleterUserUUID)
	if err != nil {
		return nil, err
	}
	s.recordUser(ctx, tenantID, "user.delete", userUUID, auditlog.Change{Before: map[string]any{"id": userUUID.String()}})
	return result, nil
}

func (s *userService) AssignUserRoles(ctx context.Context, userUUID uuid.UUID, roleUUIDs []uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	result, err := s.assignUserRoles(ctx, userUUID, roleUUIDs, tenantID, actorUserUUID)
	if err != nil {
		return nil, err
	}
	s.recordUser(ctx, tenantID, "user.assign_roles", userUUID, auditlog.Change{After: map[string]any{"role_ids": roleUUIDs}})
	return result, nil
}

func (s *userService) RemoveUserRole(ctx context.Context, userUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, actorUUID uuid.UUID) (*UserServiceDataResult, error) {
	result, err := s.removeUserRole(ctx, userUUID, roleUUID, tenantID, actorUUID)
	if err != nil {
		return nil, err
	}
	s.recordUser(ctx, tenantID, "user.remove_role", userUUID, auditlog.Change{After: map[string]any{"role_id": roleUUID.String()}})
	return result, nil
}

func (s *userService) ForcePasswordChange(ctx context.Context, userUUID uuid.UUID, tenantID int64, force bool, actorUUID uuid.UUID) error {
	if err := s.forceUserPasswordChange(ctx, userUUID, tenantID, force, actorUUID); err != nil {
		return err
	}
	s.recordUser(ctx, tenantID, "user.force_password_change", userUUID, auditlog.Change{After: map[string]any{"force_password_change": force}})
	return nil
}

func (s *userService) RevokeUserSession(ctx context.Context, userUUID uuid.UUID, tenantID int64, sessionUUID uuid.UUID) error {
	if err := s.revokeUserSession(ctx, userUUID, tenantID, sessionUUID); err != nil {
		return err
	}
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "user.revoke_session", ResourceType: "session",
		ResourceID: sessionUUID.String(), ResourceUUID: &sessionUUID,
		Change: auditlog.Change{After: map[string]any{"session_id": sessionUUID.String()}},
	})
	return nil
}

func (s *userService) RevokeAllUserSessions(ctx context.Context, userUUID uuid.UUID, tenantID int64) error {
	if err := s.revokeAllUserSessions(ctx, userUUID, tenantID); err != nil {
		return err
	}
	s.recordUser(ctx, tenantID, "user.revoke_all_sessions", userUUID, auditlog.Change{After: map[string]any{"sessions": "all_revoked"}})
	return nil
}

func (s *userService) AdminLinkIdentity(ctx context.Context, userUUID uuid.UUID, tenantID int64, providerUUID uuid.UUID, sub string, actorUserUUID uuid.UUID) (*UserIdentityServiceDataResult, error) {
	identity, err := s.adminLinkIdentity(ctx, userUUID, tenantID, providerUUID, sub, actorUserUUID)
	if err != nil {
		return nil, err
	}
	id := identity.UserIdentityUUID
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "user.link_identity", ResourceType: "user_identity",
		ResourceID: id.String(), ResourceUUID: &id,
		Change: auditlog.Change{After: map[string]any{"identity_provider_id": providerUUID.String(), "sub": sub}},
	})
	return identity, nil
}

// UnlockUser clears the user's failed-login lockout under every key the
// sign-in locks on (AUN-026): the DB lockout of the account key (shared by the
// username and the email), of the username and of the email; and the limiter's
// lock and failure count for the identifier as typed, in the tenant's scope and
// in the unscoped one a request with no resolved client uses.
func (s *userService) UnlockUser(ctx context.Context, userUUID uuid.UUID, tenantID int64) error {
	if s.lockoutClearer == nil {
		return apperror.NewServiceUnavailable("Unlock is not available")
	}
	// Tenant-scoped lookup: a user outside this tenant is not found.
	u, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant")
	if err != nil || u == nil || !userHasTenantAccess(u, tenantID) {
		return apperror.NewNotFound("user")
	}
	typed := lockoutIdentifiers(u.Username, u.Email)
	for _, key := range append([]string{security.AccountLockoutKey(u.UserID)}, typed...) {
		if err := s.lockoutClearer.ClearLockout(ctx, tenantID, key); err != nil {
			return err
		}
	}
	for _, scope := range []int64{tenantID, 0} {
		for _, identifier := range typed {
			security.ResetFailedAttemptsContext(ctx, fmt.Sprintf("%d:%s", scope, identifier))
		}
	}
	s.recordUser(ctx, tenantID, "user.unlock", userUUID, auditlog.Change{After: map[string]any{"lockout": "cleared"}})
	return nil
}

// lockoutIdentifiers are the forms of a user's username and email a sign-in can
// be typed with: as stored and lower-cased, without blanks or repeats.
func lockoutIdentifiers(username, email string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range []string{username, email, strings.ToLower(username), strings.ToLower(email)} {
		if strings.TrimSpace(v) == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// AdminUnlinkIdentity unlinks a federated identity from a user the actor may
// manage. The idp federation service enforces tenant scoping and refuses the
// built-in identity.
func (s *userService) AdminUnlinkIdentity(ctx context.Context, userUUID uuid.UUID, tenantID int64, identityUUID uuid.UUID, actorUserID int64, actorUserUUID uuid.UUID) error {
	if s.identityUnlinker == nil {
		return apperror.NewInternal("identity unlink service unavailable", nil)
	}
	if err := s.AssertCanManage(ctx, userUUID, tenantID, actorUserUUID); err != nil {
		return err
	}
	if err := s.identityUnlinker.AdminUnlinkIdentity(ctx, tenantID, actorUserID, userUUID, identityUUID.String()); err != nil {
		return err
	}
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "user.unlink_identity", ResourceType: "user_identity",
		ResourceID: identityUUID.String(), ResourceUUID: &identityUUID,
		Change: auditlog.Change{After: map[string]any{"identity_id": identityUUID.String()}},
	})
	return nil
}
