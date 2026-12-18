package config

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInit(t *testing.T) {
	// setRequiredEnv sets the minimum env vars needed for Init() to succeed
	// with the "env" secret provider.
	setRequiredEnv := func(t *testing.T) {
		t.Helper()
		t.Setenv("SECRET_PROVIDER", "env")
		t.Setenv("APP_VERSION", "1.0.0")
		t.Setenv("APP_PUBLIC_HOSTNAME", "https://pub.example.com")
		t.Setenv("APP_PRIVATE_HOSTNAME", "https://priv.example.com")
		t.Setenv("APP_FRONTEND_IDENTITY_HOSTNAME", "https://account.example.com")
		t.Setenv("APP_FRONTEND_CONSOLE_HOSTNAME", "https://auth.example.com")
		t.Setenv("JWT_PRIVATE_KEY", "private-key-data")
		t.Setenv("JWT_PUBLIC_KEY", "public-key-data")
		t.Setenv("APP_ENCRYPTION_KEY", "base64:AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=")
		t.Setenv("HMAC_SECRET_KEY", "hmac-secret-data-of-32-bytes-ok!")
		t.Setenv("DB_HOST", "localhost")
		t.Setenv("DB_PORT", "5432")
		t.Setenv("DB_USER", "postgres")
		t.Setenv("DB_PASSWORD", "pass")
		t.Setenv("DB_NAME", "authdb")
	}

	saveGlobals := func(t *testing.T) {
		t.Helper()
		origSM := activeSecretManager
		origProvider := SecretProvider
		origPrefix := SecretPrefix
		origAppVersion := AppVersion
		origAppPubHost := AppPublicHostname
		origAppPrivHost := AppPrivateHostname
		origManagementPort := ManagementPort
		origAccountHost := AppFrontendIdentityHostname
		origAuthHost := AppFrontendConsoleHostname
		origJWTPriv := JWTPrivateKey
		origJWTPub := JWTPublicKey
		origDBHost := DBHost
		origDBPort := DBPort
		origDBUser := DBUser
		origDBPass := DBPassword
		origDBName := DBName
		origDBSSL := DBSSLMode
		origEncKey := AppEncryptionKey()
		origHMACKey := HMACSecretKey
		t.Cleanup(func() {
			activeSecretManager = origSM
			SecretProvider = origProvider
			SecretPrefix = origPrefix
			AppVersion = origAppVersion
			AppPublicHostname = origAppPubHost
			AppPrivateHostname = origAppPrivHost
			ManagementPort = origManagementPort
			AppFrontendIdentityHostname = origAccountHost
			AppFrontendConsoleHostname = origAuthHost
			JWTPrivateKey = origJWTPriv
			JWTPublicKey = origJWTPub
			DBHost = origDBHost
			DBPort = origDBPort
			DBUser = origDBUser
			DBPassword = origDBPass
			DBName = origDBName
			DBSSLMode = origDBSSL
			ReplaceAppEncryptionKey(origEncKey)
			HMACSecretKey = origHMACKey
		})
	}

	t.Run("success with all required vars", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)

		err := Init()
		require.NoError(t, err)

		assert.Equal(t, "1.0.0", AppVersion)
		assert.Equal(t, "https://pub.example.com", AppPublicHostname)
		assert.Equal(t, "https://priv.example.com", AppPrivateHostname)
		assert.Equal(t, ":8082", ManagementPort)
		assert.Equal(t, "https://account.example.com", AppFrontendIdentityHostname)
		assert.Equal(t, "https://auth.example.com", AppFrontendConsoleHostname)
		assert.Equal(t, []byte("private-key-data"), JWTPrivateKey)
		assert.Equal(t, []byte("public-key-data"), JWTPublicKey)
		assert.Equal(t, "localhost", DBHost)
		assert.Equal(t, "5432", DBPort)
		assert.Equal(t, "postgres", DBUser)
		assert.Equal(t, "pass", DBPassword)
		assert.Equal(t, "authdb", DBName)
		assert.Equal(t, "disable", DBSSLMode)
		wantKey := make([]byte, 32)
		for i := range wantKey {
			wantKey[i] = byte(i)
		}
		assert.Equal(t, wantKey, AppEncryptionKey())
	})

	t.Run("token endpoint budgets default, configure and reject non-positive values", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		require.NoError(t, Init())
		assert.Equal(t, 600, OAuthTokenClientRatePerMinute)
		assert.Equal(t, 10, OAuthTokenFailRatePerMinute)
		assert.Equal(t, "https:", WebUIImgSrcOrigins)

		t.Setenv("OAUTH_TOKEN_CLIENT_RATE_PER_MINUTE", "6000")
		t.Setenv("OAUTH_TOKEN_FAIL_RATE_PER_MINUTE", "30")
		t.Setenv("WEBUI_IMG_SRC_ORIGINS", "https://cdn.example.com")
		require.NoError(t, Init())
		assert.Equal(t, 6000, OAuthTokenClientRatePerMinute)
		assert.Equal(t, 30, OAuthTokenFailRatePerMinute)
		assert.Equal(t, "https://cdn.example.com", WebUIImgSrcOrigins)

		t.Setenv("OAUTH_TOKEN_CLIENT_RATE_PER_MINUTE", "0")
		t.Setenv("OAUTH_TOKEN_FAIL_RATE_PER_MINUTE", "-5")
		require.NoError(t, Init())
		assert.Equal(t, 600, OAuthTokenClientRatePerMinute)
		assert.Equal(t, 10, OAuthTokenFailRatePerMinute)
	})

	t.Run("gRPC and PDP budgets default, configure and reject out-of-range values (IAM-030)", func(t *testing.T) {
		saveGlobals(t)
		origGRPC, origPDP, origStreams := GRPCRateLimitPerMinute, PDPRateLimitPerMinute, GRPCMaxConcurrentStreams
		t.Cleanup(func() {
			GRPCRateLimitPerMinute, PDPRateLimitPerMinute, GRPCMaxConcurrentStreams = origGRPC, origPDP, origStreams
		})
		setRequiredEnv(t)
		require.NoError(t, Init())
		assert.Equal(t, 600, GRPCRateLimitPerMinute)
		assert.Equal(t, 0, PDPRateLimitPerMinute, "unset, the decision point shares the gRPC budget")
		assert.Equal(t, 100, GRPCMaxConcurrentStreams)

		t.Setenv("GRPC_RATE_LIMIT_PER_MINUTE", "1")
		t.Setenv("PDP_RATE_LIMIT_PER_MINUTE", "6000")
		t.Setenv("GRPC_MAX_CONCURRENT_STREAMS", "1")
		require.NoError(t, Init())
		assert.Equal(t, 1, GRPCRateLimitPerMinute, "the boundary value is accepted")
		assert.Equal(t, 6000, PDPRateLimitPerMinute)
		assert.Equal(t, 1, GRPCMaxConcurrentStreams)

		t.Setenv("GRPC_RATE_LIMIT_PER_MINUTE", "0")
		t.Setenv("PDP_RATE_LIMIT_PER_MINUTE", "-1")
		t.Setenv("GRPC_MAX_CONCURRENT_STREAMS", "unlimited")
		require.NoError(t, Init())
		assert.Equal(t, 600, GRPCRateLimitPerMinute, "0 must not switch the system service's limit off")
		assert.Equal(t, 0, PDPRateLimitPerMinute)
		assert.Equal(t, 100, GRPCMaxConcurrentStreams)
	})

	t.Run("invalid secret provider", func(t *testing.T) {
		saveGlobals(t)
		t.Setenv("SECRET_PROVIDER", "bad_provider")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "secret provider validation failed")
	})

	t.Run("initSecretManager failure", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("SECRET_PROVIDER", "gcp")
		t.Setenv("GCP_PROJECT_ID", "test-project")
		// GCP client creation will fail without credentials

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to initialize secret manager")
	})

	t.Run("missing APP_VERSION defaults instead of erroring", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("APP_VERSION", "")
		AppVersion = "" // no build-injected value

		err := Init()
		require.NoError(t, err)
		assert.Equal(t, "dev", AppVersion)
	})

	t.Run("missing APP_PUBLIC_HOSTNAME", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("APP_PUBLIC_HOSTNAME", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "APP_PUBLIC_HOSTNAME")
	})

	t.Run("missing APP_PRIVATE_HOSTNAME", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("APP_PRIVATE_HOSTNAME", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "APP_PRIVATE_HOSTNAME")
	})

	t.Run("missing ACCOUNT_HOSTNAME", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("APP_FRONTEND_IDENTITY_HOSTNAME", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "APP_FRONTEND_IDENTITY_HOSTNAME")
	})

	t.Run("missing AUTH_HOSTNAME", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("APP_FRONTEND_CONSOLE_HOSTNAME", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "APP_FRONTEND_CONSOLE_HOSTNAME")
	})

	t.Run("missing JWT_PRIVATE_KEY", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("JWT_PRIVATE_KEY", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "JWT private key")
	})

	t.Run("missing JWT_PUBLIC_KEY", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("JWT_PUBLIC_KEY", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "JWT public key")
	})

	t.Run("missing DB_HOST", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("DB_HOST", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "DB_HOST")
	})

	t.Run("missing DB_PORT", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("DB_PORT", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "DB_PORT")
	})

	t.Run("missing DB_USER", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("DB_USER", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "DB_USER")
	})

	t.Run("missing DB_PASSWORD", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("DB_PASSWORD", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "DB_PASSWORD")
	})

	t.Run("missing DB_NAME", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("DB_NAME", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "DB_NAME")
	})

	t.Run("defaults for optional vars", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)

		err := Init()
		require.NoError(t, err)

	})

	t.Run("printable APP_ENCRYPTION_KEY refused in production", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("APP_ENCRYPTION_KEY", "12345678901234567890123456789012")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "printable text")
	})

	t.Run("retired keys accept the base64 form", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		origPrev := AppEncryptionPreviousKeys()
		t.Cleanup(func() { ReplaceAppEncryptionPreviousKeys(origPrev) })
		t.Setenv("APP_ENCRYPTION_KEYS_PREVIOUS", "base64:AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=")

		require.NoError(t, Init())
		require.Len(t, AppEncryptionPreviousKeys(), 1)
		assert.Len(t, AppEncryptionPreviousKeys()[0], 32)
	})

	t.Run("APP_ENCRYPTION_KEY wrong size", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("APP_ENCRYPTION_KEY", "tooshort")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "APP_ENCRYPTION_KEY must be 32 bytes")
	})

	t.Run("missing APP_ENCRYPTION_KEY", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("APP_ENCRYPTION_KEY", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "APP_ENCRYPTION_KEY")
	})

	t.Run("missing HMAC_SECRET_KEY", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("HMAC_SECRET_KEY", "")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "HMAC_SECRET_KEY")
	})

	// PLT-028: a short HMAC key makes signed links brute-forceable.
	t.Run("short HMAC_SECRET_KEY", func(t *testing.T) {
		saveGlobals(t)
		setRequiredEnv(t)
		t.Setenv("HMAC_SECRET_KEY", "x")

		err := Init()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "at least 32 bytes")
	})

	// PLT-012: production posture is validated at startup instead of being
	// silently relaxed by an unexpected value.
	t.Run("posture validation", func(t *testing.T) {
		origEnv, origSecure, origSameSite := AppEnv, CookieSecure, CookieSameSite
		t.Cleanup(func() { AppEnv, CookieSecure, CookieSameSite = origEnv, origSecure, origSameSite })
		cases := []struct {
			name, appEnv, secure, sameSite, wantErr, wantEnv string
		}{
			{name: "mixed-case production is normalised", appEnv: "Production", wantEnv: "production"},
			{name: "development keeps insecure cookies", appEnv: "development", secure: "false", wantEnv: "development"},
			{name: "unknown APP_ENV rejected", appEnv: "prod", wantErr: "APP_ENV"},
			{name: "COOKIE_SECURE=false rejected in production", appEnv: "production", secure: "false", wantErr: "COOKIE_SECURE"},
			{name: "COOKIE_SAMESITE typo rejected", appEnv: "development", sameSite: "lex", wantErr: "COOKIE_SAMESITE"},
			{name: "COOKIE_SAMESITE none accepted", appEnv: "development", sameSite: "None", wantEnv: "development"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				saveGlobals(t)
				setRequiredEnv(t)
				t.Setenv("DB_SSLMODE", "require")
				t.Setenv("APP_ENV", tc.appEnv)
				t.Setenv("COOKIE_SECURE", tc.secure)
				t.Setenv("COOKIE_SAMESITE", tc.sameSite)

				err := Init()
				if tc.wantErr != "" {
					require.Error(t, err)
					assert.Contains(t, err.Error(), tc.wantErr)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, tc.wantEnv, AppEnv)
			})
		}
	})

	// strict is the default in every environment; a typo must fail rather than
	// fall back to warn.
	t.Run("MIGRATIONS_VALIDATE", func(t *testing.T) {
		orig := MigrationsValidate
		t.Cleanup(func() { MigrationsValidate = orig })
		for _, tc := range []struct{ appEnv, value, want, wantErr string }{
			{appEnv: "production", value: "", want: MigrationsValidateStrict},
			{appEnv: "development", value: "", want: MigrationsValidateStrict},
			{appEnv: "production", value: " WARN ", want: MigrationsValidateWarn},
			{appEnv: "development", value: "strict", want: MigrationsValidateStrict},
			{appEnv: "development", value: "repair", wantErr: "MIGRATIONS_VALIDATE"},
			{appEnv: "development", value: "off", wantErr: "MIGRATIONS_VALIDATE"},
		} {
			t.Run(tc.appEnv+"/"+tc.value, func(t *testing.T) {
				saveGlobals(t)
				setRequiredEnv(t)
				t.Setenv("DB_SSLMODE", "require")
				t.Setenv("APP_ENV", tc.appEnv)
				t.Setenv("MIGRATIONS_VALIDATE", tc.value)

				err := Init()
				if tc.wantErr != "" {
					require.Error(t, err)
					assert.Contains(t, err.Error(), tc.wantErr)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, tc.want, MigrationsValidate)
			})
		}
	})

	// PLT-037 / PLT-039: migrating at boot stays the standalone default and
	// scheduled rotation stays off; a typo fails startup instead of picking one.
	t.Run("MIGRATE_ON_BOOT and SIGNING_KEY_ROTATION_DAYS", func(t *testing.T) {
		for _, tc := range []struct {
			name, migrate, rotation string
			wantMigrate             bool
			wantRotation            int
			wantErr                 string
		}{
			{name: "defaults", wantMigrate: true},
			{name: "replicas skip migrating", migrate: "false", wantMigrate: false},
			{name: "explicit true", migrate: "TRUE", wantMigrate: true},
			{name: "rotation every 30 days", rotation: "30", wantMigrate: true, wantRotation: 30},
			{name: "migrate typo", migrate: "nope", wantErr: "MIGRATE_ON_BOOT"},
			{name: "negative rotation", rotation: "-1", wantErr: "SIGNING_KEY_ROTATION_DAYS"},
			{name: "rotation typo", rotation: "30d", wantErr: "SIGNING_KEY_ROTATION_DAYS"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				origMigrate, origRotation := MigrateOnBoot, SigningKeyRotationDays
				t.Cleanup(func() { MigrateOnBoot, SigningKeyRotationDays = origMigrate, origRotation })
				saveGlobals(t)
				setRequiredEnv(t)
				t.Setenv("DB_SSLMODE", "require")
				t.Setenv("MIGRATE_ON_BOOT", tc.migrate)
				t.Setenv("SIGNING_KEY_ROTATION_DAYS", tc.rotation)

				err := Init()
				if tc.wantErr != "" {
					require.Error(t, err)
					assert.Contains(t, err.Error(), tc.wantErr)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, tc.wantMigrate, MigrateOnBoot)
				assert.Equal(t, tc.wantRotation, SigningKeyRotationDays)
			})
		}
	})
}

