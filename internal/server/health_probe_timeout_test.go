package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// silentRedis accepts connections and never answers, like a hung server.
func silentRedis(t *testing.T) *redis.Client {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = conn.Close() })
		}
	}()
	rdb := redis.NewClient(&redis.Options{Addr: lis.Addr().String(), MaxRetries: -1, ReadTimeout: time.Minute})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

// PLT-036: with a database and a Redis that accept connections but never
// answer, /readyz and the gRPC health status turn NOT ready inside 3 s
// instead of hanging past the kubelet's timeout.
func TestReadinessProbes_AreBoundedByTheirTimeout(t *testing.T) {
	initServerTestJWTKeys(t)
	hungApp := func() *Application {
		db, mock := newGRPCHealthMockDB(t)
		mock.ExpectPing().WillDelayFor(time.Minute)
		return &Application{DB: db, RedisClient: silentRedis(t)}
	}

	start := time.Now()
	rec := httptest.NewRecorder()
	handleReady(hungApp(), true)(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	assert.Less(t, time.Since(start), 3*time.Second)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), `"database":"unreachable"`)
	assert.Contains(t, rec.Body.String(), `"redis":"unreachable"`)

	start = time.Now()
	assert.Equal(t, healthpb.HealthCheckResponse_NOT_SERVING, grpcOverallHealthStatus(context.Background(), hungApp()))
	assert.Less(t, time.Since(start), 3*time.Second)

	// A healthy database with a hung Redis also fails within the bound.
	db, mock := newGRPCHealthMockDB(t)
	mock.ExpectPing()
	start = time.Now()
	assert.Equal(t, healthpb.HealthCheckResponse_NOT_SERVING,
		grpcOverallHealthStatus(context.Background(), &Application{DB: db, RedisClient: silentRedis(t)}))
	assert.Less(t, time.Since(start), 3*time.Second)
}

// PLT-036: on SIGTERM gRPC health goes NOT_SERVING together with /readyz, at
// the start of SHUTDOWN_DELAY_SECONDS, while the listener still serves; before,
// it flipped only after every HTTP server had drained.
func TestBeginDrain_FlipsGRPCHealthBeforeListenersClose(t *testing.T) {
	origEnv := config.AppEnv
	t.Cleanup(func() { config.AppEnv = origEnv; draining.Store(false) })
	config.AppEnv = "development"

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveGRPC(ctx, &Application{}, lis) }()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	client := healthpb.NewHealthClient(conn)
	service := grpcServices(&Application{})[0].name
	status := func() healthpb.HealthCheckResponse_ServingStatus {
		checkCtx, checkCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer checkCancel()
		resp, err := client.Check(checkCtx, &healthpb.HealthCheckRequest{Service: service})
		require.NoError(t, err, "the listener must still serve during the drain delay")
		return resp.Status
	}
	require.Eventually(t, func() bool { return status() == healthpb.HealthCheckResponse_SERVING }, 5*time.Second, 10*time.Millisecond)

	drained := make(chan struct{})
	go func() { beginDrain(time.Second); close(drained) }()

	require.Eventually(t, func() bool { return status() == healthpb.HealthCheckResponse_NOT_SERVING }, 500*time.Millisecond, 5*time.Millisecond)
	select {
	case <-drained:
		t.Fatal("gRPC health flipped only after the drain delay")
	default:
	}
	<-drained
	cancel()
	require.NoError(t, <-done)

	// A gRPC server that starts after the drain began is NOT_SERVING at once.
	lis2, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx2, cancel2 := context.WithCancel(context.Background())
	done2 := make(chan error, 1)
	go func() { done2 <- serveGRPC(ctx2, &Application{}, lis2) }()
	conn2, err := grpc.NewClient(lis2.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn2.Close() }()
	checkCtx, checkCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer checkCancel()
	resp, err := healthpb.NewHealthClient(conn2).Check(checkCtx, &healthpb.HealthCheckRequest{Service: service}, grpc.WaitForReady(true))
	require.NoError(t, err)
	assert.Equal(t, healthpb.HealthCheckResponse_NOT_SERVING, resp.Status)
	cancel2()
	require.NoError(t, <-done2)
}

// PLT-036: every HTTP server bounds header reads (Slowloris) and header size.
func TestNewHTTPServer_BoundsHeaders(t *testing.T) {
	srv := newHTTPServer(":0", http.NotFoundHandler())
	assert.Equal(t, 5*time.Second, srv.ReadHeaderTimeout)
	assert.Equal(t, 1<<20, srv.MaxHeaderBytes)
}

// noSQLPool is a gorm connection pool that is not a *sql.DB, so DB() fails.
type noSQLPool struct{ gorm.ConnPool }

// A pool that cannot be reached as *sql.DB is "unavailable" without a ping,
// and no Redis client reads as "not configured".
func TestReadinessProbes_UnavailablePoolAndNoRedis(t *testing.T) {
	initServerTestJWTKeys(t)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: noSQLPool{}}), &gorm.Config{DisableAutomaticPing: true})
	require.NoError(t, err)
	app := &Application{DB: db}

	rec := httptest.NewRecorder()
	handleReady(app, true)(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), `"database":"unavailable"`)
	assert.Contains(t, rec.Body.String(), `"redis":"not configured"`)

	assert.Equal(t, healthpb.HealthCheckResponse_NOT_SERVING, grpcOverallHealthStatus(context.Background(), app))
}
