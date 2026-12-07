package server

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// ECO-042: a token from workload identity federation reaches auth's own PDP
// when it was minted for the client itself (aud == client_id, the self
// audience the exchange now allows); one minted for the federation's API is
// that API's credential and is still refused.
func TestGRPCAuth_WorkloadIdentityTokenAudience(t *testing.T) {
	initServerTestJWTKeys(t)
	authorize := grpcMethod(authv1.AuthorizationService_ServiceDesc.ServiceName, "Authorize")
	wifToken := func(t *testing.T, audience string) context.Context {
		t.Helper()
		token, err := jwt.GenerateAccessTokenWithOptions("storage-ci", "", "https://auth.example.com", audience, "storage-ci", "wif:fed",
			&jwt.AccessTokenOptions{Service: "storage", SubjectType: "service", AMR: []string{"wif"}})
		require.NoError(t, err)
		return metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+token))
	}

	t.Run("the self audience reaches Authorize", func(t *testing.T) {
		ctx, err := authenticateAndAuthorizeGRPC(wifToken(t, "storage-ci"), &Application{}, newGRPCLimiter(5, time.Minute), authorize)
		require.NoError(t, err)
		assert.NotNil(t, ctx)
	})
	t.Run("the API audience is refused", func(t *testing.T) {
		_, err := authenticateAndAuthorizeGRPC(wifToken(t, "https://storage.platform.example/api"), &Application{}, newGRPCLimiter(5, time.Minute), authorize)
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
	})
}
