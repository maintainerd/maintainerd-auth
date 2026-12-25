//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestAuthEvents_TotalStopsAtTheCap (C-MON-15, DAT-025, DAT-027): past 10,000
// matching events the list answers total 10,000 and total_is_estimate, which
// the pager shows as "10,000+". The rows go straight into the table: the API
// cannot make that many within its rate limit.
func TestAuthEvents_TotalStopsAtTheCap(t *testing.T) {
	admin, op := operator(t)
	const eventType = "test.list_cap"
	t.Cleanup(func() {
		assert.NoError(t, env.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec(`SET LOCAL maintainerd.allow_auth_event_delete = 'retention'`).Error; err != nil {
				return err
			}
			return tx.Exec(`DELETE FROM auth_events WHERE event_type = ?`, eventType).Error
		}))
	})
	seed := func(n int) {
		require.NoError(t, env.DB.Exec(`INSERT INTO auth_events (auth_event_uuid, tenant_id, category, event_type, severity, result)
			SELECT gen_random_uuid(), ?, 'SYSTEM', ?, 'INFO', 'success' FROM generate_series(1, ?)`, admin.TenantID, eventType, n).Error)
	}
	list := func() (total int64, estimate bool) {
		status, raw, err := harness.Do(http.MethodGet, env.Internal.URL+"/api/v1/auth-events?include_total=true&limit=10&event_type="+eventType, op, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(raw))
		var page struct {
			Total           int64 `json:"total"`
			TotalIsEstimate bool  `json:"total_is_estimate"`
		}
		require.NoError(t, json.Unmarshal(unwrap(raw), &page))
		return page.Total, page.TotalIsEstimate
	}

	seed(9_999)
	total, estimate := list()
	assert.Equal(t, int64(9_999), total)
	assert.False(t, estimate, "below the cap the total is exact")

	seed(2)
	total, estimate = list()
	assert.Equal(t, int64(10_000), total)
	assert.True(t, estimate)
}
