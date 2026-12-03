//go:build integration || e2e

package server

import (
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	securityMiddleware "github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
)

// NewTestRouters builds the real internal and public routers exactly as
// StartRESTServer does, without listening. It exists only under the
// `integration` and `e2e` build tags so tests/integration and tests/e2e can
// drive the production router in an httptest.Server; production builds never
// compile it (TST-011, TST-014).
func NewTestRouters(application *Application) (internal, public http.Handler) {
	h := initHandlers(application)
	securityMiddleware.SetStepUpTTLReader(&stepUpTTLAdapter{svc: application.SecuritySettingService})
	email.RedisClient = application.RedisClient
	sms.RedisClient = application.RedisClient
	return buildInternalRouter(h, application), buildPublicRouter(h, application)
}
