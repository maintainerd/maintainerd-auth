package user

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type UserRepositoryGetFilter struct {
	Search   *string
	Username *string
	Email    *string
	Phone    *string
	Fullname *string
	Status   []string
	TenantID *int64
	RoleID   *int64
	ClientID *int64
	// Deleted lists only soft-deleted users instead of live ones.
	Deleted   bool
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
	// Cursor is the opaque keyset cursor of a previous page (DAT-024). It is
	// valid only in the default order (newest first) and replaces Page.
	Cursor string
}

type GetUserRolesFilter struct {
	UserID      int64
	Name        *string
	Description *string
	Status      *string
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type UserRepository interface {
	BaseRepositoryMethods[User]
	FindByID(ctx context.Context, id any, preloads ...string) (*User, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*User, error)
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]User, error)
	FindAll(ctx context.Context, preloads ...string) ([]User, error)
	UpdateByID(ctx context.Context, id any, updatedData any) (*User, error)
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*User, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	DeleteByID(ctx context.Context, id any) error
	Paginate(ctx context.Context, conditions map[string]any, page int, limit int, preloads ...string) (*PaginationResult[User], error)
	// Tenant-scoped lookups. Users are isolated per tenant (email/username are
	// unique per tenant), so unscoped variants are deliberately not exposed.
	FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*User, error)
	FindByUsernameAndTenantID(ctx context.Context, username string, tenantID int64) (*User, error)
	FindByPhoneAndTenantID(ctx context.Context, phone string, tenantID int64) (*User, error)
	// FindByUUIDIncludingDeleted also returns an admin soft-deleted account.
	FindByUUIDIncludingDeleted(ctx context.Context, userUUID uuid.UUID) (*User, error)
	FindSuperAdmin(ctx context.Context) (*User, error)
	FindRoles(ctx context.Context, userID int64) ([]Role, error)
	// EffectivePermissions returns the permission rows a user holds in a tenant,
	// through active, non-deleted roles and permissions, and for a super-admin
	// the tenant's own custom permissions too. It is the authority for "may this
	// actor grant this?" only; requests are authorized by the roles' permissions.
	EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error)
	// IsTenantOwner reports whether the user is the tenant's owner.
	IsTenantOwner(ctx context.Context, userID, tenantID int64) (bool, error)
	FindRolesPaginated(ctx context.Context, filter GetUserRolesFilter) (*PaginationResult[Role], error)
	FindBySubAndClientID(ctx context.Context, sub string, clientID string) (*User, error)
	FindPaginated(ctx context.Context, filter UserRepositoryGetFilter) (*PaginationResult[User], error)
	SetEmailVerified(ctx context.Context, userUUID uuid.UUID, verified bool) error
	SetStatus(ctx context.Context, userUUID uuid.UUID, status string) error
	// Feature: Force password change
	SetForcePasswordChange(ctx context.Context, userUUID uuid.UUID, force bool) error
	// Feature: Email change with OTP re-verification. The OTP + pending address
	// live in user_otps (channel='email_change'); only the final apply remains here.
	UpdateEmail(ctx context.Context, userUUID uuid.UUID, email string) error
	UpdateUsername(ctx context.Context, userUUID uuid.UUID, username string) error
	// CountByStatus counts the users with an identity in the tenant, each once
	// however many identities it holds there; status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
}

type userRepository struct {
	*BaseRepository[User]
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepository{
		BaseRepository: database.NewBaseRepository[User](db, "user_uuid", "user_id"),
	}
}

func (r *userRepository) FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*User, error) {
	// An empty email means "no email"; it must never match another user (DAT-007).
	if email == "" {
		return nil, nil
	}
	var user User
	err := r.Conn(ctx).
		Where("lower(email) = lower(?)", email).Scopes(database.TenantScope(tenantID)).
		Take(&user).Error // see FindByUsernameAndTenantID: no ORDER BY

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &user, nil
}

func (r *userRepository) FindByUsernameAndTenantID(ctx context.Context, username string, tenantID int64) (*User, error) {
	var user User
	err := r.Conn(ctx).
		Where("lower(username) = lower(?)", username).Scopes(database.TenantScope(tenantID)). // case-insensitive (PLT-016)
		// Take, not First: uq_users_tenant_username makes the match unique, and
		// First's ORDER BY user_id LIMIT 1 let the planner walk users_pkey and
		// filter every user (1.1M rows, 0.3 s idle, seconds under load) instead
		// of probing the unique index, on every sign-in and twice on a failed one.
		Take(&user).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &user, nil
}

