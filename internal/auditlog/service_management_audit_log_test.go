package auditlog

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

type captureLogger struct {
	got []LogEntry
	err error
}

func (c *captureLogger) Log(_ context.Context, e LogEntry) error {
	c.got = append(c.got, e)
	return c.err
}

// ARC-002: every handler records through Record.
func TestRecord(t *testing.T) {
	r := httptest.NewRequest("POST", "/x", nil)
	actor := int64(5)
	id := uuid.New()

	t.Run("passes every field to the logger", func(t *testing.T) {
		l := &captureLogger{}
		Record(r, l, 3, &actor, "role.create", "role", "r1", &id, `{"a":1}`, "success")
		assert.Equal(t, []LogEntry{{
			TenantID: 3, ActorUserID: &actor, Action: "role.create", ResourceType: "role",
			ResourceID: "r1", ResourceUUID: &id, Changes: `{"a":1}`, Outcome: "success",
		}}, l.got)
	})
	t.Run("a nil logger records nothing", func(t *testing.T) {
		assert.NotPanics(t, func() { Record(r, nil, 3, nil, "a", "b", "c", nil, "", "") })
	})
	t.Run("a failed write does not panic", func(t *testing.T) {
		l := &captureLogger{err: errors.New("db")}
		Record(r, l, 3, nil, "a", "b", "c", nil, "", "")
		assert.Len(t, l.got, 1)
	})
}
