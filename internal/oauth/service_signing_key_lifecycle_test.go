package oauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeSigningKeyRepo struct {
	keys        []SigningKey
	created     []*SigningKey
	retired     []string
	compromised []string
	findErr     error
	createErr   error
	retireErr   error
}

// FindActiveByTenantID returns only active rows, newest first by position, like
// the real repository.
func (r *fakeSigningKeyRepo) FindActiveByTenantID(context.Context, int64) ([]SigningKey, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	var active []SigningKey
	for _, k := range r.keys {
		if k.Status == "active" {
			active = append(active, k)
		}
	}
	return active, nil
}

func (r *fakeSigningKeyRepo) FindByKID(_ context.Context, kid string) (*SigningKey, error) {
	for i := range r.keys {
		if r.keys[i].KID == kid {
			return &r.keys[i], nil
		}
	}
	return nil, nil
}
func (r *fakeSigningKeyRepo) setStatus(kid, status string) {
	for i := range r.keys {
		if r.keys[i].KID == kid {
			r.keys[i].Status = status
		}
	}
}
func (r *fakeSigningKeyRepo) Create(_ context.Context, k *SigningKey) error {
	if r.createErr != nil {
		return r.createErr
	}
	if k.CreatedAt.IsZero() { // gorm's autoCreateTime
		k.CreatedAt = time.Now()
	}
	r.created = append(r.created, k)
	// Newest first, matching signingKeyRepository.FindActiveByTenantID's
	// `ORDER BY tenant_id DESC NULLS LAST, created_at DESC`. Appending instead
	// would make GetActiveSigningKey return the boot key in tests while it
	// returns the freshly rotated one in production.
	r.keys = append([]SigningKey{*k}, r.keys...)
	return nil
}
func (r *fakeSigningKeyRepo) RetireByKID(_ context.Context, kid string) error {
	if r.retireErr != nil {
		return r.retireErr
	}
	r.retired = append(r.retired, kid)
	r.setStatus(kid, "retired")
	return nil
}
func (r *fakeSigningKeyRepo) MarkCompromised(_ context.Context, kid string) error {
	r.compromised = append(r.compromised, kid)
	r.setStatus(kid, "compromised")
	return nil
}

// agePastRetention backdates the signer (the newest row) so the key it
// superseded stopped signing longer ago than retireNotBefore allows.
func agePastRetention(repo *fakeSigningKeyRepo) {
	repo.keys[0].CreatedAt = time.Now().Add(-signingKeyRetentionWindow - signingKeyClockSkew - time.Minute)
}

// signingKeyRow builds an active row with a real key pair, private key stored
// in plaintext so the key set can sign with it.
func signingKeyRow(t *testing.T, kid string, createdAt time.Time) (SigningKey, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	return SigningKey{
		KID: kid, Algorithm: "RS256", Use: "sig", Status: "active",
		PublicKeyPEM:        string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
		PrivateKeyEncrypted: pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}),
		KeyEncryptionKeyID:  "plaintext",
		CreatedAt:           createdAt,
	}, key
}

// envKeyRow is the row the JWT_PRIVATE_KEY key gets: public key only. It
// reinstalls a fresh env key first and restores one when the test ends,
// because these tests replace the process-global key set.
func envKeyRow(t *testing.T, createdAt time.Time) SigningKey {
	t.Helper()
	initTestJWTKeysService(t)
	t.Cleanup(func() { initTestJWTKeysService(t) })
	pub, err := jwtlib.ParseRSAPublicKeyFromPEM(config.JWTPublicKey)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(pub)
	require.NoError(t, err)
	return SigningKey{
		KID: "maintainerd-auth-key-1", Algorithm: "RS256", Use: "sig", Status: "active",
		PublicKeyPEM:        string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
		PrivateKeyEncrypted: []byte{}, KeyEncryptionKeyID: "env", CreatedAt: createdAt,
	}
}

func mintTestAccessToken(t *testing.T) string {
	t.Helper()
	tok, err := jwt.GenerateAccessToken(testUserUUID.String(), "openid", config.AppPublicHostname, "api", "client-1", "provider-1")
	require.NoError(t, err)
	return tok
}

