package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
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

// beginDrain makes readiness answer 503, then waits delay before the caller
// closes the listeners, so load balancers stop routing here first and
// in-flight clients are not refused (PLT-021, SHUTDOWN_DELAY_SECONDS).
func beginDrain(delay time.Duration) {
	draining.Store(true)
	if delay > 0 {
		slog.Info("waiting for load balancers to drain before closing listeners", "delay", delay)
		time.Sleep(delay)
	}
}

type dependencyStatus struct {
	Database string `json:"database"`
	Redis    string `json:"redis"`
	JWKS     string `json:"jwks"`
	GRPC     string `json:"grpc,omitempty"` // only when GRPC_ENABLED
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func handleLivez(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{
		Status:  "ok",
		Version: config.AppVersion,
	})
}

// handleReady checks DB, Redis and JWKS. detail adds per-dependency state and
// the version; the public port passes false so outsiders learn only up/down.
func handleReady(application *Application, detail bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if draining.Load() {
			writeJSON(w, http.StatusServiceUnavailable, healthResponse{Status: "not ready", Reason: "shutting down"})
			return
		}
		ctx := r.Context()
		deps := &dependencyStatus{Database: "ok", Redis: "ok", JWKS: "ok"}
		allOk := true

		sqlDB, err := application.DB.DB()
		if err != nil {
			deps.Database = "unavailable"
			allOk = false
		} else if err := sqlDB.PingContext(ctx); err != nil {
			deps.Database = "unreachable"
			allOk = false
		}

		if application.RedisClient != nil {
			if err := application.RedisClient.Ping(ctx).Err(); err != nil {
				deps.Redis = "unreachable"
				allOk = false
			}
		} else {
			deps.Redis = "not configured"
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
			writeJSON(w, httpStatus, healthResponse{Status: status})
			return
		}
		writeJSON(w, httpStatus, healthResponse{
			Status:     status,
			Version:    config.AppVersion,
			Dependency: deps,
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
