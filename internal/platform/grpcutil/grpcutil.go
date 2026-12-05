// Package grpcutil holds the request/response helpers every gRPC handler
// shares, so the transports cannot drift per domain (ARC-006): one UUID parse
// with one error shape, one paging default, one optional-string rule.
package grpcutil

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
)

// ParseUUID parses a required UUID field, answering InvalidArgument
// ("<label> is required" / "Invalid <label>") like the REST validators.
func ParseUUID(value, label string) (uuid.UUID, error) {
	if value == "" {
		return uuid.Nil, apperror.ToGRPCError(apperror.NewValidation(label + " is required"))
	}
	parsed, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, apperror.ToGRPCError(apperror.NewValidation("Invalid " + label))
	}
	return parsed, nil
}

// ResolveTenant is the one way a gRPC handler turns the request's tenant_id
// into a tenant: parse it, look it up, then apply the gRPC tenant boundary
// (middleware.GRPCAssertCallerMayActOnTenant). The interceptor authorizes the
// action against the token's own tenant only, so skipping the boundary would
// let tenant B's token act on tenant A.
func ResolveTenant[T any](ctx context.Context, tenantUUID string, lookup func(context.Context, uuid.UUID) (T, error), tenantID func(T) int64) (T, error) {
	var zero T
	parsed, err := ParseUUID(tenantUUID, "Tenant UUID")
	if err != nil {
		return zero, err
	}
	result, err := lookup(ctx, parsed)
	if err != nil {
		return zero, apperror.ToGRPCError(err)
	}
	if err := middleware.GRPCAssertCallerMayActOnTenant(ctx, tenantID(result)); err != nil {
		return zero, err
	}
	return result, nil
}

// ParseUUIDs is ParseUUID for every element of a repeated field.
func ParseUUIDs(values []string, label string) ([]uuid.UUID, error) {
	result := make([]uuid.UUID, len(values))
	for i, value := range values {
		parsed, err := ParseUUID(value, label)
		if err != nil {
			return nil, err
		}
		result[i] = parsed
	}
	return result, nil
}

// OptionalString maps proto3's empty string to "not sent".
func OptionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// Pagination is the request's paging with REST's defaults for an omitted
// page (1) or limit (pagination.DefaultPageSize). The DTO's Validate still
// bounds what was sent.
func Pagination(req *authv1.Pagination) pagination.PaginationRequestDTO {
	page, limit := int(req.GetPage()), int(req.GetLimit())
	if page == 0 {
		page = 1
	}
	if limit == 0 {
		limit = pagination.DefaultPageSize
	}
	return pagination.PaginationRequestDTO{Page: page, Limit: limit, SortBy: req.GetSortBy(), SortOrder: req.GetSortOrder()}
}

// PageProto is the response's page metadata. A skipped COUNT
// (pagination.TotalOmitted) sets total_omitted and leaves the totals 0.
func PageProto(total int64, page, limit, totalPages int) *authv1.PageMetadata {
	if total == pagination.TotalOmitted {
		return &authv1.PageMetadata{Page: int32(page), Limit: int32(limit), TotalOmitted: true} // #nosec G115 -- page and limit come from int32 request fields (limit <= pagination.MaxPageSize); totalPages <= page count of a COUNT
	}
	return &authv1.PageMetadata{Total: total, Page: int32(page), Limit: int32(limit), TotalPages: int32(totalPages)} // #nosec G115 -- page and limit come from int32 request fields (limit <= pagination.MaxPageSize); totalPages <= page count of a COUNT
}

// IncludeTotalUnaryInterceptor is REST's include_total=false for gRPC (D2):
// a list request whose Pagination sets include_total=false runs under a
// context that tells the shared COUNT helper to skip its query.
func IncludeTotalUnaryInterceptor(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if paged, ok := req.(interface{ GetPagination() *authv1.Pagination }); ok {
		if p := paged.GetPagination(); p != nil && p.IncludeTotal != nil && !*p.IncludeTotal {
			ctx = pagination.WithoutTotal(ctx)
		}
	}
	return handler(ctx, req)
}
