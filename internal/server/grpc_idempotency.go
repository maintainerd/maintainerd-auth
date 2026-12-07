package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// Idempotent creates (AIP-155, ECO-037). A Create* request that carries a
// request_id is answered once: a repeat by the same principal within
// grpcIdempotencyTTL gets the first response back and creates nothing, so
// core's reconcile loop can retry a create whose response was lost.
const (
	grpcRequestIDField = "request_id"
	grpcIdempotencyTTL = 24 * time.Hour
	// grpcIdempotencyClaimTTL bounds a claim whose holder died mid-call; it
	// outlives the server's own deadline (defaultGRPCTimeout).
	grpcIdempotencyClaimTTL  = 2 * defaultGRPCTimeout
	grpcIdempotencyKeyPrefix = "grpc:idem:"
)

// grpcIdempotencyRecord is what the store keeps per request id. Response is
// the marshalled first response, secrets removed; empty while in flight.
type grpcIdempotencyRecord struct {
	Fingerprint string `json:"fp"`
	Response    []byte `json:"resp,omitempty"`
}

// grpcIdempotencyUnaryInterceptor replays the first response to a repeated
// request_id. It runs after authentication, so only an authorized call is
// remembered, and keys the record by the verified principal, so one caller
// cannot read another's response by guessing its request id.
func grpcIdempotencyUnaryInterceptor(rdb *redis.Client) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		msg, ok := req.(proto.Message)
		if !ok {
			return handler(ctx, req)
		}
		requestID, fingerprint, ok, err := grpcRequestIdentity(msg)
		if err != nil {
			return nil, err
		}
		if !ok {
			return handler(ctx, req)
		}
		if rdb == nil {
			// Failing open would answer "created" twice for one intent.
			return nil, status.Error(codes.FailedPrecondition, "request_id needs the shared store (Redis), which this instance does not have")
		}
		key := grpcIdempotencyKey(middleware.JWTClaimsFromContext(ctx), info.FullMethod, requestID)

		if replay, done, err := grpcIdempotencyLookup(ctx, rdb, key, fingerprint, info.FullMethod); done {
			return replay, err
		}
		return grpcIdempotentCall(ctx, grpcIdempotencySlot{rdb: rdb, key: key, fingerprint: fingerprint, method: info.FullMethod}, req, handler)
	}
}

// grpcIdempotencySlot is one request id's record: where it lives and what it
// must match.
type grpcIdempotencySlot struct {
	rdb                      *redis.Client
	key, fingerprint, method string
}

// grpcIdempotentCall claims the request id, runs the create once, and records
// its response; a call that loses the claim is answered from the record.
func grpcIdempotentCall(ctx context.Context, slot grpcIdempotencySlot, req any, handler grpc.UnaryHandler) (any, error) {
	rdb, key, fingerprint := slot.rdb, slot.key, slot.fingerprint
	claim, err := json.Marshal(grpcIdempotencyRecord{Fingerprint: fingerprint})
	if err != nil {
		return nil, status.Error(codes.Internal, "idempotency record could not be encoded")
	}
	claimed, err := rdb.SetNX(ctx, key, claim, grpcIdempotencyClaimTTL).Result()
	if err != nil {
		return nil, status.Error(codes.Unavailable, "idempotency store unavailable")
	}
	if !claimed {
		// Another call took the key between the lookup and the claim.
		if replay, done, err := grpcIdempotencyLookup(ctx, rdb, key, fingerprint, slot.method); done {
			return replay, err
		}
		return nil, status.Error(codes.Aborted, "a request with this request_id is in progress; retry")
	}

	resp, err := handler(ctx, req)
	if err != nil {
		// A failed create is not remembered: the retry runs again.
		_ = rdb.Del(context.WithoutCancel(ctx), key).Err()
		return resp, err
	}
	grpcIdempotencySave(ctx, rdb, key, fingerprint, resp)
	return resp, nil
}

// grpcRequestIdentity reads the request id and fingerprints the rest of the
// request. ok is false when the message has no request_id or it is empty.
func grpcRequestIdentity(msg proto.Message) (requestID, fingerprint string, ok bool, err error) {
	m := msg.ProtoReflect()
	field := m.Descriptor().Fields().ByName(grpcRequestIDField)
	if field == nil || field.Kind() != protoreflect.StringKind {
		return "", "", false, nil
	}
	requestID = strings.TrimSpace(m.Get(field).String())
	if requestID == "" {
		return "", "", false, nil
	}
	if _, perr := uuid.Parse(requestID); perr != nil {
		return "", "", false, status.Error(codes.InvalidArgument, "request_id must be a UUID")
	}
	body := proto.Clone(msg)
	body.ProtoReflect().Clear(field)
	raw, merr := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if merr != nil {
		return "", "", false, status.Error(codes.InvalidArgument, "the request could not be fingerprinted")
	}
	sum := sha256.Sum256(raw)
	return requestID, hex.EncodeToString(sum[:]), true, nil
}

