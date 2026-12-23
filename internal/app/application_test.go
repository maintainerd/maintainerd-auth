//nolint:staticcheck
//lint:file-ignore SA5011 pre-existing nil-check patterns
package app

import (
	"context"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
)

type stubRegistrationContext struct{}

func (stubRegistrationContext) Get(context.Context, *string, *string, string) (*authn.RegistrationContextResult, error) {
	return nil, nil
}

func TestServerApplication(t *testing.T) {
	if got := (*App)(nil).ServerApplication(); got != nil {
		t.Fatalf("nil ServerApplication() = %#v", got)
	}

	application := &App{}
	serverApp := application.ServerApplication()
	//lint:file-ignore SA5011 pre-existing nil-check patterns
	if serverApp == nil {
		t.Fatal("ServerApplication() = nil")
	}
	if serverApp.AuthorizationService != application.AuthorizationService {
		t.Fatal("AuthorizationService was not copied")
	}
}

// AUN-024: the server bundle dropped RegistrationContextService, so the public
// GET /registration_context handler held a nil service and panicked on every
// request. What the app builds must reach the router.
func TestServerApplication_CarriesRegistrationContextService(t *testing.T) {
	svc := stubRegistrationContext{}
	serverApp := (&App{RegistrationContextService: svc}).ServerApplication()
	if serverApp.RegistrationContextService == nil || serverApp.RegistrationContextService != authn.RegistrationContextService(svc) {
		t.Fatal("RegistrationContextService was not copied to the server application")
	}
}