func TestGetConfig(t *testing.T) {
	saveGlobals := func(t *testing.T) {
		t.Helper()
		orig := AppEnv
		t.Cleanup(func() { AppEnv = orig })
	}
	saveGlobals(t)
	AppEnv = "production"

	cfg := GetConfig()
	assert.Equal(t, "production", cfg.AppEnv)
	assert.NotNil(t, cfg)
}

func TestNormalizeListenAddr(t *testing.T) {
	tests := []struct {
		name string
		port string
		want string
	}{
		{"with colon", ":8080", ":8080"},
		{"without colon", "8080", ":8080"},
		{"empty", "", ""},
		{"whitespace trimmed", " 9090 ", ":9090"},
		{"already has colon and path", "0.0.0.0:8080", "0.0.0.0:8080"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, normalizeListenAddr(tc.port))
		})
	}
}

// TOK-019: APP_PUBLIC_HOSTNAME is the OIDC issuer. It was used raw, so a trailing
// slash or a missing scheme produced issuers that differed between discovery,
// tokens and logout tokens, and nothing failed at startup.
func TestNormalizeIssuer(t *testing.T) {
	ok := map[string]string{
		"https://auth.example.com":         "https://auth.example.com",
		" https://auth.example.com/ ":      "https://auth.example.com",
		"https://auth.example.com/tenant/": "https://auth.example.com/tenant",
	}
	for in, want := range ok {
		got, err := normalizeIssuer(in, "production")
		require.NoError(t, err, in)
		assert.Equal(t, want, got)
	}
	got, err := normalizeIssuer("http://localhost:8081/", "development")
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:8081", got)

	for _, bad := range []string{
		"auth.example.com", "http://auth.example.com", "https://auth.example.com?x=1",
		"https://auth.example.com#f", "https://user@auth.example.com", "https://", "/path",
	} {
		_, err := normalizeIssuer(bad, "development")
		assert.Error(t, err, bad)
	}
	_, err = normalizeIssuer("http://localhost:8081", "production")
	assert.Error(t, err, "plain http is for local development only")
}

