package apperror

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

type sqlStateError string

func (e sqlStateError) Error() string    { return "sql " + string(e) }
func (e sqlStateError) SQLState() string { return string(e) }

func TestOnMiss(t *testing.T) {
	miss := NewNotFound("user")
	down := errors.New("connection refused")
	for name, tc := range map[string]struct {
		err  error
		want Kind
	}{
		"no row":                       {nil, KindNotFound},
		"record not found":             {fmt.Errorf("find: %w", gorm.ErrRecordNotFound), KindNotFound},
		"the id is no uuid":            {sqlStateError("22P02"), KindNotFound},
		"another domain's not found":   {NewNotFound("client"), KindNotFound},
		"the database is down":         {down, KindInternal},
		"a database error":             {sqlStateError("57P01"), KindInternal},
		"an unavailable dependency":    {NewServiceUnavailable("later"), KindUnavailable},
		"an internal error of its own": {NewInternal("x", down), KindInternal},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, Classify(OnMiss(tc.err, miss)).Kind)
		})
	}
	assert.ErrorIs(t, OnMiss(down, miss), down, "the cause is kept for the log")
}
