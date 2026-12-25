//go:build integration || e2e || load

package harness

import (
	"context"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm/logger"
)

// StatementLog records the statements GORM sends while a recording runs. It is
// the database's logger from boot on: the background workers read that field at
// any time, so a test must not swap it (a data race).
type StatementLog struct {
	logger.Interface
	mu        sync.Mutex
	recording bool
	sent      []string
}

// LogMode keeps the recorder when a caller asks for another log level.
func (l *StatementLog) LogMode(level logger.LogLevel) logger.Interface {
	return &leveledLog{Interface: l.Interface.LogMode(level), log: l}
}

// Trace records the statement and hands it on.
func (l *StatementLog) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	l.record(fc)
	l.Interface.Trace(ctx, begin, fc, err)
}

func (l *StatementLog) record(fc func() (string, int64)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.recording {
		sql, _ := fc()
		l.sent = append(l.sent, strings.Join(strings.Fields(sql), " "))
	}
}

// Record returns the statements sent while fn ran, the workers' included.
func (l *StatementLog) Record(fn func()) []string {
	l.mu.Lock()
	l.recording, l.sent = true, nil
	l.mu.Unlock()
	fn()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.recording = false
	return l.sent
}

type leveledLog struct {
	logger.Interface
	log *StatementLog
}

func (l *leveledLog) LogMode(level logger.LogLevel) logger.Interface { return l.log.LogMode(level) }

func (l *leveledLog) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	l.log.record(fc)
	l.Interface.Trace(ctx, begin, fc, err)
}