// D3: the PDP policy-set cache TTL is a backstop capped at 60s; 0 turns it off.
func TestParsePDPPolicyCacheTTL(t *testing.T) {
	for raw, want := range map[string]time.Duration{"60s": time.Minute, "0": 0, " 15s ": 15 * time.Second, "500ms": 500 * time.Millisecond} {
		got, err := parsePDPPolicyCacheTTL(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got, raw)
	}
	for _, raw := range []string{"61s", "1h", "-1s", "soon", ""} {
		_, err := parsePDPPolicyCacheTTL(raw)
		assert.ErrorContains(t, err, "PDP_POLICY_CACHE_TTL", raw)
	}
}

// DAT-022: the reuse window defaults to 24h and cannot drop below an hour.
func TestParseRefreshTokenReuseWindow(t *testing.T) {
	got, err := parseRefreshTokenReuseWindow(DefaultRefreshTokenReuseWindow.String())
	require.NoError(t, err)
	assert.Equal(t, 24*time.Hour, got)
	got, err = parseRefreshTokenReuseWindow(" 1h ")
	require.NoError(t, err)
	assert.Equal(t, time.Hour, got)
	for _, raw := range []string{"59m", "0", "-24h", "soon", ""} {
		_, err := parseRefreshTokenReuseWindow(raw)
		assert.ErrorContains(t, err, "REFRESH_TOKEN_REUSE_WINDOW", raw)
	}
}

