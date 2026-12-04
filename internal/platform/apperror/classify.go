package apperror

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Kind is the transport-neutral class of an error. [Classify] is the one table
// that decides it; the REST and gRPC mappers only translate a Kind, so the two
// transports cannot disagree about what an error is.
type Kind int

const (
	KindInternal Kind = iota
	KindNotFound
	KindConflict
	KindForbidden
	KindUnauthorized
	KindValidation
	KindUnavailable
	KindTooManyRequests
)

// Classified is an error reduced to what a client may see.
type Classified struct {
	Kind Kind
	// Message is safe to send to a client. It is empty for KindInternal: each
	// transport answers with its own generic text and logs the cause.
	Message string
	// Code is the stable machine-readable code, when the error carries one.
	Code string
	// RetryAfter is the backoff hint of a throttled error (zero when unknown).
	RetryAfter time.Duration
}

// Classify maps any error to its Kind and public message.
func Classify(err error) Classified {
	var notFound *NotFoundError
	var conflict *ConflictError
	var forbidden *ForbiddenError
	var unauthorized *UnauthorizedError
	var validation *ValidationError
	var unavailable *ServiceUnavailableError
	var throttled *TooManyRequestsError

	switch {
	case errors.As(err, &notFound):
		return Classified{Kind: KindNotFound, Message: notFound.Error()}
	case errors.As(err, &conflict):
		return Classified{Kind: KindConflict, Message: conflict.Error(), Code: conflict.Code}
	case errors.As(err, &forbidden):
		return Classified{Kind: KindForbidden, Message: forbidden.Error()}
	case errors.As(err, &unauthorized):
		return Classified{Kind: KindUnauthorized, Message: unauthorized.Error(), Code: unauthorized.Code}
	case errors.As(err, &validation):
		return Classified{Kind: KindValidation, Message: validation.Error()}
	// Before the throttle: a limiter outage is the service's fault, and a
	// throttle answer would blame the caller's rate for it.
	case errors.As(err, &unavailable):
		return Classified{Kind: KindUnavailable, Message: unavailable.Error()}
	case errors.As(err, &throttled):
		return Classified{Kind: KindTooManyRequests, Message: throttled.Error(), RetryAfter: throttled.RetryAfter}
	// The gorm sentinels come before the internal fallback because services wrap
	// driver errors in an InternalError, which unwraps to them. A unique index
	// is the backstop for the race a uniqueness pre-check cannot close.
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return Classified{Kind: KindConflict, Message: "A record with these values already exists"}
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return Classified{Kind: KindValidation, Message: "A referenced record does not exist"}
	}
	return Classified{Kind: KindInternal}
}
