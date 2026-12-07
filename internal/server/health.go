package server

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/health"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

type healthResponse struct {
	Status     string            `json:"status"`
	Version    string            `json:"version,omitempty"`
	Dependency *dependencyStatus `json:"dependency,omitempty"`
	Reason     string            `json:"reason,omitempty"`
}

// draining is set when shutdown starts, so load balancers stop routing here
// while in-flight requests finish.
var draining atomic.Bool

// grpcHealth holds the health servers of the running gRPC servers, so the
// drain flips them at the same moment as /readyz (PLT-036).
var grpcHealth struct {
	mu      sync.Mutex
	servers map[*health.Server]struct{}
}

// watchDrain registers hs to go NOT_SERVING when the drain begins, at once if
// it already has; the returned func unregisters it.
func watchDrain(hs *health.Server) (unwatch func()) {
	grpcHealth.mu.Lock()
	defer grpcHealth.mu.Unlock()
	if draining.Load() {
		hs.Shutdown()
	}
	if grpcHealth.servers == nil {
		grpcHealth.servers = map[*health.Server]struct{}{}
	}
	grpcHealth.servers[hs] = struct{}{}
	return func() {
		grpcHealth.mu.Lock()
		defer grpcHealth.mu.Unlock()
		delete(grpcHealth.servers, hs)
	}
}

// beginDrain makes readiness answer 503 on HTTP and gRPC, then waits delay
// before the caller closes the listeners, so load balancers and gRPC clients
// stop routing here first and in-flight clients are not refused (PLT-021,
// PLT-036, SHUTDOWN_DELAY_SECONDS).
func beginDrain(delay time.Duration) {
	grpcHealth.mu.Lock()
	draining.Store(true)
	for hs := range grpcHealth.servers {
		// Shutdown sets every service NOT_SERVING and ignores later updates,
		// so the periodic health refresh cannot flip it back.
		hs.Shutdown()
	}
	grpcHealth.mu.Unlock()
	if delay > 0 {
		slog.Info("waiting for load balancers to drain before closing listeners", "delay", delay)
		time.Sleep(delay)
	}
}

// probeTimeout bounds each dependency check of a readiness probe. The checks
// run concurrently, so a database that accepts connections but never answers
// turns the probe 503 well inside a kubelet's timeout (PLT-036).
var probeTimeout = 2 * time.Second

// probe starts check under its own probeTimeout and delivers its result. It
// gives up at the deadline even if check ignores ctx: a go-redis client
// honours only its own socket timeouts unless told otherwise.
func probe(ctx context.Context, check func(context.Context) error) <-chan error {
	result := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(ctx, probeTimeout)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- check(ctx) }()
		select {
		case err := <-done:
			result <- err
		case <-ctx.Done():
			result <- ctx.Err()
		}
	}()
	return result
}

func redisPing(rdb *redis.Client) func(context.Context) error {
	return func(ctx context.Context) error { return rdb.Ping(ctx).Err() }
}

type dependencyStatus struct {
	Database string `json:"database"`
	Redis    string `json:"redis"`
	JWKS     string `json:"jwks"`
	GRPC     string `json:"grpc,omitempty"` // only when GRPC_ENABLED
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	resp.JSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	resp.JSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func handleLivez(w http.ResponseWriter, _ *http.Request) {
	resp.JSON(w, http.StatusOK, healthResponse{
		Status:  "ok",
		Version: config.AppVersion,
	})
}

// handleReady checks DB, Redis and JWKS. detail adds per-dependency state and
// the version; the public port passes false so outsiders learn only up/down.
func handleReady(application *Application, detail bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if draining.Load() {
			resp.JSON(w, http.StatusServiceUnavailable, healthResponse{Status: "not ready", Reason: "shutting down"})
			return
		}
		ctx := r.Context()
		deps := &dependencyStatus{Database: "ok", Redis: "ok", JWKS: "ok"}
		allOk := true

		sqlDB, err := application.DB.DB()
		var dbPing, redisPinged <-chan error
		if err == nil {
			dbPing = probe(ctx, sqlDB.PingContext)
		}
		if application.RedisClient != nil {
			redisPinged = probe(ctx, redisPing(application.RedisClient))
		}

		if err != nil {
			deps.Database = "unavailable"
			allOk = false
		} else if err := <-dbPing; err != nil {
			deps.Database = "unreachable"
			allOk = false
		}

		if redisPinged == nil {
			deps.Redis = "not configured"
		} else if err := <-redisPinged; err != nil {
			deps.Redis = "unreachable"
			allOk = false
		}

		if jwt.GetPublicKey() == nil {
			deps.JWKS = "not loaded"
			allOk = false
		}

		if config.GRPCEnabled {
			deps.GRPC = "ok"
			if grpcDown.Load() {
				deps.GRPC = "down"
				allOk = false
			}
		}

		status := "ready"
		httpStatus := http.StatusOK
		if !allOk {
			status = "not ready"
			httpStatus = http.StatusServiceUnavailable
		}

		if !detail {
			resp.JSON(w, httpStatus, healthResponse{Status: status})
			return
		}
		resp.JSON(w, httpStatus, healthResponse{
			Status:     status,
			Version:    config.AppVersion,
			Dependency: deps,
		})
	}
}
