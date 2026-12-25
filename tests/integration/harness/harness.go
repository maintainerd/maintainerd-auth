//go:build integration || e2e || load

// Package harness boots the real dependencies the integration and e2e tiers
// run against: Postgres 17 and Redis 7 in testcontainers, the live migration
// registry, the fully wired app.App, and the production public and internal
// routers in httptest servers. Nothing here is a mock (TST-011).
//
// Docker is required. Each test package calls Boot (or StartRedis) once from
// TestMain; run packages one at a time (`go test -tags integration -p 1`).
package harness

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"sync"

	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/app"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/server"
)

const (
	postgresImage = "postgres:17-alpine"
	redisImage    = "redis:7-alpine"
)

// Env is one booted stack. Close it from TestMain after m.Run.
type Env struct {
	DB *gorm.DB
	// Statements records what GORM sends to DB.
	Statements *StatementLog
	Redis      *redis.Client
	App        *app.App
	Public     *httptest.Server
	Internal   *httptest.Server

	closers []func()
}

// Close stops the servers and containers in reverse start order.
func (e *Env) Close() {
	for i := len(e.closers) - 1; i >= 0; i-- {
		e.closers[i]()
	}
}

// StartRedis starts a Redis 7 container and returns a connected client.
func StartRedis(ctx context.Context) (*redis.Client, func(), error) {
	ctr, err := tcredis.Run(ctx, redisImage)
	if err != nil {
		return nil, nil, fmt.Errorf("start redis: %w", err)
	}
	stop := func() { _ = testcontainers.TerminateContainer(ctr) }
	addr, err := ctr.Endpoint(ctx, "")
	if err != nil {
		stop()
		return nil, nil, err
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		stop()
		return nil, nil, err
	}
	return rdb, func() { _ = rdb.Close(); stop() }, nil
}

// Boot starts Postgres and Redis, loads configuration through config.Init the
// way cmd/server does, applies every migration, wires app.NewApp, and serves the
// real routers. The public server's URL is the configured issuer.
func Boot(ctx context.Context) (env *Env, err error) {
	// e outlives the named result: an early `return nil, err` nils env before
	// this defer runs, which used to panic here and leak the containers.
	e := &Env{}
	env = e
	defer func() {
		if err != nil {
			e.Close()
			env = nil
		}
	}()

	pg, err := tcpostgres.Run(ctx, postgresImage,
		tcpostgres.WithDatabase("maintainerd"),
		tcpostgres.WithUsername("maintainerd"),
		tcpostgres.WithPassword("maintainerd"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, fmt.Errorf("start postgres: %w", err)
	}
	env.closers = append(env.closers, func() { _ = testcontainers.TerminateContainer(pg) })
	pgAddr, err := pg.Endpoint(ctx, "")
	if err != nil {
		return nil, err
	}
	pgHost, pgPort, err := net.SplitHostPort(pgAddr)
	if err != nil {
		return nil, err
	}

	rdbCtr, err := tcredis.Run(ctx, redisImage)
	if err != nil {
		return nil, fmt.Errorf("start redis: %w", err)
	}
	env.closers = append(env.closers, func() { _ = testcontainers.TerminateContainer(rdbCtr) })
	redisAddr, err := rdbCtr.Endpoint(ctx, "")
	if err != nil {
		return nil, err
	}

	// The public server must exist before config.Init so its URL can be the
	// issuer; its handler is swapped in once the app is wired.
	public := httptest.NewUnstartedServer(nil)
	internal := httptest.NewUnstartedServer(nil)
	public.Start()
	internal.Start()
	env.Public, env.Internal = public, internal
	env.closers = append(env.closers, public.Close, internal.Close)

	if err := setEnv(pgHost, pgPort, redisAddr, public.URL, internal.URL); err != nil {
		return nil, err
	}
	if err := config.Init(); err != nil {
		return nil, fmt.Errorf("config.Init: %w", err)
	}
	if err := jwt.InitJWTKeys(); err != nil {
		return nil, fmt.Errorf("jwt.InitJWTKeys: %w", err)
	}
	if env.DB, err = config.InitDB(ctx); err != nil {
		return nil, err
	}
	env.Statements = &StatementLog{Interface: env.DB.Logger}
	env.DB.Logger = env.Statements
	if env.Redis, err = config.NewRedisClient(ctx); err != nil {
		return nil, err
	}
	security.InitRateLimiter(env.Redis)
	if err := runner.RunMigrations(env.DB, config.MigrationsValidate); err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	if env.App, err = app.NewApp(ctx, env.DB, env.Redis); err != nil {
		return nil, fmt.Errorf("app.NewApp: %w", err)
	}
	// The event workers cmd/server runs; stopped before the containers go.
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	for _, run := range env.App.BackgroundWorkers() {
		workers.Add(1)
		go func() { defer workers.Done(); run(workerCtx) }()
	}
	env.closers = append(env.closers, func() { stopWorkers(); workers.Wait() })
	if err := oauth.InitSigningKeys(ctx, env.DB); err != nil {
		return nil, fmt.Errorf("oauth.InitSigningKeys: %w", err)
	}
	// Same combined revocation checker cmd/server installs.
	jwt.SetJTIChecker(oauth.NewJTIChecker(env.App.Cache, env.App.TokenRevocationRepo))

	internalRouter, publicRouter := server.NewTestRouters(env.App.ServerApplication())
	public.Config.Handler = publicRouter
	internal.Config.Handler = internalRouter
	return env, nil
}

// setEnv writes the environment config.Init reads. APP_ENV=development keeps
// DB SSL and secure cookies off, which plain-HTTP httptest servers need.
func setEnv(pgHost, pgPort, redisAddr, publicURL, internalURL string) error {
	priv, pub, err := rsaPEM()
	if err != nil {
		return err
	}
	vars := map[string]string{
		"APP_ENV":                        "development",
		"APP_PUBLIC_HOSTNAME":            publicURL,
		"APP_PRIVATE_HOSTNAME":           internalURL,
		"APP_FRONTEND_IDENTITY_HOSTNAME": "http://identity.integration.test",
		"APP_FRONTEND_CONSOLE_HOSTNAME":  "http://console.integration.test",
		"JWT_PRIVATE_KEY":                priv,
		"JWT_PUBLIC_KEY":                 pub,
		"APP_ENCRYPTION_KEY":             randomHex(16), // 32 ASCII bytes
		"HMAC_SECRET_KEY":                randomHex(32),
		"DB_HOST":                        pgHost,
		"DB_PORT":                        pgPort,
		"DB_USER":                        "maintainerd",
		"DB_PASSWORD":                    "maintainerd",
		"DB_NAME":                        "maintainerd",
		"DB_SSLMODE":                     "disable",
		"REDIS_ADDR":                     redisAddr,
		"COOKIE_SECURE":                  "false",
		"LOG_LEVEL":                      "error",
	}
	for k, v := range vars {
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}
	return nil
}

func rsaPEM() (priv, pub string, err error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", "", err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", "", err
	}
	priv = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}))
	pub = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	return priv, pub, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return strings.ToLower(hex.EncodeToString(b))
}
