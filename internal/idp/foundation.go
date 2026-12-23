package idp

import (
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"go.opentelemetry.io/otel"
)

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

// jsonNull is the JSON encoding of a null config: a request that sends it is
// treated as having no config at all.
const jsonNull = "null"

// tracer names this package's spans after the package (R13), so a trace
// shows which domain a span came from.
var tracer = otel.Tracer("github.com/maintainerd/maintainerd-auth/internal/idp")