func tokenKID(t *testing.T, tok string) string {
	t.Helper()
	parsed, _, err := jwtlib.NewParser().ParseUnverified(tok, jwtlib.MapClaims{})
	require.NoError(t, err)
	kid, _ := parsed.Header["kid"].(string)
	return kid
}

func jwksKIDs(t *testing.T, repo SigningKeyRepository) map[string]bool {
	t.Helper()
	w := httptest.NewRecorder()
	NewOAuthDiscoveryHandler(newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo})).JWKS(w, httptest.NewRequest(http.MethodGet, "/.well-known/jwks.json", nil))
	var doc JWKSResponseDTO
	require.NoError(t, json.NewDecoder(w.Body).Decode(&doc))
	kids := map[string]bool{}
	for _, k := range doc.Keys {
		kids[k.Kid] = true
	}
	return kids
}

func testPublicKeyPEM(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// Rotation only ever swapped the process's in-memory key (jwt.RotateKeys), so on
// the DB-backed path signing_keys kept the boot key while tokens were signed by
// an unpersisted one — JWKS served a kid that no longer signed anything.
func TestRotateGlobalSigningKey(t *testing.T) {
	t.Run("the rotated key is persisted and then signs", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, nowForTest().Add(-time.Hour))}}
		require.NoError(t, rotateGlobalSigningKey(context.Background(), repo))

		require.Len(t, repo.created, 1)
		assert.Equal(t, "active", repo.created[0].Status)
		assert.Equal(t, "RS256", repo.created[0].Algorithm)
		assert.NotEmpty(t, repo.created[0].PublicKeyPEM)
		assert.Equal(t, repo.created[0].KID, tokenKID(t, mintTestAccessToken(t)))
	})

	t.Run("a failed persist changes nothing", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, nowForTest())}, createErr: errors.New("db down")}
		before := tokenKID(t, mintTestAccessToken(t))
		require.Error(t, rotateGlobalSigningKey(context.Background(), repo))
		assert.Equal(t, before, tokenKID(t, mintTestAccessToken(t)),
			"installing a key the store does not have would leave the process signing with a kid no restart could load")
	})

	// TOK-003: rotation installed the new key through an installer that dropped
	// every previous key, so every token signed a moment earlier got 401.
	t.Run("a token signed before the rotation still validates (TOK-003)", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, nowForTest().Add(-time.Hour))}}
		before := mintTestAccessToken(t)

		require.NoError(t, rotateGlobalSigningKey(context.Background(), repo))

		_, err := jwt.ValidateTokenWithContext(context.Background(), before)
		require.NoError(t, err, "the superseded key must keep verifying until its tokens expire")
		_, err = jwt.ValidateTokenWithContext(context.Background(), mintTestAccessToken(t))
		require.NoError(t, err)

		// The env key is a row now, so a manual rotate cannot drop it from JWKS.
		kids := jwksKIDs(t, repo)
		assert.True(t, kids[tokenKID(t, before)], "the superseded key must stay published")
		assert.True(t, kids[repo.created[0].KID], "the new signer must be published")
	})

	// TOK-021: retention was measured from a key's creation, so a key that had
	// signed for longer than the window was unpublished the moment it was replaced.
	t.Run("retention runs from when a key stopped signing (TOK-021)", func(t *testing.T) {
		envKeyRow(t, nowForTest()) // restores the global key set afterwards
		current, _ := signingKeyRow(t, "current", nowForTest().Add(-30*24*time.Hour))
		older, _ := signingKeyRow(t, "older", nowForTest().Add(-40*24*time.Hour))
		repo := &fakeSigningKeyRepo{keys: []SigningKey{current, older}}

		require.NoError(t, rotateGlobalSigningKey(context.Background(), repo))

		assert.Equal(t, []string{"older"}, repo.retired,
			"current signed until now and must stay published; older stopped 30 days ago")
		kids := jwksKIDs(t, repo)
		assert.True(t, kids["current"], "the key that was signing a moment ago must stay in JWKS")
		assert.False(t, kids["older"])
	})

	t.Run("a key superseded inside the window is not retired", func(t *testing.T) {
		envKeyRow(t, nowForTest())
		current, _ := signingKeyRow(t, "current", nowForTest().Add(-time.Hour))
		older, _ := signingKeyRow(t, "older", nowForTest().Add(-40*24*time.Hour))
		repo := &fakeSigningKeyRepo{keys: []SigningKey{current, older}}

		require.NoError(t, rotateGlobalSigningKey(context.Background(), repo))
		assert.Empty(t, repo.retired, "older stopped signing an hour ago")
	})

	t.Run("one rotation leaves the persisted active key as the signing key", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, nowForTest())}}
		// Rotate only nil-checks the handle before delegating to the repo, so an
		// empty one is enough to exercise it without a database.
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo, DB: &gorm.DB{}})

		require.NoError(t, svc.Rotate(context.Background()))

		require.Len(t, repo.created, 1)
		rotated := repo.created[0].KID
		assert.Equal(t, rotated, tokenKID(t, mintTestAccessToken(t)), "the signer must be the row that was persisted")

		active, err := svc.GetActiveSigningKey(context.Background(), 0)
		require.NoError(t, err)
		assert.Equal(t, rotated, active.KID)
	})
}