// PLT-018: production refuses a typed passphrase as the master key.
func TestCheckEncryptionKeyMaterial(t *testing.T) {
	printable := []byte("12345678901234567890123456789012")
	random := make([]byte, 32)
	for i := range random {
		random[i] = byte(i)
	}
	assert.Error(t, checkEncryptionKeyMaterial("production", printable))
	assert.NoError(t, checkEncryptionKeyMaterial("production", random))
	assert.NoError(t, checkEncryptionKeyMaterial("development", printable), "dev keeps the sample keys")
}

// The keys are read by background goroutines (the webhook retrier) while a
// rotation or a test replaces them; `go test -race` fails if access is unlocked.
func TestAppEncryptionKeysAreRaceFree(t *testing.T) {
	origKey, origPrev := AppEncryptionKey(), AppEncryptionPreviousKeys()
	t.Cleanup(func() { ReplaceAppEncryptionKey(origKey); ReplaceAppEncryptionPreviousKeys(origPrev) })

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 200 {
				_ = AppEncryptionKey()
				_ = AppEncryptionPreviousKeys()
			}
		}()
		go func() {
			defer wg.Done()
			for range 200 {
				ReplaceAppEncryptionKey([]byte("0123456789abcdef0123456789abcdef"))
				ReplaceAppEncryptionPreviousKeys(nil)
			}
		}()
	}
	wg.Wait()
}
