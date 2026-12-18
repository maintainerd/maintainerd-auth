package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	rateOpenMethod    = "/test.Service/RateOpen"
	rateDeleteMethod  = "/test.Service/RateDelete"
	rateAuthorizeCall = "/maintainerd.auth.v1.AuthorizationService/Authorize"
	rateRuntimeBundle = "/maintainerd.auth.v1.AuthorizationService/GetMyPolicyBundle"
)

// rateTenants are two tenants that each own a service named "core".
type rateTenants struct{ a, b uuid.UUID }

func (r rateTenants) TenantUUIDByID(_ context.Context, id int64) (uuid.UUID, bool) {
	switch id {
	case 1:
		return r.a, true
	case 2:
		return r.b, true
	}
	return uuid.Nil, false
}

func (r rateTenants) TenantIDByUUID(_ context.Context, u uuid.UUID) (int64, bool) {
	switch u {
	case r.a:
		return 1, true
	case r.b:
		return 2, true
	}
	return 0, false
}

type rateFixture struct {
	app     *Application
	tenants rateTenants
	mr      *miniredis.Miniredis
	rdb     *redis.Client
}

func newRateFixture(t *testing.T) *rateFixture {
	t.Helper()
	initServerTestJWTKeys(t)
	grpcServicePermissions[rateOpenMethod] = ""
	grpcServicePermissions[rateDeleteMethod] = "tenant:delete"
	t.Cleanup(func() {
		delete(grpcServicePermissions, rateOpenMethod)
		delete(grpcServicePermissions, rateDeleteMethod)
	})
	mr := miniredis.RunT(t)
	tenants := rateTenants{a: uuid.New(), b: uuid.New()}
	return &rateFixture{
		app:     &Application{AuthorizationService: mockGRPCAuthz{allowed: true}, TenantRefs: tenants},
		tenants: tenants,
		mr:      mr,
		rdb:     redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1}),
	}
}

// replica is one auth process: its own in-memory window, the shared Redis.
func (f *rateFixture) replica(limit, pdpLimit int) *grpcLimiter {
	l := newGRPCLimiter(limit, time.Minute)
	l.rdb, l.pdpLimit = f.rdb, pdpLimit
	return l
}

func (f *rateFixture) coreCall(t *testing.T, tenant uuid.UUID) context.Context {
	t.Helper()
	token, err := jwt.GenerateAccessTokenWithOptions("core-client", "", "https://auth.example.com", "core-client", "core-client", "provider-1", &jwt.AccessTokenOptions{
		Service:     "core",
		SubjectType: "service",
		ExtraClaims: map[string]any{"tenant_id": tenant.String()},
	})
	require.NoError(t, err)
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+token))
}

func (f *rateFixture) call(ctx context.Context, l *grpcLimiter, method string) error {
	_, err := authenticateAndAuthorizeGRPC(ctx, f.app, l, method)
	return err
}

func assertThrottled(t *testing.T, err error) {
	t.Helper()
	st, _ := status.FromError(err)
	require.Equal(t, codes.ResourceExhausted, st.Code(), "%v", err)
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.RetryInfo); ok {
			delay := info.GetRetryDelay().AsDuration()
			assert.True(t, delay > 0 && delay <= time.Minute, "RetryInfo.retry_delay %s is the rest of the window", delay)
			return
		}
	}
	t.Fatalf("ResourceExhausted without google.rpc.RetryInfo: %v", st.Details())
}

// IAM-030 acceptance: with two replicas, a principal's budget is shared. The
// in-memory limiter gave each replica a fresh 600.
func TestGRPCRateLimit_SharedAcrossReplicas(t *testing.T) {
	f := newRateFixture(t)
	a, b := f.replica(3, 0), f.replica(3, 0)
	core := f.coreCall(t, f.tenants.a)

	require.NoError(t, f.call(core, a, rateOpenMethod))
	require.NoError(t, f.call(core, b, rateOpenMethod))
	require.NoError(t, f.call(core, a, rateOpenMethod), "the call AT the limit is served")
	assertThrottled(t, f.call(core, b, rateOpenMethod))
	assertThrottled(t, f.call(core, a, rateOpenMethod))

	t.Run("a destructive call is refused before the PDP or handler", func(t *testing.T) {
		assertThrottled(t, f.call(core, a, rateDeleteMethod))
	})
	t.Run("another tenant's service of the same name keeps its budget", func(t *testing.T) {
		require.NoError(t, f.call(f.coreCall(t, f.tenants.b), b, rateOpenMethod))
	})
	t.Run("the budget lives in Redis under the tenant and principal", func(t *testing.T) {
		got, err := f.mr.Get(middleware.GRPCRateKeyPrefix + "1:svc:core")
		require.NoError(t, err)
		assert.Equal(t, "6", got)
	})
}