// TOK-003: a key rotated on another replica was unknown here until a restart, and
// a restart loaded only the newest row.
func TestSigningKeySet_SharedAcrossReplicasAndRestarts(t *testing.T) {
	ctx := context.Background()

	t.Run("a restart loads every active row, and the newest signs", func(t *testing.T) {
		env := envKeyRow(t, nowForTest().Add(-2*time.Hour))
		rotated, _ := signingKeyRow(t, "rotated", nowForTest().Add(-time.Hour))
		repo := &fakeSigningKeyRepo{keys: []SigningKey{rotated, env}}
		envToken := mintTestAccessToken(t) // signed by the env key before the "restart"

		require.NoError(t, registerEnvSigningKey(ctx, repo))
		require.NoError(t, syncSigningKeys(ctx, repo))

		assert.Empty(t, repo.created, "an already registered env key is not registered twice")
		assert.Equal(t, "rotated", tokenKID(t, mintTestAccessToken(t)), "the env key must not win back the signer on restart")
		_, err := jwt.ValidateTokenWithContext(context.Background(), envToken)
		require.NoError(t, err)

		// IDP-018: the SAML SP rolls over through the ring of held private keys.
		ring := jwt.PrivateKeyRing()
		require.Len(t, ring, 2, "both rows' private keys are held, newest first")
		assert.Equal(t, "rotated", ring[0].KID)
		assert.Equal(t, rotated.CreatedAt, ring[0].CreatedAt)
		assert.Equal(t, env.KID, ring[1].KID)
	})

	t.Run("a key rotated on another replica verifies here without a restart", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, nowForTest())}}
		require.NoError(t, syncSigningKeys(ctx, repo))
		jwt.SetKeyRefresher(newMissRefresher(repo))
		t.Cleanup(func() { jwt.SetKeyRefresher(nil) })

		// Replica B rotates: a new row this process has never loaded.
		row, priv := signingKeyRow(t, "replica-b", nowForTest())
		repo.keys = append([]SigningKey{row}, repo.keys...)
		claims := jwtlib.MapClaims{
			"sub": testUserUUID.String(), "aud": "api", "iss": config.AppPublicHostname, "jti": "j1",
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(), "token_type": "access_token",
		}
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims)
		tok.Header["kid"] = "replica-b"
		signed, err := tok.SignedString(priv)
		require.NoError(t, err)

		_, err = jwt.ValidateTokenWithContext(context.Background(), signed)
		require.NoError(t, err)
		assert.Equal(t, "replica-b", tokenKID(t, mintTestAccessToken(t)), "the reload also moves signing to the newest key")
	})

	t.Run("JWT_KEY_ID naming a different key fails startup", func(t *testing.T) {
		envKeyRow(t, nowForTest())
		other, _ := signingKeyRow(t, "maintainerd-auth-key-1", nowForTest())
		require.Error(t, registerEnvSigningKey(ctx, &fakeSigningKeyRepo{keys: []SigningKey{other}}))
	})

	t.Run("the env key is registered with its public key only", func(t *testing.T) {
		envKeyRow(t, nowForTest())
		repo := &fakeSigningKeyRepo{}
		require.NoError(t, registerEnvSigningKey(ctx, repo))
		require.Len(t, repo.created, 1)
		assert.Equal(t, jwt.EnvKeyID(), repo.created[0].KID)
		assert.Empty(t, repo.created[0].PrivateKeyEncrypted)
		require.NoError(t, syncSigningKeys(ctx, repo))
		_, err := jwt.ValidateTokenWithContext(context.Background(), mintTestAccessToken(t))
		require.NoError(t, err)
	})
}

