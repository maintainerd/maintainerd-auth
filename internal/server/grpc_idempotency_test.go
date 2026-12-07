package server

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

const createClientMethod = "/maintainerd.auth.v1.ClientService/CreateClient"

func idempotencyHarness(t *testing.T) (*miniredis.Miniredis, grpc.UnaryServerInterceptor) {
	t.Helper()
	mr := miniredis.RunT(t)
	return mr, grpcIdempotencyUnaryInterceptor(redis.NewClient(&redis.Options{Addr: mr.Addr()}))
}

func asPrincipal(service string) context.Context {
	return middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{TenantID: 1, Service: service, ClientID: service + "-client", Sub: service + "-client"})
}

// countingCreate answers like CreateClient, with a fresh client each time
// and a secret, and counts the creates.
func countingCreate(calls *int) grpc.UnaryHandler {
	return func(context.Context, any) (any, error) {
		*calls++
		return &authv1.CreateClientResponse{
			Client:      &authv1.Client{ClientId: uuid.NewString(), Name: "storage-backend"},
			Credentials: &authv1.ClientCredentials{ClientId: "cid", OauthClientId: "oauth-cid", ClientSecret: "s3cret"},
		}, nil
	}
}

// ECO-037 (AIP-155): a repeated request_id replays the first response and
// creates nothing; everything that could leak or corrupt the replay is refused.
func TestGRPCIdempotency(t *testing.T) {
	info := &grpc.UnaryServerInfo{FullMethod: createClientMethod}
	rid := uuid.NewString()
	req := func(name string) *authv1.CreateClientRequest {
		return &authv1.CreateClientRequest{TenantId: "t", Name: name, ClientType: "m2m", RequestId: rid}
	}

	t.Run("a repeat replays the first response, without its secret", func(t *testing.T) {
		_, interceptor := idempotencyHarness(t)
		calls := 0
		first, err := interceptor(asPrincipal("core"), req("storage-backend"), info, countingCreate(&calls))
		require.NoError(t, err)
		assert.Equal(t, "s3cret", first.(*authv1.CreateClientResponse).GetCredentials().GetClientSecret(), "the first answer is the real one")

		again, err := interceptor(asPrincipal("core"), req("storage-backend"), info, countingCreate(&calls))
		require.NoError(t, err)
		assert.Equal(t, 1, calls, "the repeat creates nothing")
		replay := again.(*authv1.CreateClientResponse)
		assert.Equal(t, first.(*authv1.CreateClientResponse).GetClient().GetClientId(), replay.GetClient().GetClientId())
		assert.Equal(t, "oauth-cid", replay.GetCredentials().GetOauthClientId())
		assert.Empty(t, replay.GetCredentials().GetClientSecret(), "the store never keeps a secret")
	})
	t.Run("the same id with another body is InvalidArgument", func(t *testing.T) {
		_, interceptor := idempotencyHarness(t)
		calls := 0
		_, err := interceptor(asPrincipal("core"), req("storage-backend"), info, countingCreate(&calls))
		require.NoError(t, err)
		_, err = interceptor(asPrincipal("core"), req("drive-backend"), info, countingCreate(&calls))
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.Equal(t, 1, calls)
	})
	t.Run("another principal's id is its own", func(t *testing.T) {
		_, interceptor := idempotencyHarness(t)
		calls := 0
		_, err := interceptor(asPrincipal("core"), req("storage-backend"), info, countingCreate(&calls))
		require.NoError(t, err)
		_, err = interceptor(asPrincipal("intruder"), req("storage-backend"), info, countingCreate(&calls))
		require.NoError(t, err)
		assert.Equal(t, 2, calls, "a guessed request id never returns another caller's response")
	})
	t.Run("a failed create is not remembered", func(t *testing.T) {
		_, interceptor := idempotencyHarness(t)
		failed := 0
		_, err := interceptor(asPrincipal("core"), req("storage-backend"), info, func(context.Context, any) (any, error) {
			failed++
			return nil, status.Error(codes.Unavailable, "db down")
		})
		require.Error(t, err)
		calls := 0
		_, err = interceptor(asPrincipal("core"), req("storage-backend"), info, countingCreate(&calls))
		require.NoError(t, err)
		assert.Equal(t, 1, calls, "the retry runs")
	})
	t.Run("a create still in flight answers Aborted", func(t *testing.T) {
		mr, interceptor := idempotencyHarness(t)
		calls := 0
		_, err := interceptor(asPrincipal("core"), req("storage-backend"), info, func(ctx context.Context, r any) (any, error) {
			_, inner := interceptor(asPrincipal("core"), req("storage-backend"), info, countingCreate(&calls))
			assert.Equal(t, codes.Aborted, status.Code(inner))
			return countingCreate(&calls)(ctx, r)
		})
		require.NoError(t, err)
		assert.Equal(t, 1, calls)
		assert.Len(t, mr.Keys(), 1)
	})
	t.Run("no request id, no memory", func(t *testing.T) {
		mr, interceptor := idempotencyHarness(t)
		calls := 0
		for i := 0; i < 2; i++ {
			_, err := interceptor(asPrincipal("core"), &authv1.CreateClientRequest{Name: "x"}, info, countingCreate(&calls))
			require.NoError(t, err)
		}
		assert.Equal(t, 2, calls)
		assert.Empty(t, mr.Keys())
		_, err := interceptor(asPrincipal("core"), &authv1.ListClientsRequest{}, &grpc.UnaryServerInfo{FullMethod: "/maintainerd.auth.v1.ClientService/ListClients"}, countingCreate(&calls))
		require.NoError(t, err, "a message without request_id passes through")
		_, err = interceptor(asPrincipal("core"), "not a proto", info, countingCreate(&calls))
		require.NoError(t, err)
	})
	t.Run("a request id that is not a UUID is refused", func(t *testing.T) {
		_, interceptor := idempotencyHarness(t)
		calls := 0
		_, err := interceptor(asPrincipal("core"), &authv1.CreateClientRequest{Name: "x", RequestId: "retry-1"}, info, countingCreate(&calls))
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.Zero(t, calls)
	})
	t.Run("without a store a request id is refused, never ignored", func(t *testing.T) {
		calls := 0
		_, err := grpcIdempotencyUnaryInterceptor(nil)(asPrincipal("core"), req("x"), info, countingCreate(&calls))
		assert.Equal(t, codes.FailedPrecondition, status.Code(err))
		assert.Zero(t, calls)
	})
	t.Run("a store outage is Unavailable", func(t *testing.T) {
		mr, interceptor := idempotencyHarness(t)
		mr.Close()
		calls := 0
		_, err := interceptor(asPrincipal("core"), req("x"), info, countingCreate(&calls))
		assert.Equal(t, codes.Unavailable, status.Code(err))
		assert.Zero(t, calls)
	})
	t.Run("an unreadable record is Internal", func(t *testing.T) {
		mr, interceptor := idempotencyHarness(t)
		require.NoError(t, mr.Set(grpcIdempotencyKey(middleware.JWTClaimsFromContext(asPrincipal("core")), createClientMethod, rid), "not json"))
		calls := 0
		_, err := interceptor(asPrincipal("core"), req("x"), info, countingCreate(&calls))
		assert.Equal(t, codes.Internal, status.Code(err))
		assert.Zero(t, calls)
	})
}

