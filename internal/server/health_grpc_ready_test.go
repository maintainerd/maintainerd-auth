package server

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// PLT-029: when gRPC is enabled and its listener failed, the pod must not look
// healthy — /readyz answers 503 with grpc "down". With gRPC disabled the flag
// is ignored.
func TestHandleReady_ReportsFailedGRPC(t *testing.T) {
	initServerTestJWTKeys(t)
	origEnabled := config.GRPCEnabled
	t.Cleanup(func() { config.GRPCEnabled = origEnabled; grpcDown.Store(false) })

	ready := func() *httptest.ResponseRecorder {
		db, mock := newGRPCHealthMockDB(t)
		mock.ExpectPing()
		rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
		t.Cleanup(func() { _ = rdb.Close() })
		rec := httptest.NewRecorder()
		handleReady(&Application{Database: db, RedisClient: rdb}, true)(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		return rec
	}

	config.GRPCEnabled = true
	grpcDown.Store(true)
	rec := ready()
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), `"grpc":"down"`)

	config.GRPCEnabled = false
	rec = ready()
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), `"grpc"`)
}

// A port conflict makes StartGRPCServer return an error and flip readiness.
func TestStartGRPCServer_ListenFailureMarksDown(t *testing.T) {
	origEnabled := config.GRPCEnabled
	t.Cleanup(func() { config.GRPCEnabled = origEnabled; grpcDown.Store(false) })
	config.GRPCEnabled = true

	held, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()

	err = startGRPCServerOn(t.Context(), &Application{}, held.Addr().String())
	assert.Error(t, err)
	assert.True(t, grpcDown.Load())
}