// TOK-004: compromise and retire only changed the row; this process kept
// signing with, verifying and publishing the key until it restarted.
func TestKeyRotationService_DisownedKeyStopsEverywhere(t *testing.T) {
	ctx := context.Background()

	t.Run("a compromised signer stops signing, verifying and being published", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{envKeyRow(t, nowForTest())}}
		leaked := mintTestAccessToken(t)
		leakedKID := tokenKID(t, leaked)

		require.NoError(t, newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}).MarkCompromised(ctx, leakedKID))

		assert.NotEqual(t, leakedKID, tokenKID(t, mintTestAccessToken(t)), "a fresh key must replace the compromised signer")
		_, err := jwt.ValidateTokenWithContext(context.Background(), leaked)
		require.Error(t, err, "a token signed with the compromised key must be rejected")
		assert.False(t, jwksKIDs(t, repo)[leakedKID], "JWKS must not publish the compromised key")
	})

	t.Run("a retired key stops verifying", func(t *testing.T) {
		env := envKeyRow(t, nowForTest().Add(-time.Hour))
		old := mintTestAccessToken(t)
		repo := &fakeSigningKeyRepo{keys: []SigningKey{env}}
		require.NoError(t, rotateGlobalSigningKey(ctx, repo))
		agePastRetention(repo)

		require.NoError(t, newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}).Retire(ctx, env.KID))

		_, err := jwt.ValidateTokenWithContext(context.Background(), old)
		require.Error(t, err)
		assert.False(t, jwksKIDs(t, repo)[env.KID])
	})

	t.Run("ListKeys marks the signing key", func(t *testing.T) {
		env := envKeyRow(t, nowForTest())
		other, _ := signingKeyRow(t, "older", nowForTest().Add(-time.Hour))
		repo := &fakeSigningKeyRepo{keys: []SigningKey{env, other}}
		require.NoError(t, syncSigningKeys(ctx, repo))

		keys, err := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}).ListKeys(ctx, 0)
		require.NoError(t, err)
		signing := map[string]bool{}
		for _, k := range keys {
			signing[k.KID] = k.Signing
		}
		assert.Equal(t, map[string]bool{env.KID: true, other.KID: false}, signing)
	})

	t.Run("the key that is signing cannot be retired", func(t *testing.T) {
		env := envKeyRow(t, nowForTest())
		other, _ := signingKeyRow(t, "older", nowForTest().Add(-time.Hour))
		repo := &fakeSigningKeyRepo{keys: []SigningKey{env, other}}
		require.NoError(t, syncSigningKeys(ctx, repo))

		require.Error(t, newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}).Retire(ctx, env.KID))
		assert.Empty(t, repo.retired)
	})
}

