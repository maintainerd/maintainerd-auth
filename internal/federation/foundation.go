package federation

import (
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"go.opentelemetry.io/otel"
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

// tracer names this package's spans after the package (R13), so a trace
// shows which domain a span came from.
var tracer = otel.Tracer("github.com/maintainerd/maintainerd-auth/internal/federation")
