package database

import (
	"context"
	"errors"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SQL ORDER BY directions; sortOrder "desc" (pagination.SortOrderDesc) selects
// the descending one and anything else sorts ascending.
const (
	orderAsc  = "ASC"
	orderDesc = "DESC"
)

// allowedSortColumns is the set of column names that are safe to interpolate
// directly into an ORDER BY clause. Add new columns as needed.
var allowedSortColumns = map[string]struct{}{
	"created_at": {}, "updated_at": {}, "name": {}, "status": {},
	"email": {}, "username": {}, "identifier": {}, "title": {},
	"first_name": {}, "last_name": {}, "phone": {}, "city": {},
	"country": {}, "is_default": {}, "event_type": {}, "tenant_id": {},
	"is_system": {}, "is_active": {}, "type": {}, "version": {},
	"priority": {}, "provider_name": {}, "client_id": {},
	"category": {}, "severity": {}, "result": {}, "error_reason": {},
}

// normalizePagination clamps page and limit to safe positive values.
// page defaults to 1 and limit defaults to pagination.DefaultPageSize when zero or negative.
func normalizePagination(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = pagination.DefaultPageSize
	}
	return page, limit
}

// sanitizeOrder validates sortBy against the allowlist and returns a safe
// ORDER BY expression. Falls back to defaultCol (e.g. "created_at DESC") if
// sortBy is empty or not in the allowlist.
func sanitizeOrder(sortBy, sortOrder, defaultCol string) string {
	col := strings.ToLower(strings.TrimSpace(sortBy))
	if col == "" {
		return defaultCol
	}
	if _, ok := allowedSortColumns[col]; !ok {
		return defaultCol
	}
	order := orderAsc
	if strings.ToLower(strings.TrimSpace(sortOrder)) == pagination.SortOrderDesc {
		order = orderDesc
	}
	return col + " " + order
}

// sanitizeOrderPrefixed is like sanitizeOrder but prepends a table prefix
// (e.g. "users.") to the validated column name. Use this when queries JOIN
// multiple tables and the ORDER BY must be unambiguous.
func sanitizeOrderPrefixed(prefix, sortBy, sortOrder, defaultCol string) string {
	col := strings.ToLower(strings.TrimSpace(sortBy))
	if col == "" {
		return defaultCol
	}
	if _, ok := allowedSortColumns[col]; !ok {
		return defaultCol
	}
	order := orderAsc
	if strings.ToLower(strings.TrimSpace(sortOrder)) == pagination.SortOrderDesc {
		order = orderDesc
	}
	return prefix + col + " " + order
}

// BaseRepository provides common CRUD operations for GORM-backed entities.
// WARNING: FindAll, FindByID, and FindByUUID are unscoped — they do not apply
// tenant_id filtering. Use them only on globally-shared tables (e.g. services,
// event_type_catalog) or when the caller applies scoping via a pre-scoped DB.
type BaseRepository[T any] struct {
	db            *gorm.DB
	uuidFieldName string // e.g., "role_uuid", "user_uuid"
	idFieldName   string // e.g., "role_id", "user_id"
	bareCreate    bool
}

// NewBaseRepository creates a base repository bound to the given *gorm.DB.
func NewBaseRepository[T any](db *gorm.DB, uuidFieldName, idFieldName string) *BaseRepository[T] {
	return &BaseRepository[T]{
		db:            db,
		uuidFieldName: uuidFieldName,
		idFieldName:   idFieldName,
	}
}

// NewBareCreateRepository is NewBaseRepository whose Create sends the INSERT
// without the BEGIN and COMMIT GORM adds to every write: two round trips a one-row
// insert on a hot path does not need (DAT-028). Only for a model with no
// associations to save alongside.
func NewBareCreateRepository[T any](db *gorm.DB, uuidFieldName, idFieldName string) *BaseRepository[T] {
	r := NewBaseRepository[T](db, uuidFieldName, idFieldName)
	r.bareCreate = true
	return r
}

// DB returns the underlying *gorm.DB so concrete repos that embed
// BaseRepository can access it without keeping their own redundant copy.
func (r *BaseRepository[T]) DB() *gorm.DB {
	return r.db
}

// Conn returns the handle for ctx: the transaction RunInTx put in ctx, or the
// repository's own handle (ADR-0005).
func (r *BaseRepository[T]) Conn(ctx context.Context) *gorm.DB {
	return Conn(ctx, r.db)
}

