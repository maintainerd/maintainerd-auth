package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// PLT-021: once shutdown starts, readiness answers 503 so load balancers stop
// routing to the instance while in-flight requests finish.
func TestHandleReady_DrainingIsNotReady(t *testing.T) {
	draining.Store(true)
	t.Cleanup(func() { draining.Store(false) })

	rec := httptest.NewRecorder()
	handleReady(&Application{}, true)(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), "shutting down")
}
