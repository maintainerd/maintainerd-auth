package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContextFailureResponses(t *testing.T) {
	tests := []struct {
		name    string
		write   func(http.ResponseWriter)
		wantErr string
	}{
		{"tenant missing from context", TenantNotInContext, "Tenant not found in context"},
		{"user missing from context", UserNotInContext, "User not found in context"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			tc.write(rr)

			assert.Equal(t, http.StatusUnauthorized, rr.Code)
			assert.Equal(t, "no-store", rr.Header().Get("Cache-Control"))
			body := decodeBody(t, rr)
			assert.False(t, body.Success)
			assert.Equal(t, tc.wantErr, body.Error)
		})
	}
}

func TestBadRequestHelpers(t *testing.T) {
	tests := []struct {
		name    string
		write   func(http.ResponseWriter)
		wantErr string
	}{
		{"generic bad request", BadRequest, "Invalid request"},
		{"bad request body", BadRequestBody, "Invalid request body"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			tc.write(rr)

			assert.Equal(t, http.StatusBadRequest, rr.Code)
			body := decodeBody(t, rr)
			assert.False(t, body.Success)
			assert.Equal(t, tc.wantErr, body.Error)
			assert.Empty(t, body.Details)
		})
	}
}

func TestErrorWithCode(t *testing.T) {
	type codedBody struct {
		Success bool            `json:"success"`
		Error   string          `json:"error"`
		Code    string          `json:"code"`
		Details json.RawMessage `json:"details,omitempty"`
	}
	t.Run("without details", func(t *testing.T) {
		rr := httptest.NewRecorder()
		ErrorWithCode(rr, http.StatusForbidden, "step_up_required", "Step-up required")

		assert.Equal(t, http.StatusForbidden, rr.Code)
		var body codedBody
		require.NoError(t, json.NewDecoder(rr.Body).Decode(&body))
		assert.False(t, body.Success)
		assert.Equal(t, "step_up_required", body.Code)
		assert.Equal(t, "Step-up required", body.Error)
		assert.Empty(t, body.Details)
	})
	t.Run("with details", func(t *testing.T) {
		rr := httptest.NewRecorder()
		ErrorWithCode(rr, http.StatusConflict, "duplicate", "Already exists", map[string]string{"field": "name"})

		assert.Equal(t, http.StatusConflict, rr.Code)
		var body codedBody
		require.NoError(t, json.NewDecoder(rr.Body).Decode(&body))
		assert.Equal(t, "duplicate", body.Code)
		assert.JSONEq(t, `{"field":"name"}`, string(body.Details))
	})
}

func TestJSON(t *testing.T) {
	t.Run("writes payload without the success envelope", func(t *testing.T) {
		rr := httptest.NewRecorder()
		JSON(rr, http.StatusServiceUnavailable, map[string]string{"status": "down"})

		assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
		assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))
		assert.Equal(t, "no-store", rr.Header().Get("Cache-Control"))
		assert.JSONEq(t, `{"status":"down"}`, rr.Body.String())
	})
}
