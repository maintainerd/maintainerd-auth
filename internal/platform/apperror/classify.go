package apperror

import (
	"errors"
	"strings"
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
	var oauthErr *OAuthError

	switch {
	case errors.As(err, &notFound):
		return Classified{Kind: KindNotFound, Message: notFound.Error()}
	case errors.As(err, &conflict):
		return Classified{Kind: KindConflict, Message: conflict.Error(), Code: conflict.Code}
	case errors.As(err, &forbidden):
		return Classified{Kind: KindForbidden, Message: forbidden.Error(), Code: forbidden.Code}
	case errors.As(err, &unauthorized):
		return Classified{Kind: KindUnauthorized, Message: unauthorized.Error(), Code: unauthorized.Code}
	case errors.As(err, &validation):
		return Classified{Kind: KindValidation, Message: validation.Error()}
	// Before the throttle: a limiter outage is the service's fault, and a
	// throttle answer would blame the caller's rate for it.
	case errors.As(err, &unavailable):
		return Classified{Kind: KindUnavailable, Message: unavailable.Error()}
	case errors.As(err, &throttled):
		return Classified{Kind: KindTooManyRequests, Message: throttled.Error(), Code: throttled.Code, RetryAfter: throttled.RetryAfter}
	// An OAuth protocol error keeps the class its HTTP status gives it, so a
	// gRPC twin of an OAuth endpoint answers like the REST one (ARC-006).
	case errors.As(err, &oauthErr) && oauthErr.StatusCode < 500:
		return Classified{Kind: oauthKind(oauthErr.StatusCode), Message: oauthErr.Error(), Code: oauthErr.Code}
	case errors.As(err, &oauthErr) && oauthErr.StatusCode == 503:
		return Classified{Kind: KindUnavailable, Message: oauthErr.Error(), Code: oauthErr.Code}
	// The gorm sentinels come before the internal fallback because services wrap
	// driver errors in an InternalError, which unwraps to them. A unique index
	// is the backstop for the race a uniqueness pre-check cannot close.
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return Classified{Kind: KindConflict, Message: "A record with these values already exists"}
	// Only this miss: a plain gorm.ErrRecordNotFound that got here is a lookup
	// nobody handled, which is the server's fault.
	case errors.Is(err, ErrGone):
		return Classified{Kind: KindNotFound, Message: "The record no longer exists"}
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return Classified{Kind: KindValidation, Message: "A referenced record does not exist"}
	}
	return classifyRefusedValue(err)
}

// classifyRefusedValue covers what the database refuses to store. That is the
// caller's value, whatever form let it pass: a NUL character, which no text
// column can hold, answered 500 (PLT-066).
func classifyRefusedValue(err error) Classified {
	var refused interface{ SQLState() string }
	if errors.As(err, &refused) {
		switch refused.SQLState() {
		case "22021", "22P05":
			return Classified{Kind: KindValidation, Message: "The text contains a character that cannot be stored"}
		case "22001":
			return Classified{Kind: KindValidation, Message: "A value is too long"}
		case "22003":
			return Classified{Kind: KindValidation, Message: "A number is out of range"}
		}
	}
	// The driver refuses a number the column cannot hold before it is sent, with
	// a plain error that has no code.
	if m := err.Error(); strings.Contains(m, "greater than maximum value for int") || strings.Contains(m, "less than minimum value for int") {
		return Classified{Kind: KindValidation, Message: "A number is out of range"}
	}
	return Classified{Kind: KindInternal}
}

func oauthKind(httpStatus int) Kind {
	switch httpStatus {
	case 401:
		return KindUnauthorized
	case 403:
		return KindForbidden
	case 404:
		return KindNotFound
	case 409:
		return KindConflict
	case 429:
		return KindTooManyRequests
	}
	return KindValidation
}