// PDP_RATE_LIMIT_PER_MINUTE gives the decision point its own budget, so a hot
// Authorize path cannot starve orchestration, nor orchestration the PDP.
func TestGRPCRateLimit_PDPBudget(t *testing.T) {
	t.Run("own budget", func(t *testing.T) {
		f := newRateFixture(t)
		l := f.replica(2, 1)
		core := f.coreCall(t, f.tenants.a)

		require.NoError(t, f.call(core, l, rateAuthorizeCall))
		assertThrottled(t, f.call(core, l, rateAuthorizeCall))
		require.NoError(t, f.call(core, l, rateOpenMethod), "orchestration is not starved by the PDP")
		require.NoError(t, f.call(core, l, rateOpenMethod))
		assertThrottled(t, f.call(core, l, rateOpenMethod))
	})
	t.Run("unset: one budget for every call", func(t *testing.T) {
		f := newRateFixture(t)
		l := f.replica(2, 0)
		core := f.coreCall(t, f.tenants.a)

		require.NoError(t, f.call(core, l, rateAuthorizeCall))
		require.NoError(t, f.call(core, l, rateOpenMethod))
		assertThrottled(t, f.call(core, l, rateAuthorizeCall))
	})
	// IAM-031: the bundle's runtime home is charged to the same decision budget.
	t.Run("the runtime bundle RPC shares the decision budget", func(t *testing.T) {
		f := newRateFixture(t)
		l := f.replica(5, 2)
		core := f.coreCall(t, f.tenants.a)

		require.NoError(t, f.call(core, l, rateAuthorizeCall))
		require.NoError(t, f.call(core, l, rateRuntimeBundle), "the call AT the limit is served")
		assertThrottled(t, f.call(core, l, rateRuntimeBundle))
		assertThrottled(t, f.call(core, l, rateAuthorizeCall))
		require.NoError(t, f.call(core, l, rateOpenMethod), "orchestration keeps its own budget")
	})
	t.Run("REST and gRPC decisions share the budget", func(t *testing.T) {
		f := newRateFixture(t)
		l := f.replica(5, 1)
		core := f.coreCall(t, f.tenants.a)

		rest := middleware.PDPRateLimitMiddleware(f.rdb, 5, 1)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		r := middleware.WithJWTClaims(httptest.NewRequest(http.MethodPost, "/api/v1/authorize", nil), &middleware.JWTClaims{Service: "core", ClientID: "core-client", TenantID: 1})
		rest.ServeHTTP(httptest.NewRecorder(), r)
		assertThrottled(t, f.call(core, l, rateAuthorizeCall))
	})
}

// A Redis outage degrades to the per-replica window: still a limit, never an
// outage of the system service.
func TestGRPCRateLimit_RedisOutageFallsBackToLocal(t *testing.T) {
	f := newRateFixture(t)
	l := f.replica(2, 0)
	core := f.coreCall(t, f.tenants.a)
	f.mr.Close()

	require.NoError(t, f.call(core, l, rateOpenMethod))
	require.NoError(t, f.call(core, l, rateOpenMethod))
	assertThrottled(t, f.call(core, l, rateOpenMethod))
	assert.False(t, l.spent(context.Background(), "rl:grpc:authfail:unseen", 2))
}

// Forged tokens are budgeted per peer in Redis too, so a peer cannot buy fresh
// signature checks by spreading over replicas.
func TestGRPCRateLimit_AuthFailuresSharedAcrossReplicas(t *testing.T) {
	f := newRateFixture(t)
	a, b := f.replica(2, 0), f.replica(2, 0)
	forged := peer.NewContext(
		metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer not.a.jwt")),
		&peer.Peer{Addr: &net.TCPAddr{IP: net.ParseIP("10.0.0.9"), Port: 4000}})

	assert.Equal(t, codes.Unauthenticated, status.Code(f.call(forged, a, rateOpenMethod)))
	assert.Equal(t, codes.Unauthenticated, status.Code(f.call(forged, b, rateOpenMethod)))
	assertThrottled(t, f.call(forged, b, rateOpenMethod))
	assertThrottled(t, f.call(forged, a, rateOpenMethod))
}

func TestNewSharedGRPCLimiter_ReadsConfig(t *testing.T) {
	origLimit, origPDP := config.GRPCRateLimitPerMinute, config.PDPRateLimitPerMinute
	t.Cleanup(func() { config.GRPCRateLimitPerMinute, config.PDPRateLimitPerMinute = origLimit, origPDP })
	config.GRPCRateLimitPerMinute, config.PDPRateLimitPerMinute = 42, 7
	l := newSharedGRPCLimiter(nil)
	assert.Equal(t, 42, l.limit)
	assert.Equal(t, 7, l.pdpLimit)
	assert.Equal(t, middleware.PrincipalRateWindow, l.window)

	config.GRPCRateLimitPerMinute = 0
	assert.Equal(t, defaultGRPCRateLimit, newSharedGRPCLimiter(nil).limit, "an unloaded config never means refuse everything")
}

// IAM-030 acceptance: a client opening more than MaxConcurrentStreams streams
// on one connection is queued, not served unbounded.
func TestGRPCConnectionLimits_QueuesStreamsPastTheCap(t *testing.T) {
	orig := config.GRPCMaxConcurrentStreams
	t.Cleanup(func() { config.GRPCMaxConcurrentStreams = orig })
	config.GRPCMaxConcurrentStreams = 2

	var inFlight, peak atomic.Int32
	release := make(chan struct{})
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(append(grpcConnectionLimits(), grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
		n := inFlight.Add(1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		<-release
		inFlight.Add(-1)
		return stream.SendMsg(&emptypb.Empty{})
	}))...)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	const calls = 3
	var wg sync.WaitGroup
	errs := make(chan error, calls)
	for range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- conn.Invoke(context.Background(), "/test.Blocking/Call", &emptypb.Empty{}, &emptypb.Empty{})
		}()
	}
	require.Eventually(t, func() bool { return inFlight.Load() == 2 }, 5*time.Second, 10*time.Millisecond)
	time.Sleep(200 * time.Millisecond)
	assert.Equal(t, int32(2), inFlight.Load(), "the stream past the cap waits; it is not served")
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err, "the queued stream is served once a slot frees")
	}
	assert.Equal(t, int32(2), peak.Load())
}

func TestGRPCConnectionLimits_UnloadedConfigUsesDefault(t *testing.T) {
	orig := config.GRPCMaxConcurrentStreams
	t.Cleanup(func() { config.GRPCMaxConcurrentStreams = orig })
	config.GRPCMaxConcurrentStreams = 0
	assert.Len(t, grpcConnectionLimits(), 3)
}
