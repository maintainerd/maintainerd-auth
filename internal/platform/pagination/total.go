package pagination

import (
	"context"
	"encoding/json"
)

// TotalOmitted is the Total and TotalPages of a page whose caller skipped the
// COUNT (include_total=false, D2). The response then leaves both out.
const TotalOmitted = -1

type omitTotalKey struct{}

// WithoutTotal marks ctx so every list read under it skips its COUNT query.
// REST sets it from include_total=false, gRPC from Pagination.include_total.
func WithoutTotal(ctx context.Context) context.Context {
	return context.WithValue(ctx, omitTotalKey{}, true)
}

// IncludeTotal reports whether a list read under ctx must count its rows. The
// default is true, so the console and every existing client keep their totals.
func IncludeTotal(ctx context.Context) bool {
	if ctx == nil {
		return true
	}
	omit, _ := ctx.Value(omitTotalKey{}).(bool)
	return !omit
}

// MarshalJSON keeps the documented shape {rows,total,page,limit,total_pages}
// and leaves total and total_pages out when the COUNT was skipped.
// total_is_estimate and next_cursor appear only when set (DAT-024).
func (p PaginatedResponseDTO[T]) MarshalJSON() ([]byte, error) {
	if p.Total == TotalOmitted {
		return json.Marshal(struct {
			Rows       []T    `json:"rows"`
			Page       int    `json:"page"`
			Limit      int    `json:"limit"`
			NextCursor string `json:"next_cursor,omitempty"`
		}{p.Rows, p.Page, p.Limit, p.NextCursor})
	}
	return json.Marshal(struct {
		Rows            []T    `json:"rows"`
		Total           int64  `json:"total"`
		Page            int    `json:"page"`
		Limit           int    `json:"limit"`
		TotalPages      int    `json:"total_pages"`
		TotalIsEstimate bool   `json:"total_is_estimate,omitempty"`
		NextCursor      string `json:"next_cursor,omitempty"`
	}{p.Rows, p.Total, p.Page, p.Limit, p.TotalPages, p.TotalIsEstimate, p.NextCursor})
}
