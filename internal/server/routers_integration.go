//go:build integration

package server

import (
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	securityMiddleware "github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
)

// NewTestRouters builds the real internal and public routers exactly as
// StartRESTServer does, without listening. It exists only under the
// `integration` build tag so tests/integration can drive the production router
// in an httptest.Server; production builds never compile it (TST-011).
func NewTestRouters(application *Application) (internal, public http.Handler) {
	h := initHandlers(application)
	securityMiddleware.SetStepUpTTLReader(&stepUpTTLAdapter{svc: application.SecuritySettingService})
	email.RedisClient = application.RedisClient
	sms.RedisClient = application.RedisClient
	return buildInternalRouter(h, application), buildPublicRouter(h, application)
}
