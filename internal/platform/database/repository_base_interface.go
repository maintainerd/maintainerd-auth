package database

import "context"

type BaseRepositoryMethods[T any] interface {
	Create(ctx context.Context, entity *T) (*T, error)
	CreateOrUpdate(ctx context.Context, entity *T) (*T, error)
}

// PaginationResult holds paginated data and meta
type PaginationResult[T any] struct {
	Data       []T
	Total      int64
	Page       int
	Limit      int
	TotalPages int
	NextCursor *int64
	// TotalIsEstimate: Total stopped at CountCap and is a lower bound (DAT-024).
	TotalIsEstimate bool
	// Cursor is the opaque keyset cursor of the next page (user list); empty when none.
	Cursor string
}
