//go:build integration

package integration_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/maintainerd/maintainerd-auth/internal/app"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/server"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// publicJWKS is the JWKS of a fresh RSA key, as core sends for its control
// client (private_key_jwt: core keeps the private half).
func publicJWKS(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	b64 := base64.RawURLEncoding.EncodeToString
	out, err := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "core-control",
		"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
	}}})
	require.NoError(t, err)
	return string(out)
}

// TestSetupService_ContractOverGRPC (TST-021 case 2, auth side): core's
// provisioning sequence (internal/setup/orchestrator.go in core) against the
// real SetupService over gRPC, on a fresh instance with its own database:
// bootstrap-token gate, tenant, control service + policy, control client,
// admin last; the control registrations are idempotent on a re-run; once
// CreateAdmin activates the system tenant every provisioning call is refused
// and writes nothing.
func TestSetupService_ContractOverGRPC(t *testing.T) {
	db := freshDatabase(t)
	a, err := app.NewApp(context.Background(), db, env.Redis)
	require.NoError(t, err)
	prevToken := config.SetupBootstrapToken
	config.SetupBootstrapToken = "tst021-bootstrap-" + fmt.Sprint(time.Now().UnixNano())
	t.Cleanup(func() { config.SetupBootstrapToken = prevToken })
	setupClient := authv1.NewSetupServiceClient(grpcConnTo(t, a.ServerApplication()))
	ctx := metadata.AppendToOutgoingContext(context.Background(), "x-setup-token", config.SetupBootstrapToken)
	count := func(sql string) int64 {
		var n int64
		require.NoError(t, db.Raw(sql).Scan(&n).Error)
		return n
	}

	t.Run("the bootstrap token gates the surface", func(t *testing.T) {
		_, err := setupClient.GetSetupStatus(context.Background(), &authv1.GetSetupStatusRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
		wrong := metadata.AppendToOutgoingContext(context.Background(), "x-setup-token", "not-the-token")
		_, err = setupClient.CreateTenant(wrong, &authv1.CreateTenantRequest{Name: "intruder", DisplayName: "Intruder"})
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
		assert.Zero(t, count(`SELECT count(*) FROM tenants`))
	})

	st, err := setupClient.GetSetupStatus(ctx, &authv1.GetSetupStatusRequest{})
	require.NoError(t, err)
	require.False(t, st.GetIsTenantSetup())

	tenant, err := setupClient.CreateTenant(ctx, &authv1.CreateTenantRequest{Name: "maintainerd", DisplayName: "Maintainerd", Description: "Maintainerd system tenant"})
	require.NoError(t, err)
	require.NotEmpty(t, tenant.GetTenantId())

	register := func() *authv1.RegisterControlServiceResponse {
		rc, err := setupClient.RegisterControlService(ctx, &authv1.RegisterControlServiceRequest{
			Name: "core", DisplayName: "Maintainerd Core", Description: "Maintainerd control plane", Version: "v1"})
		require.NoError(t, err)
		return rc
	}
	rc := register()
	require.NotEmpty(t, rc.GetServiceId())
	require.NotEmpty(t, rc.GetPolicyId())
	jwks := publicJWKS(t)
	ensureClient := func() *authv1.EnsureControlClientResponse {
		cc, err := setupClient.EnsureControlClient(ctx, &authv1.EnsureControlClientRequest{
			Name: "core-control", DisplayName: "Maintainerd Core Control Client", ServiceName: "core", Jwks: jwks})
		require.NoError(t, err)
		return cc
	}
	cc := ensureClient()
	require.NotEmpty(t, cc.GetOauthClientId())
	assert.Equal(t, "private_key_jwt", cc.GetTokenEndpointAuthMethod())

	t.Run("control registrations are idempotent", func(t *testing.T) {
		again := register()
		assert.True(t, again.GetAlreadyExisted())
		assert.Equal(t, rc.GetServiceId(), again.GetServiceId())
		assert.Equal(t, rc.GetPolicyId(), again.GetPolicyId())
		ccAgain := ensureClient()
		assert.True(t, ccAgain.GetAlreadyExisted())
		assert.Equal(t, cc.GetOauthClientId(), ccAgain.GetOauthClientId())
		assert.Equal(t, int64(1), count(`SELECT count(*) FROM services WHERE name = 'core'`))
	})

	admin, err := setupClient.CreateAdmin(ctx, &authv1.CreateAdminRequest{
		Username: "root-admin", Fullname: "Root Admin", Email: "root-admin@integration.test", Password: "Integration-Harness-Pass-9!"})
	require.NoError(t, err)
	require.NotEmpty(t, admin.GetUserId())

	t.Run("the provisioned instance", func(t *testing.T) {
		assert.Equal(t, int64(1), count(`SELECT count(*) FROM tenants WHERE is_system AND status = 'active'`), "CreateAdmin activates the system tenant")
		assert.Equal(t, int64(1), count(`SELECT count(*) FROM service_policies sp JOIN services s ON s.service_id = sp.service_id WHERE s.name = 'core'`), "the control policy is attached to core")
		// IAM-028: with no actions requested, core's policy is MRN-scoped and denies
		// destruction and secrets; nothing is granted on "*".
		var document string
		require.NoError(t, db.Raw(`SELECT p.document::text FROM policies p JOIN service_policies sp ON sp.policy_id = p.policy_id JOIN services s ON s.service_id = sp.service_id WHERE s.name = 'core'`).Scan(&document).Error)
		want, err := json.Marshal(seeder.DefaultControlPolicy("maintainerd"))
		require.NoError(t, err)
		assert.JSONEq(t, string(want), document)
		var c struct {
			Method string
			JWKS   string
		}
		require.NoError(t, db.Raw(`SELECT token_endpoint_auth_method AS method, coalesce(jwks::text, '') AS jwks FROM clients WHERE identifier = ?`, cc.GetOauthClientId()).Scan(&c).Error)
		assert.Equal(t, "private_key_jwt", c.Method)
		assert.Contains(t, c.JWKS, "core-control", "the control client verifies against core's JWKS")
		assert.Equal(t, int64(1), count(`SELECT count(*) FROM users WHERE username = 'root-admin'`))
	})

	t.Run("after setup every provisioning call is refused", func(t *testing.T) {
		tenants, services, clients, users := count(`SELECT count(*) FROM tenants`), count(`SELECT count(*) FROM services`), count(`SELECT count(*) FROM clients`), count(`SELECT count(*) FROM users`)
		_, err := setupClient.CreateTenant(ctx, &authv1.CreateTenantRequest{Name: "second", DisplayName: "Second"})
		assert.Error(t, err)
		_, err = setupClient.CreateAdmin(ctx, &authv1.CreateAdminRequest{Username: "late", Email: "late@integration.test", Password: "Integration-Harness-Pass-9!"})
		assert.Error(t, err)
		_, err = setupClient.RegisterControlService(ctx, &authv1.RegisterControlServiceRequest{Name: "rogue", DisplayName: "Rogue", Version: "v1"})
		assert.Error(t, err)
		_, err = setupClient.EnsureControlClient(ctx, &authv1.EnsureControlClientRequest{Name: "rogue-control", DisplayName: "Rogue", ServiceName: "core", Jwks: publicJWKS(t)})
		assert.Error(t, err)
		assert.Equal(t, []int64{tenants, services, clients, users},
			[]int64{count(`SELECT count(*) FROM tenants`), count(`SELECT count(*) FROM services`), count(`SELECT count(*) FROM clients`), count(`SELECT count(*) FROM users`)},
			"a refused call writes nothing")
		st, err := setupClient.GetSetupStatus(ctx, &authv1.GetSetupStatusRequest{})
		require.NoError(t, err)
		assert.True(t, st.GetIsTenantSetup())
		assert.True(t, st.GetIsAdminSetup())
	})
}

// testCA is a throwaway certificate authority for an mTLS listener.
type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func newTestCA(t *testing.T, name string) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return testCA{cert, key}
}

