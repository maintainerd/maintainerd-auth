package tenancy

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestScope(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		assert.Nil(t, FromContext(context.Background()))
	})
	t.Run("stored", func(t *testing.T) {
		s := &Scope{TenantID: 7, ActorTenant: 7}
		assert.Equal(t, s, FromContext(With(context.Background(), s)))
	})
	t.Run("nil clears an earlier scope", func(t *testing.T) {
		ctx := With(context.Background(), &Scope{TenantID: 7})
		assert.Nil(t, FromContext(With(ctx, nil)))
	})
}
