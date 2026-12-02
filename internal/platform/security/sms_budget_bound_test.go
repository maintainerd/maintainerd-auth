package security

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PLT-003: the in-memory fallback kept one counter per day per scope forever.
// Counters of an earlier day are dropped on the first write of a new day.
func TestCheckAndRecordSMSDailyBudget_FallbackDropsOldDays(t *testing.T) {
	InitRateLimiter(nil)
	ResetSMSDailyBudgetCounters()
	t.Cleanup(ResetSMSDailyBudgetCounters)
	smsBudgetMu.Lock()
	smsBudgetCounters["sms:budget:daily:2000-01-01:tenant:1"] = 5
	smsBudgetDay = "2000-01-01"
	smsBudgetMu.Unlock()

	require.NoError(t, CheckAndRecordSMSDailyBudget(context.Background(), "tenant:1", 10))

	smsBudgetMu.Lock()
	defer smsBudgetMu.Unlock()
	assert.NotContains(t, smsBudgetCounters, "sms:budget:daily:2000-01-01:tenant:1")
	assert.Len(t, smsBudgetCounters, 1)
}