func (r *userRepository) FindByUUIDIncludingDeleted(ctx context.Context, userUUID uuid.UUID) (*User, error) {
	var user User
	err := r.Conn(ctx).Unscoped().Where("user_uuid = ?", userUUID).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) FindByPhoneAndTenantID(ctx context.Context, phone string, tenantID int64) (*User, error) {
	var user User
	err := r.Conn(ctx).
		Where("phone = ?", phone).Scopes(database.TenantScope(tenantID)).
		First(&user).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &user, nil
}

func (r *userRepository) FindSuperAdmin(ctx context.Context) (*User, error) {
	var user User
	err := r.Conn(ctx).
		Joins("JOIN user_identities ON users.user_id = user_identities.user_id").
		Joins("JOIN tenants ON user_identities.tenant_id = tenants.tenant_id").
		Joins("JOIN user_roles ON users.user_id = user_roles.user_id").
		Joins("JOIN roles ON user_roles.role_id = roles.role_id").
		Where("tenants.status = ? AND tenants.is_system = ?", shared.StatusActive, true).
		Where("roles.name = ?", shared.RoleSuperAdmin).
		First(&user).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &user, nil
}

func (r *userRepository) FindRoles(ctx context.Context, userID int64) ([]Role, error) {
	var roles []Role
	err := r.Conn(ctx).
		Model(&Role{}).
		Select("roles.*").
		Joins("JOIN user_roles ur ON ur.role_id = roles.role_id").
		Where("ur.user_id = ?", userID).
		Find(&roles).Error
	return roles, err
}

func (r *userRepository) FindRolesPaginated(ctx context.Context, filter GetUserRolesFilter) (*PaginationResult[Role], error) {
	// Filter by a subquery rather than a JOIN+Select. A custom Select("roles.*")
	// makes GORM's Count emit COUNT("roles"."*") (a quoted "*"), which Postgres
	// rejects; the subquery keeps Count as a plain count(*) and avoids the join
	// column ambiguity.
	roleIDs := r.Conn(ctx).Table("user_roles").Select("role_id").Where("user_id = ?", filter.UserID)
	query := r.Conn(ctx).
		Model(&Role{}).
		Where("roles.role_id IN (?)", roleIDs)

	query = database.ApplyILike(query, "roles.name", filter.Name)
	query = database.ApplyILike(query, "roles.description", filter.Description)
	if filter.Status != nil && *filter.Status != "" {
		query = query.Where("roles.status = ?", *filter.Status)
	}

	query = query.Order(database.SanitizeOrderPrefixed("roles.", filter.SortBy, filter.SortOrder, "roles.created_at DESC"))

	query = query.Preload("RolePermissions.Permission")
	return database.PaginateQuery[Role](query, filter.Page, filter.Limit)
}

