package setup

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
)

func TestSetupRoute(t *testing.T) {
	t.Run("registers setup status route", func(t *testing.T) {
		router := chi.NewRouter()
		SetupRoute(router, NewSetupHandler(&mockSetupService{
			getSetupStatusFn: func() (*SetupStatusResponseDTO, error) {
				return &SetupStatusResponseDTO{}, nil
			},
		}), passthrough)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/setup/status", nil))

		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("registers control service route", func(t *testing.T) {
		router := chi.NewRouter()
		SetupRoute(router, NewSetupHandler(&mockSetupService{
			registerControlServiceFn: func(RegisterControlServiceRequestDTO) (*RegisterControlServiceResponseDTO, error) {
				return &RegisterControlServiceResponseDTO{Name: "core"}, nil
			},
		}), passthrough)

		w := httptest.NewRecorder()
		body := bytes.NewBufferString(`{"name":"core","display_name":"Core"}`)
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/setup/register-control-service", body))

		assert.Equal(t, http.StatusCreated, w.Code)
	})

	// TEN-023: create_profile could never succeed (CreateAdmin locks setup), so
	// it is removed; the profile is collected at first sign-in.
	t.Run("does not register create_profile", func(t *testing.T) {
		router := chi.NewRouter()
		SetupRoute(router, NewSetupHandler(&mockSetupService{}), passthrough)
		assert.False(t, router.Match(chi.NewRouteContext(), http.MethodPost, "/setup/create_profile"))
	})

	// The limiter guards every mutation (token guessing) and leaves status free.
	t.Run("rate-limits mutations only", func(t *testing.T) {
		router := chi.NewRouter()
		SetupRoute(router, NewSetupHandler(&mockSetupService{
			getSetupStatusFn: func() (*SetupStatusResponseDTO, error) { return &SetupStatusResponseDTO{}, nil },
		}), func(http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) })
		})
		for _, path := range []string{"/setup/complete", "/setup/register-control-service", "/setup/create_tenant", "/setup/create_admin"} {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{}`)))
			assert.Equal(t, http.StatusTooManyRequests, w.Code, path)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/setup/status", nil))
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func passthrough(h http.Handler) http.Handler { return h }