// Create a new record and return it with populated fields (e.g., auto-generated ID)
func (r *BaseRepository[T]) Create(ctx context.Context, entity *T) (*T, error) {
	conn := Conn(ctx, r.db)
	if r.bareCreate {
		conn = conn.Session(&gorm.Session{SkipDefaultTransaction: true})
	}
	if err := conn.Create(entity).Error; err != nil {
		return nil, err
	}
	return entity, nil
}

// CreateOrUpdate persists the entity itself only. Associations are omitted so a
// preloaded belongs-to/has-many relation (e.g. role.Tenant) is never cascaded
// into a broken upsert — GORM would otherwise emit "ON CONFLICT DO UPDATE"
// without a conflict target and Postgres rejects it (SQLSTATE 42601).
func (r *BaseRepository[T]) CreateOrUpdate(ctx context.Context, entity *T) (*T, error) {
	if err := Conn(ctx, r.db).Omit(clause.Associations).Save(entity).Error; err != nil {
		return nil, err
	}
	return entity, nil
}

// FindAll with optional preloads
func (r *BaseRepository[T]) FindAll(ctx context.Context, preloads ...string) ([]T, error) {
	var entities []T
	query := Conn(ctx, r.db).Model(new(T))
	for _, preload := range preloads {
		query = query.Preload(preload)
	}
	if err := query.Find(&entities).Error; err != nil {
		return nil, err
	}
	return entities, nil
}

// FindByUUID with optional preloads. Returns nil, nil when the record does not exist.
func (r *BaseRepository[T]) FindByUUID(ctx context.Context, uuid any, preloads ...string) (*T, error) {
	var entity T
	query := Conn(ctx, r.db).Model(new(T))
	for _, preload := range preloads {
		query = query.Preload(preload)
	}
	if err := query.Where(r.uuidFieldName+" = ?", uuid).First(&entity).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &entity, nil
}

// FindByUUIDs with optional preloads.
func (r *BaseRepository[T]) FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]T, error) {
	var entities []T
	query := Conn(ctx, r.db).Model(new(T))
	for _, preload := range preloads {
		query = query.Preload(preload)
	}
	if err := query.Where(r.uuidFieldName+" IN ?", uuids).Find(&entities).Error; err != nil {
		return nil, err
	}
	return entities, nil
}

// FindByID with optional preloads. Returns nil, nil when the record does not exist.
func (r *BaseRepository[T]) FindByID(ctx context.Context, id any, preloads ...string) (*T, error) {
	var entity T
	query := Conn(ctx, r.db).Model(new(T))
	for _, preload := range preloads {
		query = query.Preload(preload)
	}
	if err := query.Where(r.idFieldName+" = ?", id).First(&entity).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &entity, nil
}

// goneOnMiss names a miss on a row the caller had already found.
func goneOnMiss(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.ErrGone
	}
	return err
}

// UpdateByUUID and return the updated entity (atomic: update + re-fetch in one transaction).
func (r *BaseRepository[T]) UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*T, error) {
	var result *T
	err := Conn(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(new(T)).Where(r.uuidFieldName+" = ?", uuid).Updates(updatedData).Error; err != nil {
			return err
		}
		var entity T
		if err := tx.Where(r.uuidFieldName+" = ?", uuid).First(&entity).Error; err != nil {
			return goneOnMiss(err)
		}
		result = &entity
		return nil
	})
	return result, err
}

// UpdateByID and return the updated entity (atomic: update + re-fetch in one transaction).
func (r *BaseRepository[T]) UpdateByID(ctx context.Context, id any, updatedData any) (*T, error) {
	var result *T
	err := Conn(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(new(T)).Where(r.idFieldName+" = ?", id).Updates(updatedData).Error; err != nil {
			return err
		}
		var entity T
		if err := tx.Where(r.idFieldName+" = ?", id).First(&entity).Error; err != nil {
			return goneOnMiss(err)
		}
		result = &entity
		return nil
	})
	return result, err
}

// DeleteByUUID deletes the record matching the given UUID.
// Returns apperror.ErrGone when no row matches.
func (r *BaseRepository[T]) DeleteByUUID(ctx context.Context, uuid any) error {
	result := Conn(ctx, r.db).Where(r.uuidFieldName+" = ?", uuid).Delete(new(T))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.ErrGone
	}
	return nil
}