// FindBySubAndClientID deliberately does NOT filter on users.status.
//
// It is tempting to add `users.status = 'active'` here, since this is the one
// resolver every sub+client lookup funnels through — but it is not only an
// authentication resolver. Logout (authn.Logout) and RP-initiated/backchannel
// logout (oauth session EndSession) resolve the user through it purely to find
// the sessions and refresh tokens to revoke. Filtering here would make those
// return nil for a suspended account, so suspending a user and then signing
// them out would silently revoke nothing and leave their sessions live —
// the exact opposite of the intent.
//
// The status gate therefore lives at the authentication decision points, where
// refusing is the correct outcome: userService.FindBySubAndClientID and
// userService.FindByUserID (see isAuthenticatable) for the request path, and
// the login/refresh services for token issuance.
func (r *userRepository) FindBySubAndClientID(ctx context.Context, sub string, clientID string) (*User, error) {
	var user User
	err := r.Conn(ctx).
		Preload("UserIdentities.Tenant").
		Preload("UserIdentities.IdentityProvider").
		Preload("UserRoles.Role.RolePermissions.Permission").
		// Profile is preloaded so OIDC userinfo and other handlers can derive
		// the display name from profiles.first_name/last_name/display_name
		// (the users.fullname column was removed).
		Preload("Profile", "is_default = ?", true).
		// zoneinfo/locale for userinfo (OAU-031).
		Preload("UserSetting").
		Joins("JOIN user_identities ON users.user_id = user_identities.user_id").
		Joins("JOIN clients ON clients.identifier = ? AND clients.status = ? AND clients.deleted_at IS NULL", clientID, shared.StatusActive).
		Where("user_identities.sub = ?", sub).
		// Reachability is ONLY an enabled client_identity_providers connection.
		// There is deliberately no second branch matching the identity directly
		// to the client: that used to let a client keep authenticating a user
		// after its connection to the identity's provider had been disabled.
		Where(`clients.tenant_id = user_identities.tenant_id AND EXISTS (
				SELECT 1
				FROM client_identity_providers cip
				JOIN identity_providers idp
					ON idp.identity_provider_id = cip.identity_provider_id
				WHERE cip.client_id = clients.client_id
					AND cip.identity_provider_id = user_identities.identity_provider_id
					AND cip.tenant_id = user_identities.tenant_id
					AND cip.enabled = TRUE
					AND cip.deleted_at IS NULL
					AND idp.deleted_at IS NULL
					AND idp.status = ?
			)`, shared.StatusActive).
		First(&user).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

// EffectivePermissions resolves what the actor may grant in a tenant right
// now, filtered exactly the way the request auth context is filtered so a
// deleted or deactivated grant cannot satisfy the escalation guard.
func (r *userRepository) EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error) {
	held := func() *gorm.DB {
		return r.Conn(ctx).
			Table("user_roles").
			Joins("JOIN roles ON roles.role_id = user_roles.role_id").
			Where("user_roles.user_id = ?", userID).
			Where("roles.deleted_at IS NULL AND roles.status = ?", shared.StatusActive).Scopes(database.TenantScopeOn("roles", tenantID)).
			Where("permissions.deleted_at IS NULL AND permissions.status = ?", shared.StatusActive).
			Select("permissions.permission_id AS id", "permissions.name AS name")
	}
	var refs []shared.PermissionRef
	err := r.Conn(ctx).Raw("? UNION ?",
		held().
			Joins("JOIN role_permissions ON role_permissions.role_id = roles.role_id").
			Joins("JOIN permissions ON permissions.permission_id = role_permissions.permission_id"),
		// The seeded super-admin role holds every seeded permission; one created
		// later for the tenant's own API is on no role, so without this nobody
		// could grant it (IAM-045). Seeded permissions still need the role to
		// carry them: a tenant's super-admin does not hold the root-only ones.
		held().
			Joins("JOIN permissions ON permissions.tenant_id = roles.tenant_id AND permissions.is_system = FALSE").
			Where("roles.name = ? AND roles.is_system = TRUE", shared.RoleSuperAdmin),
	).Scan(&refs).Error
	return refs, err
}

func (r *userRepository) IsTenantOwner(ctx context.Context, userID, tenantID int64) (bool, error) {
	var n int64
	err := r.Conn(ctx).Table("tenant_members").
		Where("user_id = ? AND role = ? AND deleted_at IS NULL", userID, shared.TenantRoleOwner).Scopes(database.TenantScope(tenantID)).
		Count(&n).Error
	return n > 0, err
}

func (r *userRepository) SetEmailVerified(ctx context.Context, userUUID uuid.UUID, verified bool) error {
	updates := map[string]any{"is_email_verified": verified}
	if verified {
		updates["email_verified_at"] = time.Now()
		updates["phone"] = gorm.Expr(shared.ClearUnverifiedPhoneSQL)
	}
	return r.Conn(ctx).Model(&User{}).
		Where("user_uuid = ?", userUUID).
		Updates(updates).Error
}

func (r *userRepository) SetStatus(ctx context.Context, userUUID uuid.UUID, status string) error {
	return r.Conn(ctx).Model(&User{}).
		Where("user_uuid = ?", userUUID).
		Update("status", status).Error
}

func (r *userRepository) SetForcePasswordChange(ctx context.Context, userUUID uuid.UUID, force bool) error {
	return r.Conn(ctx).Model(&User{}).
		Where("user_uuid = ?", userUUID).
		Update("force_password_change", force).Error
}

