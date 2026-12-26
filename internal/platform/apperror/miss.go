package apperror

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// sqlStateInvalidText is Postgres's invalid_text_representation: the caller's
// value is not a UUID or number at all, so it names nothing.
const sqlStateInvalidText = "22P02"

// OnMiss is the error for a lookup that yielded nothing usable: miss when the
// lookup itself worked, an internal error when it failed. A failed lookup must
// not read as "it does not exist" (the caller may create it again) or as "sign
// in again" (PLT-054).
//
//	user, err := repo.FindByUUID(ctx, id)
//	if err != nil || user == nil {
//		return apperror.OnMiss(err, apperror.NewNotFound("user"))
//	}
func OnMiss(err, miss error) error {
	if err == nil || errors.Is(err, gorm.ErrRecordNotFound) {
		return miss
	}
	var pg interface{ SQLState() string }
	if errors.As(err, &pg) && pg.SQLState() == sqlStateInvalidText {
		return miss
	}
	kind := Classify(err).Kind
	if kind == KindInternal {
		return NewInternal("lookup failed", err)
	}
	if kind == KindUnavailable || kind == KindTooManyRequests {
		return err
	}
	return miss
}

// ErrGone is a write whose row is gone: someone else deleted it after the
// caller read it. It answers "not found", not 500 (PLT-060).
var ErrGone = fmt.Errorf("the record no longer exists: %w", gorm.ErrRecordNotFound)
