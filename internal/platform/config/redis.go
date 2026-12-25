package config

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/retry"
	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
)

// NewRedisClient creates and verifies a Redis client, retrying the initial ping
// with exponential backoff until ctx is cancelled or all attempts are exhausted.
func NewRedisClient(ctx context.Context) (*redis.Client, error) {
	addr := GetEnvOrDefault("REDIS_ADDR", "redis-db:6379")
	// A credential, so it follows SECRET_PROVIDER rather than always coming from
	// the environment. Optional: an empty password is a valid local setup.
	password, err := LoadSecretStringOptional("REDIS_PASSWORD")
	if err != nil {
		return nil, fmt.Errorf("failed to load Redis password: %w", err)
	}

	useTLS, _ := strconv.ParseBool(GetEnvOrDefault("REDIS_TLS", "false"))
	opts, err := redisOptions(addr, password, useTLS)
	if err != nil {
		return nil, err
	}
	if opts.TLSConfig != nil {
		slog.InfoContext(ctx, "Redis TLS enabled")
	} else if AppEnv == EnvProduction {
		slog.WarnContext(ctx, "Redis connection is not encrypted (sessions, rate limits and token denylists cross it); set REDIS_TLS=true or a rediss:// REDIS_ADDR")
	}

	rdb := redis.NewClient(opts)
	addr = opts.Addr // never log a URL that may carry credentials

	if err := retry.WithBackoff(ctx, "redis", 10, 2*time.Second, func() error {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return rdb.Ping(pingCtx).Err()
	}); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis at %s: %w", addr, err)
	}

	slog.InfoContext(ctx, "Redis connected", "addr", addr)

	if err := redisotel.InstrumentTracing(rdb); err != nil {
		return nil, fmt.Errorf("failed to register redisotel tracing: %w", err)
	}

	return rdb, nil
}

// redisOptions builds the client options. A REDIS_ADDR with a scheme
// (redis:// or rediss://) is parsed as a URL: it was passed verbatim as a
// host:port before, so rediss:// could never connect (PLT-020). TLS always
// verifies the server name.
func redisOptions(addr, password string, useTLS bool) (*redis.Options, error) {
	var opts *redis.Options
	if strings.Contains(addr, "://") {
		parsed, err := redis.ParseURL(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid REDIS_ADDR: %w", err)
		}
		opts = parsed
		if password != "" {
			opts.Password = password
		}
	} else {
		opts = &redis.Options{Addr: addr, Password: password, DB: 0}
	}
	if useTLS && opts.TLSConfig == nil {
		host := opts.Addr
		if h, _, err := net.SplitHostPort(opts.Addr); err == nil {
			host = h
		}
		opts.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}
	}
	if opts.TLSConfig != nil && opts.TLSConfig.MinVersion < tls.VersionTLS12 {
		opts.TLSConfig.MinVersion = tls.VersionTLS12
	}
	return opts, nil
}