// UpdateEmail moves the account to a new address and advances its verification
// state in the same statement.
//
// The only caller is the OTP-confirmed email change, where the user has just
// proved control of the new mailbox. Writing the email column alone left
// is_email_verified / email_verified_at describing the OLD address: a verified
// user silently became "verified" for a mailbox they no longer own, and an
// unverified one stayed blocked by enforceLoginEmailVerification with no way
// forward — the verification they had just completed did not count. Atomic
// because a half-applied change is exactly the state that strands the account.
//
// A username that is the old address moves with it: an email-shaped username is
// always the account's own email (chk_users_username_own_email).
func (r *userRepository) UpdateEmail(ctx context.Context, userUUID uuid.UUID, email string) error {
	return r.Conn(ctx).Model(&User{}).
		Where("user_uuid = ?", userUUID).
		Updates(map[string]any{
			"email":             email,
			"username":          gorm.Expr("CASE WHEN lower(username) = lower(email) THEN ? ELSE username END", email),
			"is_email_verified": true,
			"email_verified_at": time.Now(),
		}).Error
}

func (r *userRepository) UpdateUsername(ctx context.Context, userUUID uuid.UUID, username string) error {
	return r.Conn(ctx).Model(&User{}).
		Where("user_uuid = ?", userUUID).
		Update("username", username).Error
}

func (r *userRepository) FindPaginated(ctx context.Context, filter UserRepositoryGetFilter) (*PaginationResult[User], error) {
	query := r.Conn(ctx).Model(&User{})

	// Preload the default Profile so the computed `fullname` (Profile.display_name
	// → first_name/last_name) is populated on every listed user. The users.fullname
	// column was removed; without this the derived name is always empty.
	query = query.Preload("Profile", "is_default = ?", true)
	query = r.scopeUsers(ctx, query, filter)
	query = filterUsers(query, filter)
	return pageUsers(ctx, query, filter)
}

// identityInTenant keeps the users holding an identity in their own tenant,
// one row each (see scopeUsers).
const identityInTenant = `JOIN LATERAL (SELECT 1 FROM user_identities
	WHERE user_identities.tenant_id = users.tenant_id AND user_identities.user_id = users.user_id
	LIMIT 1) AS tenant_identity ON TRUE`

// defaultUserOrder is the list's default order, newest first, which
// idx_users_created_at (tenant_id, created_at, user_id) serves for one tenant.
const defaultUserOrder = "users.created_at DESC, users.user_id DESC"

// scopeUsers limits the list to the tenant's and client's users.
func (r *userRepository) scopeUsers(ctx context.Context, query *gorm.DB, filter UserRepositoryGetFilter) *gorm.DB {
	// Filter by user_identities fields (tenant, client). A user holds several
	// identities (the system maintainerd identity plus each linked provider), so
	// a plain JOIN would list them once per identity.
	//
	// A deleted user has no identity left (DeleteByUUID hard-deletes them), so the
	// deleted listing is scoped by the tenant kept on the users row itself.
	scopeByIdentity := filter.TenantID != nil && !filter.Deleted
	if filter.TenantID != nil {
		// For the live listing this is implied by the identity below:
		// fk_user_identities_user ties an identity's (tenant_id, user_id) to its
		// user's, so it drops no row. It is what keeps the users side of the plan
		// inside the tenant's index range (DAT-026).
		query = query.Where("users.tenant_id = ?", *filter.TenantID)
	}
	if scopeByIdentity {
		// "Has an identity in the tenant", probed once per listed user: LIMIT 1
		// keeps one row per user however many identities it holds, and it keeps
		// the subquery from being pulled up into a join, so the only plan is a
		// nested loop with an index probe on idx_user_identities_tenant_user
		// under the page's (or the capped count's) LIMIT. The IN semi-join it
		// replaces left the strategy to the planner, which on a freshly loaded
		// table (no visibility map yet) merged over idx_user_identities_user_id,
		// filtering tenant_id, and read every other tenant's identities with a
		// lower user_id before this tenant's first: 160,002 rows for a capped
		// count of 10,001 (DAT-026).
		query = query.Joins(identityInTenant)
	}
	if filter.ClientID != nil {
		// "Users of this client" = users holding an identity from a provider the
		// client has an enabled connection to. Identities are not owned by a
		// client, so there is no column to compare against.
		ids := r.Conn(ctx).Table("user_identities").Select("user_identities.user_id")
		if scopeByIdentity {
			ids = ids.Scopes(database.TenantScopeOn("user_identities", *filter.TenantID))
		}
		ids = ids.
			Joins(`JOIN client_identity_providers cip
				ON cip.identity_provider_id = user_identities.identity_provider_id
				AND cip.tenant_id = user_identities.tenant_id
				AND cip.enabled = TRUE
				AND cip.deleted_at IS NULL`).
			Joins(`JOIN identity_providers idp
				ON idp.identity_provider_id = user_identities.identity_provider_id
				AND idp.deleted_at IS NULL
				AND idp.status = ?`, shared.StatusActive).
			Where("cip.client_id = ?", *filter.ClientID)
		query = query.Where("users.user_id IN (?)", ids)
	}
	return query
}

