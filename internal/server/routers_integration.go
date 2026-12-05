//go:build integration || e2e || load

package server

import (
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	securityMiddleware "github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"google.golang.org/grpc"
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

// NewTestGRPCServer registers the full gRPC surface behind the production
// interceptor chain (authentication, PDP, tenant, actor and step-up gates)
// exactly as serveGRPC does, without TLS or a listener, so tests can serve it
// over bufconn or a TLS listener (opts, e.g. grpc.Creds). Control-plane and
// instance-role gates still read config.
func NewTestGRPCServer(application *Application, opts ...grpc.ServerOption) *grpc.Server {
	limiter := newGRPCLimiter(defaultGRPCRateLimit, defaultGRPCWindow)
	s := grpc.NewServer(append([]grpc.ServerOption{
		grpc.ChainUnaryInterceptor(grpcUnaryInterceptors(application, limiter)...),
		grpc.ChainStreamInterceptor(grpcStreamInterceptors(application, limiter)...),
	}, opts...)...,
	)
	for _, svc := range allGRPCServices(application) {
		svc.register(s)
	}
	return s
}