// DeleteByID deletes the record matching the given ID.
// Returns apperror.ErrGone when no row matches.
func (r *BaseRepository[T]) DeleteByID(ctx context.Context, id any) error {
	result := Conn(ctx, r.db).Where(r.idFieldName+" = ?", id).Delete(new(T))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.ErrGone
	}
	return nil
}

// ApplyILike adds a case-insensitive LIKE filter to the query for the given
// column when value is non-nil and non-empty. The column name is interpolated
// directly — callers must ensure it is not user-controlled.
func ApplyILike(query *gorm.DB, column string, value *string) *gorm.DB {
	if value == nil || *value == "" {
		return query
	}
	return query.Where("LOWER("+column+") LIKE ?", "%"+EscapeLike(strings.ToLower(*value))+"%")
}

// MaxSearchLength bounds the free-text `search` term of a list endpoint, in
// characters. A longer term cannot name a real row and only makes the LIKE scan
// costlier, so handlers refuse it with a 400.
const MaxSearchLength = 100

// likeEscaper escapes the LIKE metacharacters (and the escape character itself)
// so a typed `%` or `_` matches itself rather than acting as a wildcard.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// EscapeLike returns s with the LIKE wildcards escaped with a backslash.
func EscapeLike(s string) string { return likeEscaper.Replace(s) }

// ApplySearch adds one case-insensitive substring filter that matches when ANY
// of columns contains term (OR), so a single search box can cover a row's name,
// display name, description and so on. The term is bound as a parameter and its
// LIKE wildcards are escaped; the whole OR group is parenthesised so it ANDs
// correctly with the tenant scope and every other filter. It is a no-op for a
// nil or empty term. Column names are interpolated — callers must pass literals.
func ApplySearch(query *gorm.DB, term *string, columns ...string) *gorm.DB {
	if term == nil || *term == "" || len(columns) == 0 {
		return query
	}
	like := "%" + EscapeLike(strings.ToLower(*term)) + "%"
	conds := make([]string, len(columns))
	args := make([]any, len(columns))
	for i, c := range columns {
		conds[i] = "LOWER(" + c + `) LIKE ? ESCAPE '\'`
		args[i] = like
	}
	return query.Where("("+strings.Join(conds, " OR ")+")", args...)
}

