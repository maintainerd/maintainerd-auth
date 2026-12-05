// Package grpcutil holds the request/response helpers every gRPC handler
// shares, so the transports cannot drift per domain (ARC-006): one UUID parse
// with one error shape, one paging default, one optional-string rule.
package grpcutil

import (
	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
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

// PageProto is the response's page metadata.
func PageProto(total int64, page, limit, totalPages int) *authv1.PageMetadata {
	return &authv1.PageMetadata{Total: total, Page: int32(page), Limit: int32(limit), TotalPages: int32(totalPages)}
}
