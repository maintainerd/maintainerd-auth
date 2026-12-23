package authn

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

// MFA policy modes and the MFA method names this package compares against, and
// the X-Token-Delivery header and its cookie value.
const (
	mfaModeDisabled = "disabled"
	mfaModeEnforced = "enforced"

	mfaMethodBackupCode = "backup_code"

	tokenDeliveryHeader = "X-Token-Delivery"
	tokenDeliveryCookie = "cookie"
)

// tracer names this package's spans after the package (R13), so a trace
// shows which domain a span came from.
var tracer = otel.Tracer("github.com/maintainerd/maintainerd-auth/internal/authn")