// issue signs a leaf for cn; a server leaf is valid for 127.0.0.1.
func (ca testCA) issue(t *testing.T, cn string, serverLeaf bool) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: cn},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	if serverLeaf {
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tmpl.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	require.NoError(t, err)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func certThumbprint(c tls.Certificate) string {
	sum := sha256.Sum256(c.Certificate[0])
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// TestGRPCCertBinding_RealTLSListener (TST-021 case 9, auth side): over a real
// TCP listener with mutual TLS, a token bound (RFC 8705) to one client
// certificate is accepted only on a connection presenting that certificate.
// Another certificate from the same CA is refused as Unauthenticated, and a
// certificate from another CA never completes the handshake.
func TestGRPCCertBinding_RealTLSListener(t *testing.T) {
	p := newTenantPair(t, "mtls")
	asSystemControlPlane(t)
	principal := newServicePrincipal(t, p.opA, p.idA, p.uuidA, p.slugA)

	ca := newTestCA(t, "deployment CA")
	bound, other := ca.issue(t, "core", false), ca.issue(t, "another workload", false)
	stranger := newTestCA(t, "someone else's CA").issue(t, "core", false)

	// The client the token names is bound to `bound`'s thumbprint through the API.
	code, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/clients", p.opA, map[string]any{
		"name": "mtls-core", "display_name": "mTLS core", "client_type": "m2m", "domain": "mtls.external.test", "status": "active",
		"config": map[string]any{"grant_types": []string{"client_credentials"}, "token_endpoint_auth_method": "client_secret_basic",
			"allowed_scopes": []string{"svc:read"}, "mtls_bound_cert_thumbprint": certThumbprint(bound)},
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, code, string(body))
	var created struct {
		Client struct {
			Identifier string `json:"identifier"`
		} `json:"client"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &created))
	principal.clientID = created.Client.Identifier
	token := principal.token(t, "")

	pool := x509.NewCertPool()
	pool.AddCert(ca.cert)
	srvCert := ca.issue(t, "auth", true)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	s := server.NewTestGRPCServer(env.App.ServerApplication(), grpc.Creds(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{srvCert}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS12,
	})))
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)

	call := func(t *testing.T, cert tls.Certificate) error {
		t.Helper()
		conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			RootCAs: pool, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12,
		})))
		require.NoError(t, err)
		defer conn.Close()
		ctx, cancel := context.WithTimeout(withBearer(context.Background(), token), 10*time.Second)
		defer cancel()
		_, err = authv1.NewRoleServiceClient(conn).ListRoles(ctx, &authv1.ListRolesRequest{TenantId: p.uuidA})
		return err
	}

	t.Run("the bound certificate", func(t *testing.T) {
		require.NoError(t, call(t, bound))
	})
	t.Run("another certificate of the same CA", func(t *testing.T) {
		err := call(t, other)
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%v", err)
		assert.Contains(t, err.Error(), "different client certificate")
	})
	t.Run("a certificate of another CA", func(t *testing.T) {
		err := call(t, stranger)
		require.Error(t, err)
		assert.Equal(t, codes.Unavailable, status.Code(err), "the handshake fails before any RPC: %v", err)
		assert.False(t, strings.Contains(err.Error(), "different client certificate"))
	})
}