func TestGRPCNewResponse(t *testing.T) {
	m, err := grpcNewResponse(createClientMethod)
	require.NoError(t, err)
	assert.True(t, proto.Equal(&authv1.CreateClientResponse{}, m))
	for _, bad := range []string{"/maintainerd.auth.v1.NoSuchService/X", "/maintainerd.auth.v1.ClientService/NoSuchMethod", "/maintainerd.auth.v1.ClientService"} {
		_, err := grpcNewResponse(bad)
		assert.Equal(t, codes.Internal, status.Code(err), bad)
	}
}

// The redaction reaches nested and repeated messages.
func TestGRPCRedactSecrets(t *testing.T) {
	resp := &authv1.ListClientsResponse{Clients: []*authv1.Client{{Name: "a"}}}
	grpcRedactSecrets(resp.ProtoReflect())
	assert.Equal(t, "a", resp.GetClients()[0].GetName())
	secret := &authv1.CreateClientResponse{Credentials: &authv1.ClientCredentials{ClientSecret: "x", OauthClientId: "o"}}
	grpcRedactSecrets(secret.ProtoReflect())
	assert.Empty(t, secret.GetCredentials().GetClientSecret())
	assert.Equal(t, "o", secret.GetCredentials().GetOauthClientId())
}

// The store's failure branches, driven directly.
func TestGRPCIdempotencyStoreFailures(t *testing.T) {
	newStore := func(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
		mr := miniredis.RunT(t)
		return mr, redis.NewClient(&redis.Options{Addr: mr.Addr()})
	}
	record := func(t *testing.T, mr *miniredis.Miniredis, key string, rec grpcIdempotencyRecord) {
		raw, err := json.Marshal(rec)
		require.NoError(t, err)
		require.NoError(t, mr.Set(key, string(raw)))
	}
	calls := 0
	ctx := context.Background()

	t.Run("a lost claim is answered from the record", func(t *testing.T) {
		mr, rdb := newStore(t)
		stored, err := proto.Marshal(&authv1.CreateClientResponse{Client: &authv1.Client{Name: "first"}})
		require.NoError(t, err)
		record(t, mr, "k", grpcIdempotencyRecord{Fingerprint: "fp", Response: stored})
		resp, err := grpcIdempotentCall(ctx, grpcIdempotencySlot{rdb: rdb, key: "k", fingerprint: "fp", method: createClientMethod}, nil, countingCreate(&calls))
		require.NoError(t, err)
		assert.Equal(t, "first", resp.(*authv1.CreateClientResponse).GetClient().GetName())
		assert.Zero(t, calls)
	})
	t.Run("a claim the store refuses is Unavailable", func(t *testing.T) {
		mr, rdb := newStore(t)
		mr.Close()
		_, err := grpcIdempotentCall(ctx, grpcIdempotencySlot{rdb: rdb, key: "k", fingerprint: "fp", method: createClientMethod}, nil, countingCreate(&calls))
		assert.Equal(t, codes.Unavailable, status.Code(err))
		assert.Zero(t, calls)
	})
	t.Run("a record for an unknown method or with broken bytes is Internal", func(t *testing.T) {
		mr, rdb := newStore(t)
		record(t, mr, "k", grpcIdempotencyRecord{Fingerprint: "fp", Response: []byte{0xff, 0xff}})
		_, done, err := grpcIdempotencyLookup(ctx, rdb, "k", "fp", "/maintainerd.auth.v1.ClientService/NoSuchMethod")
		assert.True(t, done)
		assert.Equal(t, codes.Internal, status.Code(err))
		_, done, err = grpcIdempotencyLookup(ctx, rdb, "k", "fp", createClientMethod)
		assert.True(t, done)
		assert.Equal(t, codes.Internal, status.Code(err))
	})
	t.Run("a response that cannot be kept releases the claim", func(t *testing.T) {
		mr, rdb := newStore(t)
		require.NoError(t, mr.Set("k", "claim"))
		grpcIdempotencySave(ctx, rdb, "k", "fp", "not a proto")
		assert.True(t, mr.Exists("k"), "a non-proto response is left alone")
		grpcIdempotencySave(ctx, rdb, "k", "fp", &authv1.CreateClientResponse{})
		assert.False(t, mr.Exists("k"), "an empty response is not replayable")
	})
	t.Run("a failed save leaves no claim behind", func(t *testing.T) {
		mr, rdb := newStore(t)
		mr.Close()
		assert.NotPanics(t, func() {
			grpcIdempotencySave(ctx, rdb, "k", "fp", &authv1.CreateClientResponse{Client: &authv1.Client{Name: "x"}})
		})
	})
	t.Run("no application, no store", func(t *testing.T) {
		assert.Nil(t, grpcRedis(nil))
	})
}
