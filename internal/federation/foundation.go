package federation

import (
	"encoding/json"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"go.opentelemetry.io/otel"
	"gorm.io/gorm"
)

// Package-local aliases over platform helpers. This is re-export glue only;
// reusable logic lives under internal/platform/*.
type BaseRepository[T any] = database.BaseRepository[T]
type BaseRepositoryMethods[T any] = database.BaseRepositoryMethods[T]
type PaginationResult[T any] = database.PaginationResult[T]

type PaginationRequestDTO = pagination.PaginationRequestDTO
type PaginatedResponseDTO[T any] = pagination.PaginatedResponseDTO[T]
type SuccessResponseDTO = pagination.SuccessResponseDTO

const (
	SortOrderAsc  = pagination.SortOrderAsc
	SortOrderDesc = pagination.SortOrderDesc
)

// claimSub is the registered "sub" claim name: the default subject claim of a
// workload identity and the key of the subject inside an "act" claim.
const claimSub = "sub"

// tracer names this package's spans after the package (R13), so a trace
// shows which domain a span came from.
var tracer = otel.Tracer("github.com/maintainerd/maintainerd-auth/internal/federation")

// derefString returns the pointed-to string, or "" when nil.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// jsonMarshal is a thin wrapper so callers read intent, not encoding/json.
func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

// jsonUnmarshal is a thin wrapper over encoding/json.Unmarshal.
func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

// isUniqueViolation reports whether err is a unique-constraint violation, so a
// duplicate (tenant, name) insert becomes a 409 with a specific message. The
// pgx-based driver runs with TranslateError, which maps SQLSTATE 23505 to
// gorm.ErrDuplicatedKey.
func isUniqueViolation(err error) bool {
	return errors.Is(err, gorm.ErrDuplicatedKey)
}
