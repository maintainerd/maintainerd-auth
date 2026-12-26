package event

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// txProbe notes, for each gate read, whether ctx carried a transaction.
type txProbe struct {
	db   *gorm.DB
	inTx []bool
}

func (p *txProbe) note(ctx context.Context) {
	_, tx := database.Conn(ctx, p.db).Statement.ConnPool.(gorm.TxCommitter)
	p.inTx = append(p.inTx, tx)
}

type probeEventTypes struct {
	EventTypeRepository
	p *txProbe
}

func (r probeEventTypes) FindAllActive(ctx context.Context) ([]EventType, error) {
	r.p.note(ctx)
	return []EventType{{Key: EventTypeUserCreated, IsActive: true}}, nil
}

type probeTenantEventTypes struct {
	TenantEventTypeRepository
	p *txProbe
}

func (r probeTenantEventTypes) FindDisabledKeysByTenantID(ctx context.Context, _ int64) ([]string, error) {
	r.p.note(ctx)
	return nil, nil
}

type probeListeners struct{ p *txProbe }

func (l probeListeners) HasAnyActiveListener(ctx context.Context, _ int64) (bool, error) {
	l.p.note(ctx)
	return true, nil
}

// ADR-0005: Emit writes the outbox row inside the transaction ctx carries, so
// it commits or rolls back with the caller's mutation. The write gate reads on
// the same connection: a second one can hang the server (PLT-056).
func TestEmit_WritesOutboxInCtxTransaction(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	probe := &txProbe{db: db}
	gate := NewWriteGate(probeEventTypes{p: probe}, probeTenantEventTypes{p: probe}, probeListeners{p: probe}, nil, nil)
	svc := NewEventService(NewOutboxRepository(db), gate)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "integration_event_outbox"`).WillReturnRows(sqlmock.NewRows([]string{"outbox_id"}).AddRow(1))
	mock.ExpectCommit()

	err = database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		emitted, err := svc.Emit(ctx, NewIntegrationEvent(EventTypeUserCreated, 1, 7))
		require.NotNil(t, emitted)
		return err
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	assert.Equal(t, []bool{true, true, true}, probe.inTx, "the gate needs no second connection")
	assert.Contains(t, gate.tenantHasListener, int64(7), "cached once the caller committed")
}
