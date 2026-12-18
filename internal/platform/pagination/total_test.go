package pagination

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIncludeTotal(t *testing.T) {
	assert.True(t, IncludeTotal(context.Background()), "totals are on by default")
	var nilCtx context.Context // a nil context must not panic
	assert.True(t, IncludeTotal(nilCtx))
	assert.False(t, IncludeTotal(WithoutTotal(context.Background())))
}

// The JSON shape is unchanged with a total and drops total and total_pages
// without one (D2).
func TestPaginatedResponseDTO_MarshalJSON(t *testing.T) {
	type row struct {
		ID int `json:"id"`
	}
	with, err := json.Marshal(PaginatedResponseDTO[row]{Rows: []row{{1}}, Total: 21, Page: 2, Limit: 10, TotalPages: 3})
	require.NoError(t, err)
	assert.Equal(t, `{"rows":[{"id":1}],"total":21,"page":2,"limit":10,"total_pages":3}`, string(with))

	empty, err := json.Marshal(PaginatedResponseDTO[row]{Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, `{"rows":null,"total":0,"page":1,"limit":10,"total_pages":0}`, string(empty), "a real zero total stays")

	without, err := json.Marshal(PaginatedResponseDTO[row]{Rows: []row{{1}}, Total: TotalOmitted, Page: 2, Limit: 10, TotalPages: TotalOmitted})
	require.NoError(t, err)
	assert.Equal(t, `{"rows":[{"id":1}],"page":2,"limit":10}`, string(without))

	nested, err := json.Marshal(map[string]any{"data": &PaginatedResponseDTO[row]{Total: TotalOmitted, Page: 1, Limit: 5}})
	require.NoError(t, err)
	assert.Equal(t, `{"data":{"rows":null,"page":1,"limit":5}}`, string(nested), "inside the success envelope too")
}

// DAT-024: total_is_estimate and next_cursor appear only when set.
func TestPaginatedResponseDTO_MarshalJSON_EstimateAndCursor(t *testing.T) {
	type row struct {
		ID int `json:"id"`
	}
	est, err := json.Marshal(PaginatedResponseDTO[row]{Total: 10000, Page: 1, Limit: 10, TotalPages: 1000, TotalIsEstimate: true, NextCursor: "abc"})
	require.NoError(t, err)
	assert.Equal(t, `{"rows":null,"total":10000,"page":1,"limit":10,"total_pages":1000,"total_is_estimate":true,"next_cursor":"abc"}`, string(est))

	noTotal, err := json.Marshal(PaginatedResponseDTO[row]{Total: TotalOmitted, Page: 1, Limit: 10, NextCursor: "abc"})
	require.NoError(t, err)
	assert.Equal(t, `{"rows":null,"page":1,"limit":10,"next_cursor":"abc"}`, string(noTotal))
}
