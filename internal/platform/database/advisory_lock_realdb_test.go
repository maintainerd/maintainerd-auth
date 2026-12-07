package database

import (
	"context"
	"os"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Two replicas (two connection pools on one database) start the same job at
// the same moment: it runs once, and the loser skips it (PLT-035). Opt-in, like
// the other real-database tests:
//
//	MIGCHECK_DSN="host=... dbname=<throwaway>" go test ./internal/platform/database/ -run RealDB
func TestJobLock_TwoReplicasRunTheJobOnce_RealDB(t *testing.T) {
	dsn := os.Getenv("MIGCHECK_DSN")
	if dsn == "" {
		t.Skip("MIGCHECK_DSN not set")
	}
	open := func() *gorm.DB {
		db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		return db
	}
	const key int64 = 0x6d61696e74746573 // "mainttes"
	replicaA, replicaB := NewJobLock(open(), key), NewJobLock(open(), key)

	var runs atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan bool)
	go func() {
		ran, err := replicaA(context.Background(), func() {
			runs.Add(1)
			close(entered)
			<-release
		})
		assert.NoError(t, err)
		done <- ran
	}()
	<-entered

	// Replica B fires while A is still running the job.
	ranB, err := replicaB(context.Background(), func() { runs.Add(1) })
	require.NoError(t, err)
	close(release)

	assert.True(t, <-done)
	assert.False(t, ranB)
	assert.Equal(t, int32(1), runs.Load())

	// The lock is released after the job: the next tick runs again.
	ranB, err = replicaB(context.Background(), func() { runs.Add(1) })
	require.NoError(t, err)
	assert.True(t, ranB)
	assert.Equal(t, int32(2), runs.Load())
}
