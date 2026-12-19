package pagination

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// Sort order constants used across all filter DTOs.
const (
	SortOrderAsc  = "asc"
	SortOrderDesc = "desc"
)

// SuccessResponseDTO is a generic success message response used across all handlers.
type SuccessResponseDTO struct {
	Message string `json:"message"`
}

// PaginationRequest makes pagination and sorting reusable
type PaginationRequestDTO struct {
	Page      int    `json:"page"`
	Limit     int    `json:"limit"`
	SortBy    string `json:"sort_by"`
	SortOrder string `json:"sort_order"`
}

// Validate validates the pagination request
func (p PaginationRequestDTO) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Page,
			validation.Required.Error("Page is required"),
			validation.Min(1).Error("Page must be greater than 0"),
		),
		validation.Field(&p.Limit,
			validation.Required.Error("Limit is required"),
			validation.Min(1).Error("Limit must be greater than 0"),
			validation.Max(MaxPageSize).Error("Limit is too large"),
		),
		validation.Field(&p.SortBy,
			validation.RuneLength(0, 50).Error("SortBy cannot exceed 50 characters"),
		),
		validation.Field(&p.SortOrder,
			validation.In(SortOrderAsc, SortOrderDesc).Error("Order must be either 'asc' or 'desc'"),
		),
	)
}

// Generic paginated response
type PaginatedResponseDTO[T any] struct {
	Rows       []T   `json:"rows"`
	Total      int64 `json:"total"`
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	TotalPages int   `json:"total_pages"`
	// TotalIsEstimate marks Total as a lower bound: the list stopped counting at
	// a cap (DAT-024). NextCursor is the keyset cursor of the next page; empty on
	// the last page and on lists that do not offer one. Both are left out of the
	// JSON when unset, so every other list keeps its shape.
	TotalIsEstimate bool   `json:"-"`
	NextCursor      string `json:"-"`
}