// filterUsers applies the search, status, deleted and role filters.
func filterUsers(query *gorm.DB, filter UserRepositoryGetFilter) *gorm.DB {
	// Apply filters
	if filter.Search != nil && *filter.Search != "" {
		like := "%" + database.EscapeLike(strings.ToLower(*filter.Search)) + "%"
		query = query.Where(matchedUserIDs(filter.Deleted, true), like, like, like, like, like, like)
	} else {
		query = database.ApplyILike(query, "users.username", filter.Username)
		query = database.ApplyILike(query, "users.email", filter.Email)
		query = database.ApplyILike(query, "users.phone", filter.Phone)
		if filter.Fullname != nil && *filter.Fullname != "" {
			like := "%" + database.EscapeLike(strings.ToLower(*filter.Fullname)) + "%"
			query = query.Where(matchedUserIDs(filter.Deleted, false), like, like, like)
		}
	}
	if len(filter.Status) > 0 {
		query = query.Where("users.status IN ?", filter.Status)
	}
	if filter.Deleted {
		// A soft-deleted account still holds data until erased (UIX-021).
		query = query.Unscoped().Where("users.deleted_at IS NOT NULL")
	}
	if filter.RoleID != nil {
		query = query.Joins("JOIN user_roles ON users.user_id = user_roles.user_id").Where("user_roles.role_id = ?", *filter.RoleID)
	}
	return query
}

// pageUsers counts (capped), orders and cuts one page: by offset, or after a keyset cursor.
func pageUsers(ctx context.Context, query *gorm.DB, filter UserRepositoryGetFilter) (*PaginationResult[User], error) {
	// The total stops counting at database.CountCap (DAT-024), so a 10M-user
	// tenant is not counted on every keystroke.
	total, estimate, err := database.CountCapped(ctx, cappedCountQuery(query, filter))
	if err != nil {
		return nil, err
	}

	page, limit := filter.Page, filter.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = pagination.DefaultPageSize
	}
	order, keyset := userOrder(filter)
	query = query.Order(order)
	if filter.Cursor == "" {
		query = query.Offset((page - 1) * limit)
	} else if query, err = afterUserCursor(query, filter.Cursor, keyset); err != nil {
		return nil, err
	}

	// One extra row says whether another page follows.
	var rows []User
	if err := query.Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		if keyset {
			last := rows[limit-1]
			next = encodeUserCursor(last.CreatedAt, last.UserID)
		}
	}
	totalPages := pagination.TotalOmitted
	if total != pagination.TotalOmitted {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}
	return &PaginationResult[User]{
		Data: rows, Total: total, Page: page, Limit: limit, TotalPages: totalPages,
		TotalIsEstimate: estimate, Cursor: next,
	}, nil
}

// cappedCountQuery is the query the capped total counts. The count of the first
// database.CountCap+1 rows does not depend on their order, but the plan does: a
// tenant-scoped live listing without a text filter counts in the default order,
// which only idx_users_created_at gives for one tenant, so the cheapest plan
// walks the tenant's own index range and stops at the cap. Any other plan has
// to sort every row it reads first. Unordered, the planner could stop at the
// cap on users_pkey or a sequential scan with tenant_id as a filter, which it
// costs as if the tenant's users were spread evenly over the table, and read
// every user of the tenants before it (DAT-026). A text filter keeps the
// unordered count: its matches are reached through their own indexes.
func cappedCountQuery(query *gorm.DB, filter UserRepositoryGetFilter) *gorm.DB {
	if filter.TenantID == nil || filter.Deleted || hasTextFilter(filter) {
		return query
	}
	return query.Session(&gorm.Session{}).Order(defaultUserOrder)
}