// grpcIdempotencyKey scopes a request id to the verified caller and method.
func grpcIdempotencyKey(claims *middleware.JWTClaims, method, requestID string) string {
	principal := ""
	if claims != nil {
		principal = strconv.FormatInt(claims.TenantID, 10) + "\x00" + claims.Service + "\x00" + claims.ClientID + "\x00" + claims.Sub
	}
	sum := sha256.Sum256([]byte(principal + "\x00" + method + "\x00" + requestID))
	return grpcIdempotencyKeyPrefix + hex.EncodeToString(sum[:])
}

// grpcIdempotencyLookup answers a request id that is already recorded. done is
// false when nothing is recorded and the call should run.
func grpcIdempotencyLookup(ctx context.Context, rdb *redis.Client, key, fingerprint, method string) (any, bool, error) {
	raw, err := rdb.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, status.Error(codes.Unavailable, "idempotency store unavailable")
	}
	var rec grpcIdempotencyRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, true, status.Error(codes.Internal, "idempotency record is unreadable")
	}
	if rec.Fingerprint != fingerprint {
		return nil, true, status.Error(codes.InvalidArgument, "request_id was already used with a different request")
	}
	if len(rec.Response) == 0 {
		return nil, true, status.Error(codes.Aborted, "a request with this request_id is in progress; retry")
	}
	resp, err := grpcNewResponse(method)
	if err != nil {
		return nil, true, err
	}
	if err := proto.Unmarshal(rec.Response, resp); err != nil {
		return nil, true, status.Error(codes.Internal, "idempotency record is unreadable")
	}
	return resp, true, nil
}

// grpcIdempotencySave records the first response for the replay window,
// without its secrets. A failure to save is not the caller's: the create
// succeeded, and a retry then runs again as if no request id had been sent.
func grpcIdempotencySave(ctx context.Context, rdb *redis.Client, key, fingerprint string, resp any) {
	msg, ok := resp.(proto.Message)
	if !ok {
		return
	}
	stored := proto.Clone(msg)
	grpcRedactSecrets(stored.ProtoReflect())
	raw, err := proto.Marshal(stored)
	if err != nil || len(raw) == 0 {
		_ = rdb.Del(context.WithoutCancel(ctx), key).Err()
		return
	}
	rec, err := json.Marshal(grpcIdempotencyRecord{Fingerprint: fingerprint, Response: raw})
	if err == nil {
		err = rdb.Set(context.WithoutCancel(ctx), key, rec, grpcIdempotencyTTL).Err()
	}
	if err != nil {
		_ = rdb.Del(context.WithoutCancel(ctx), key).Err()
	}
}

// grpcRedactSecrets clears every string field whose name contains "secret",
// at any depth: a replayed CreateClient must not hand out a client secret
// that a shared store kept for a day.
func grpcRedactSecrets(m protoreflect.Message) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.Kind() == protoreflect.StringKind && !fd.IsList() && !fd.IsMap() && strings.Contains(string(fd.Name()), "secret"):
			m.Clear(fd)
		case fd.Kind() == protoreflect.MessageKind && !fd.IsList() && !fd.IsMap():
			grpcRedactSecrets(v.Message())
		case fd.Kind() == protoreflect.MessageKind && fd.IsList():
			for i := 0; i < v.List().Len(); i++ {
				grpcRedactSecrets(v.List().Get(i).Message())
			}
		}
		return true
	})
}

// grpcNewResponse returns an empty response message of method's output type.
func grpcNewResponse(method string) (proto.Message, error) {
	service, name := grpcServiceOfMethod(method), method[strings.LastIndex(method, "/")+1:]
	desc, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(service))
	if err != nil {
		return nil, status.Error(codes.Internal, "unknown service for the replay")
	}
	sd, ok := desc.(protoreflect.ServiceDescriptor)
	if !ok || sd.Methods().ByName(protoreflect.Name(name)) == nil {
		return nil, status.Error(codes.Internal, "unknown method for the replay")
	}
	mt, err := protoregistry.GlobalTypes.FindMessageByName(sd.Methods().ByName(protoreflect.Name(name)).Output().FullName())
	if err != nil {
		return nil, status.Error(codes.Internal, "unknown response type for the replay")
	}
	return mt.New().Interface(), nil
}