// Paginate with optional preloads
func (r *BaseRepository[T]) Paginate(ctx context.Context, conditions map[string]any, page int, limit int, preloads ...string) (*PaginationResult[T], error) {
	page, limit = normalizePagination(page, limit)

	var entities []T
	var total int64

	query := Conn(ctx, r.db).Model(new(T))
	for _, preload := range preloads {
		query = query.Preload(preload)
	}
	if len(conditions) > 0 {
		query = query.Where(conditions)
	}

	total, totalPages, err := countPages(ctx, query, limit)
	if err != nil {
		return nil, err
	}

	offset := (page - 1) * limit
	if err := query.Limit(limit).Offset(offset).Find(&entities).Error; err != nil {
		return nil, err
	}

	return &PaginationResult[T]{
		Data:       entities,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

// Exported wrappers so domain packages can reuse these query helpers.
func SanitizeOrder(sortBy, sortOrder, defaultCol string) string {
	return sanitizeOrder(sortBy, sortOrder, defaultCol)
}

func SanitizeOrderPrefixed(prefix, sortBy, sortOrder, defaultCol string) string {
	return sanitizeOrderPrefixed(prefix, sortBy, sortOrder, defaultCol)
}

// SanitizeOrderIn is SanitizeOrder against a caller-supplied allowlist instead of
// the global one.
//
// allowedSortColumns is a union across every table, so a column valid for one
// resource can be invalid for another — ordering by it then reaches Postgres as
// an undefined column (42703) and surfaces as a 500. Resources whose columns
// diverge from the union should pass their own set.
// SanitizeOrderInPrefixed is SanitizeOrderIn with a table prefix, for queries
// that JOIN and need an unambiguous ORDER BY column.
func SanitizeOrderInPrefixed(allowed map[string]struct{}, prefix, sortBy, sortOrder, defaultCol string) string {
	col := strings.ToLower(strings.TrimSpace(sortBy))
	if col == "" {
		return defaultCol
	}
	if _, ok := allowed[col]; !ok {
		return defaultCol
	}
	order := orderAsc
	if strings.ToLower(strings.TrimSpace(sortOrder)) == pagination.SortOrderDesc {
		order = orderDesc
	}
	return prefix + col + " " + order
}

func SanitizeOrderIn(allowed map[string]struct{}, sortBy, sortOrder, defaultCol string) string {
	col := strings.ToLower(strings.TrimSpace(sortBy))
	if col == "" {
		return defaultCol
	}
	if _, ok := allowed[col]; !ok {
		return defaultCol
	}
	order := orderAsc
	if strings.ToLower(strings.TrimSpace(sortOrder)) == pagination.SortOrderDesc {
		order = orderDesc
	}
	return col + " " + order
}

// CountTotal is the COUNT of a list query, or pagination.TotalOmitted when
// the caller asked to skip it (include_total=false, D2). Every list total goes
// through here so the switch is honoured in one place.
func CountTotal(ctx context.Context, query *gorm.DB) (int64, error) {
	if !pagination.IncludeTotal(ctx) {
		return pagination.TotalOmitted, nil
	}
	var total int64
	err := query.Count(&total).Error
	return total, err
}

// CountCap is where a capped list count stops: past it a total is a lower bound
// shown as "10,000+" (DAT-024). shortcut: fixed, not configurable; make it a
// setting if a deployment needs exact totals above 10,000 rows.
const CountCap = 10000

// CountCapped counts the rows of query up to CountCap. It reads at most
// CountCap+1 rows, so a count over a 10M-row tenant stays cheap. A total above
// the cap is reported as CountCap with estimate true. Like CountTotal it
// returns pagination.TotalOmitted when the caller skipped the count.
func CountCapped(ctx context.Context, query *gorm.DB) (total int64, estimate bool, err error) {
	if !pagination.IncludeTotal(ctx) {
		return pagination.TotalOmitted, false, nil
	}
	capped := query.Session(&gorm.Session{}).Select("1").Limit(CountCap + 1)
	// Count, not Raw and Scan: a dry run refuses those, and the load tier captures
	// this statement from one (DAT-029). The context goes in the same Session: a
	// chained WithContext would bring query's own clauses back onto the count.
	err = query.Session(&gorm.Session{NewDB: true, Context: ctx}).
		Table("(?) AS capped", capped).Count(&total).Error
	if err != nil {
		return 0, false, err
	}
	if total > CountCap {
		return CountCap, true, nil
	}
	return total, false, nil
}

// countPages is CountTotal plus the page count it implies.
func countPages(ctx context.Context, query *gorm.DB, limit int) (int64, int, error) {
	total, err := CountTotal(ctx, query)
	if err != nil || total == pagination.TotalOmitted {
		return total, pagination.TotalOmitted, err
	}
	return total, int((total + int64(limit) - 1) / int64(limit)), nil
}

func PaginateQuery[T any](query *gorm.DB, page, limit int) (*PaginationResult[T], error) {
	page, limit = normalizePagination(page, limit)

	total, totalPages, err := countPages(query.Statement.Context, query, limit)
	if err != nil {
		return nil, err
	}

	var entities []T
	offset := (page - 1) * limit
	if err := query.Limit(limit).Offset(offset).Find(&entities).Error; err != nil {
		return nil, err
	}

	return &PaginationResult[T]{
		Data:       entities,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

// PaginateKeyset returns a page of rows using keyset (cursor-based) pagination
// ordered by the given primary-key column descending. It accepts an afterID
// cursor from the previous page (0 for the first page) and returns the next
// cursor (the PK of the last row) or nil when there are no more pages.
// No COUNT or OFFSET is used — performance is constant regardless of page depth.
//
// pkColumn must match the database column name for the primary key (e.g. "auth_event_id").
// getCursor extracts the PK value from a row so the function can compute nextCursor.
func PaginateKeyset[T any](query *gorm.DB, afterID int64, limit int, pkColumn string, getCursor func(T) int64) ([]T, *int64, error) {
	if limit < 1 {
		limit = pagination.DefaultPageSize
	}

	if afterID > 0 {
		query = query.Where(pkColumn+" < ?", afterID)
	}
	query = query.Order(pkColumn + " DESC").Limit(limit + 1)

	var entities []T
	if err := query.Find(&entities).Error; err != nil {
		return nil, nil, err
	}

	hasMore := len(entities) > limit
	if hasMore {
		entities = entities[:limit]
	}

	var nextCursor *int64
	if len(entities) > 0 {
		c := getCursor(entities[len(entities)-1])
		nextCursor = &c
	}

	return entities, nextCursor, nil
}