// RetireByKID and MarkCompromised were implemented with zero callers, and the
// seeded security:rotate-keys permission guarded nothing.
func TestKeyRotationService_Lifecycle(t *testing.T) {
	ctx := context.Background()

	t.Run("ListKeys never returns private key material", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{{
			KID: "k1", Algorithm: "RS256", Use: "sig", Status: "active",
			PublicKeyPEM: testPublicKeyPEM(t), PrivateKeyEncrypted: []byte("secret"),
			CreatedAt: nowForTest(),
		}}}
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo})

		keys, err := svc.ListKeys(ctx, 0)
		require.NoError(t, err)
		require.Len(t, keys, 1)

		encoded, err := json.Marshal(keys[0])
		require.NoError(t, err)
		assert.NotContains(t, string(encoded), "secret")
		assert.NotContains(t, string(encoded), "private")
	})

	// Retiring the only active key empties the published key set while tokens are
	// still being issued, so every verification starts failing.
	t.Run("the last active key cannot be retired", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{{KID: "only", Status: "active"}}}
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo})

		require.Error(t, svc.Retire(ctx, "only"))
		assert.Empty(t, repo.retired)
	})

	t.Run("a superseded key can be retired once its tokens have expired", func(t *testing.T) {
		envKeyRow(t, nowForTest())
		newer, _ := signingKeyRow(t, "new", nowForTest().Add(-signingKeyRetentionWindow-signingKeyClockSkew-time.Minute))
		older, _ := signingKeyRow(t, "old", nowForTest().Add(-30*24*time.Hour))
		repo := &fakeSigningKeyRepo{keys: []SigningKey{newer, older}}
		require.NoError(t, syncSigningKeys(ctx, repo))
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo})

		require.NoError(t, svc.Retire(ctx, "old"))
		assert.Equal(t, []string{"old"}, repo.retired)
	})

	// No last-key guard on this path: refusing to disown a KNOWN-compromised key
	// because it is the only one would keep it signing and verifying.
	t.Run("the last key can still be marked compromised", func(t *testing.T) {
		only := envKeyRow(t, nowForTest())
		repo := &fakeSigningKeyRepo{keys: []SigningKey{only}}
		require.NoError(t, syncSigningKeys(ctx, repo))
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo})

		require.NoError(t, svc.MarkCompromised(ctx, only.KID))
		assert.Equal(t, []string{only.KID}, repo.compromised)
	})

	t.Run("rotation without a database handle fails rather than pretending", func(t *testing.T) {
		svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: &fakeSigningKeyRepo{}})
		require.Error(t, svc.Rotate(ctx))
	})
}

func TestOAuthSigningKeyHandler(t *testing.T) {
	t.Run("retiring the last key is a 409, not a 500", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{keys: []SigningKey{{KID: "only", Status: "active"}}}
		h := NewOAuthSigningKeyHandler(newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}))

		r := withChiParam(httptest.NewRequest(http.MethodPost, "/oauth/signing-keys/only/retire", nil), "kid", "only")
		w := httptest.NewRecorder()
		h.Retire(w, r)

		assert.Equal(t, http.StatusConflict, w.Code)
	})

	// ARC-007: a store failure is a server fault, and its driver text stays in the log.
	t.Run("a store failure is a 500 without internal text", func(t *testing.T) {
		repo := &fakeSigningKeyRepo{findErr: errors.New("pq: relation signing_keys does not exist")}
		h := NewOAuthSigningKeyHandler(newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo}))

		r := withChiParam(httptest.NewRequest(http.MethodPost, "/oauth/signing-keys/k1/retire", nil), "kid", "k1")
		w := httptest.NewRecorder()
		h.Retire(w, r)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.NotContains(t, w.Body.String(), "pq:")
	})

	t.Run("a missing kid is a 400", func(t *testing.T) {
		h := NewOAuthSigningKeyHandler(newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: &fakeSigningKeyRepo{}}))
		r := httptest.NewRequest(http.MethodPost, "/oauth/signing-keys//retire", nil)
		w := httptest.NewRecorder()
		h.Retire(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// JWKS is the active rows of signing_keys. It used to append every in-memory
// key as well, which kept publishing a key the table had already disowned.
func TestOAuthDiscoveryHandler_JWKSPublishesActiveRows(t *testing.T) {
	db := envKeyRow(t, nowForTest())
	disowned := db
	disowned.KID, disowned.Status = "disowned", "compromised"
	repo := &fakeSigningKeyRepo{keys: []SigningKey{db, disowned}}

	w := httptest.NewRecorder()
	NewOAuthDiscoveryHandler(newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: repo})).JWKS(w, httptest.NewRequest(http.MethodGet, "/.well-known/jwks.json", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), `"alg"`,
		"one RSA key signs RS256 or PS256 per tenant, so a single alg label is wrong for one of them")

	var doc JWKSResponseDTO
	require.NoError(t, json.NewDecoder(w.Body).Decode(&doc))
	require.Len(t, doc.Keys, 1)
	assert.Equal(t, db.KID, doc.Keys[0].Kid)

	t.Run("the in-memory set is the fallback when the table cannot be read", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewOAuthDiscoveryHandler(newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: &fakeSigningKeyRepo{findErr: errors.New("db down")}})).
			JWKS(w, httptest.NewRequest(http.MethodGet, "/.well-known/jwks.json", nil))
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), jwt.GetAllPublicKeys()[0].KID)
	})
}
