package apperror

import (
	"errors"
	"log/slog"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

const grpcErrorDomain = "maintainerd.auth"

func ToGRPCError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}

	code, message, reason := classifyGRPCError(err)
	st := status.New(code, message)
	info := &errdetails.ErrorInfo{Reason: reason, Domain: grpcErrorDomain}
	var conflictErr *ConflictError
	if errors.As(err, &conflictErr) && conflictErr.ExistingID != "" {
		info.Metadata = map[string]string{"existing_id": conflictErr.ExistingID}
	}
	stWithDetails, detailsErr := st.WithDetails(info)
	if detailsErr == nil {
		st = stWithDetails
	}

	var validationErr *ValidationError
	if errors.As(err, &validationErr) {
		if detailed, detailsErr := st.WithDetails(&errdetails.BadRequest{
			FieldViolations: []*errdetails.BadRequest_FieldViolation{
				{Field: "request", Description: validationErr.Error()},
			},
		}); detailsErr == nil {
			st = detailed
		}
	}

	// RetryInfo is the gRPC equivalent of the Retry-After header, and the only
	// way a throttled gRPC caller learns the backoff instead of guessing one.
	var throttledErr *TooManyRequestsError
	if errors.As(err, &throttledErr) && throttledErr.RetryAfter > 0 {
		if detailed, detailsErr := st.WithDetails(&errdetails.RetryInfo{
			RetryDelay: durationpb.New(throttledErr.RetryAfter),
		}); detailsErr == nil {
			st = detailed
		}
	}

	return st.Err()
}

// grpcCodes translates a Kind; the Kind itself comes from Classify, shared
// with the REST mapper.
var grpcCodes = map[Kind]struct {
	code   codes.Code
	reason string
}{
	KindNotFound:        {codes.NotFound, "NOT_FOUND"},
	KindConflict:        {codes.AlreadyExists, "CONFLICT"},
	KindForbidden:       {codes.PermissionDenied, "FORBIDDEN"},
	KindUnauthorized:    {codes.Unauthenticated, "UNAUTHORIZED"},
	KindValidation:      {codes.InvalidArgument, "VALIDATION"},
	KindUnavailable:     {codes.Unavailable, "SERVICE_UNAVAILABLE"},
	KindTooManyRequests: {codes.ResourceExhausted, "TOO_MANY_REQUESTS"},
	KindInternal:        {codes.Internal, "INTERNAL"},
}

func classifyGRPCError(err error) (codes.Code, string, string) {
	c := Classify(err)
	m := grpcCodes[c.Kind]
	if c.Kind == KindInternal {
		// The cause (driver error, wrap reason) is for the server log only; the
		// caller gets the generic text, as over REST.
		slog.Error("internal service error", "error", err.Error())
		return m.code, "internal server error", m.reason
	}
	return m.code, c.Message, m.reason
}
