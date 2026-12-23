package event

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// updateRouteSpy records the Update calls the handler lets through.
type updateRouteSpy struct {
	EventRouteService
	enabled []bool
}

func (s *updateRouteSpy) Update(_ context.Context, _ int64, id uuid.UUID, enabled bool) (*EventRouteServiceResult, error) {
	s.enabled = append(s.enabled, enabled)
	return &EventRouteServiceResult{EventRouteUUID: id.String(), Enabled: enabled}, nil
}

func putRoute(t *testing.T, svc EventRouteService, body string) *httptest.ResponseRecorder {
	t.Helper()
	routeUUID := uuid.New().String()
	r := httptest.NewRequest(http.MethodPut, "/event-routes/"+routeUUID, strings.NewReader(body))
	rc := chi.NewRouteContext()
	rc.URLParams.Add("event_route_uuid", routeUUID)
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, rc)
	ctx = tenancy.With(ctx, &tenancy.Scope{TenantID: 1})
	w := httptest.NewRecorder()
	NewManagementHandler(svc).UpdateEventRoute(w, r.WithContext(ctx))
	return w
}

// PLT-045: an update states the new value. A missing, null or misspelt `enabled`
// answers 400 and changes nothing, instead of turning the route on.
func TestManagementHandler_UpdateEventRoute_RequiresEnabled(t *testing.T) {
	for name, body := range map[string]string{
		"empty object":    `{}`,
		"null":            `{"enabled":null}`,
		"misspelt":        `{"enable":false}`,
		"only event type": `{"event_type_id":"` + uuid.NewString() + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			spy := &updateRouteSpy{}
			w := putRoute(t, spy, body)
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Contains(t, w.Body.String(), "enabled is required")
			assert.Empty(t, spy.enabled, "nothing was written")
		})
	}

	t.Run("false is stored as false", func(t *testing.T) {
		spy := &updateRouteSpy{}
		w := putRoute(t, spy, `{"enabled":false}`)
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, []bool{false}, spy.enabled)
	})
	t.Run("true is stored as true", func(t *testing.T) {
		spy := &updateRouteSpy{}
		require.Equal(t, http.StatusOK, putRoute(t, spy, `{"enabled":true}`).Code)
		assert.Equal(t, []bool{true}, spy.enabled)
	})
	t.Run("a malformed body is a bad request", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, putRoute(t, &updateRouteSpy{}, `{`).Code)
	})
}