// hasTextFilter reports whether the list matches text (search or a column filter).
func hasTextFilter(filter UserRepositoryGetFilter) bool {
	for _, v := range []*string{filter.Search, filter.Username, filter.Email, filter.Phone, filter.Fullname} {
		if v != nil && *v != "" {
			return true
		}
	}
	return false
}

// matchedUserIDs is the WHERE condition "the user matches ? in a name column".
// One single-column SELECT per column, UNIONed, lets each branch use its own
// partial trigram index (DAT-024): an OR of columns, or an OR across a join to
// profiles, used none of them. The ids are gathered once into an array, so the
// planner reaches `users` through its key. Its estimate for trigram LIKE is too
// high, and with a semi-join it chose a hash join over a sequential scan of users.
// shortcut: a term that matches millions of users builds a million-id array;
// the previous query scanned the whole tenant, so this is no worse. Move to a
// capped probe if search on very short terms matters.
// withAccount adds the users columns (username, email, phone) to the profile names.
func matchedUserIDs(deleted, withAccount bool) string {
	live := "deleted_at IS NULL"
	if deleted {
		live = "deleted_at IS NOT NULL"
	}
	var branches []string
	if withAccount {
		for _, col := range []string{"username", "email", "phone"} {
			branches = append(branches, "SELECT user_id FROM users WHERE "+live+" AND lower("+col+") LIKE ?")
		}
	}
	for _, col := range []string{"first_name", "last_name", "display_name"} {
		branches = append(branches, "SELECT user_id FROM profiles WHERE is_default AND deleted_at IS NULL AND lower("+col+") LIKE ?")
	}
	return "users.user_id = ANY (ARRAY(" + strings.Join(branches, " UNION ") + "))"
}

// userOrder is the ORDER BY of the list and whether it is the default order
// (newest first), the only one a cursor can continue. The user_id tie-break
// makes every order total, so no row repeats or is skipped between pages.
func userOrder(filter UserRepositoryGetFilter) (string, bool) {
	sortBy, sortOrder := strings.ToLower(strings.TrimSpace(filter.SortBy)), strings.ToLower(strings.TrimSpace(filter.SortOrder))
	if sortBy == "" || (sortBy == "created_at" && sortOrder == "desc") {
		return defaultUserOrder, true
	}
	return database.SanitizeOrderPrefixed("users.", filter.SortBy, filter.SortOrder, "users.created_at DESC") + ", users.user_id DESC", false
}

// afterUserCursor keeps the rows that come after the cursor's row.
func afterUserCursor(query *gorm.DB, cursor string, keyset bool) (*gorm.DB, error) {
	if !keyset {
		return query, apperror.NewValidation("cursor cannot be combined with sort_by")
	}
	at, id, err := decodeUserCursor(cursor)
	if err != nil {
		return query, err
	}
	return query.Where("(users.created_at, users.user_id) < (?, ?)", at, id), nil
}

// encodeUserCursor and decodeUserCursor carry the (created_at, user_id) of the
// last row of a page. created_at travels as microseconds, which is all Postgres keeps.
func encodeUserCursor(createdAt time.Time, userID int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d.%d", createdAt.UnixMicro(), userID)))
}

func decodeUserCursor(cursor string) (time.Time, int64, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	var micros, id int64
	if err == nil {
		_, err = fmt.Sscanf(string(raw), "%d.%d", &micros, &id)
	}
	if err != nil {
		return time.Time{}, 0, apperror.NewValidation("invalid cursor")
	}
	return time.UnixMicro(micros).UTC(), id, nil
}

func (r *userRepository) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	q := r.Conn(ctx).Model(&User{}).
		Joins("JOIN user_identities ON users.user_id = user_identities.user_id").
		Scopes(database.TenantScopeOn("user_identities", tenantID)).
		Distinct("users.user_id")
	return database.CountByStatus(q, "users.status", status)
}
