package invite

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// stubInviteRepo implements only the methods the lifecycle guards touch. The
// embedded interface is nil, so any other call panics rather than silently
// succeeding — these tests must not reach further into the resend pipeline.
type stubInviteRepo struct {
	InviteRepository
	invite *Invite

	revokeCalled bool
	revokeErr    error
	resetCalled  bool
	resetErr     error
	resetToken   string
}

func (s *stubInviteRepo) FindByUUIDAndTenantID(_ context.Context, _ uuid.UUID, _ int64, _ ...string) (*Invite, error) {
	return s.invite, nil
}

func (s *stubInviteRepo) RevokeByUUID(context.Context, uuid.UUID) error {
	s.revokeCalled = true
	return s.revokeErr
}

func (s *stubInviteRepo) ResetForResend(_ context.Context, _ uuid.UUID, newToken string, _ time.Time) error {
	s.resetCalled = true
	s.resetToken = newToken
	return s.resetErr
}

// Regression: RevokeInvite never checked the current status and RevokeByUUID
// filtered only on invite_uuid, so an accepted invite could be flipped to
// revoked while keeping its used_at — an audit trail contradicting itself.
func TestInviteService_RevokeInvite_RefusesNonPending(t *testing.T) {
	for _, status := range []string{shared.StatusAccepted, shared.StatusRevoked, statusExpired} {
		t.Run(status, func(t *testing.T) {
			repo := &stubInviteRepo{invite: &Invite{InviteUUID: uuid.New(), Status: status}}
			svc := &inviteService{audit: noopAudit(t), inviteRepo: repo}

			err := svc.RevokeInvite(context.Background(), repo.invite.InviteUUID, 1)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "cannot be revoked")
			assert.False(t, repo.revokeCalled, "the write must not be attempted")
		})
	}
}

func TestInviteService_RevokeInvite_AllowsPending(t *testing.T) {
	repo := &stubInviteRepo{invite: &Invite{InviteUUID: uuid.New(), Status: shared.StatusPending}}
	rec, audit := testAudit(t)
	svc := &inviteService{audit: rec, inviteRepo: repo}

	require.NoError(t, svc.RevokeInvite(context.Background(), repo.invite.InviteUUID, 1))
	assert.True(t, repo.revokeCalled)

	// ARC-002: the service records the revoke, whatever the transport.
	require.Len(t, audit.entries, 1)
	e := audit.entries[0]
	assert.Equal(t, "invite.revoke", e.Action)
	assert.Equal(t, "invite", e.ResourceType)
	assert.Equal(t, int64(1), e.TenantID)
	assert.Equal(t, repo.invite.InviteUUID.String(), e.ResourceID)
	assert.JSONEq(t, `{"before":{"id":"`+repo.invite.InviteUUID.String()+`"}}`, e.Changes)
}

// A concurrent acceptance between the read and the write makes the repository's
// status predicate reject the update; the caller sees a conflict, not a 500.
func TestInviteService_RevokeInvite_LosesRaceToAcceptance(t *testing.T) {
	repo := &stubInviteRepo{
		invite:    &Invite{InviteUUID: uuid.New(), Status: shared.StatusPending},
		revokeErr: ErrInviteNotPending,
	}
	rec, audit := testAudit(t)
	svc := &inviteService{audit: rec, inviteRepo: repo}

	err := svc.RevokeInvite(context.Background(), repo.invite.InviteUUID, 1)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "settled before it could be revoked")
	assert.Empty(t, audit.entries, "a refused revoke is left to the route backstop, as before")
}

// Regression: ResendInvite never checked the status, so a revoked or accepted
// invite could be resurrected with a fresh emailed token and its acceptance
// record (used_at) destroyed.
func TestInviteService_ResendInvite_RefusesSettledInvites(t *testing.T) {
	for _, status := range []string{shared.StatusAccepted, shared.StatusRevoked} {
		t.Run(status, func(t *testing.T) {
			repo := &stubInviteRepo{invite: &Invite{InviteUUID: uuid.New(), Status: status}}
			svc := &inviteService{audit: noopAudit(t), inviteRepo: repo}

			_, err := svc.ResendInvite(context.Background(), repo.invite.InviteUUID, 1)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "cannot be resent")
			assert.False(t, repo.resetCalled, "no new token may be minted")
		})
	}
}

// A pending invite that is merely past its expiry is the reason resend exists,
// and a row already swept to 'expired' is likewise not settled by anyone.
func TestInviteService_ResendInvite_AllowsUnsettledStatuses(t *testing.T) {
	for _, status := range []string{shared.StatusPending, statusExpired} {
		t.Run(status, func(t *testing.T) {
			assert.True(t, isResendable(status))
		})
	}
	assert.False(t, isResendable(shared.StatusAccepted))
	assert.False(t, isResendable(shared.StatusRevoked))
}

func TestInviteService_ResendInvite_NotFound(t *testing.T) {
	repo := &stubInviteRepo{invite: nil}
	svc := &inviteService{audit: noopAudit(t), inviteRepo: repo}

	_, err := svc.ResendInvite(context.Background(), uuid.New(), 1)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "invite not found")
}

// stubInviteClientRepo answers the one lookup ResendInvite makes after it has
// issued the new token. Returning nil ends the call with a validation error,
// which is exactly far enough to observe what was handed to ResetForResend.
type stubInviteClientRepo struct {
	ClientRepository
}

func (stubInviteClientRepo) FindSystemIdentityByTenantID(context.Context, int64) (*Client, error) {
	return nil, nil
}

// The service must hand ResetForResend the RAW token and nothing else: the
// repository is the single place a token is converted to its stored digest, so a
// service that pre-hashed would write a digest-of-a-digest and silently make
// every resent invite unredeemable — while a service that kept storing the raw
// value is the bug this whole change removes. Paired with the repository test
// asserting ResetForResend writes hashInviteToken(newToken), this pins the raw
// token to the email and the digest to the database.
func TestInviteService_ResendInvite_HandsRepositoryTheRawToken(t *testing.T) {
	const issued = "issued-raw-token"
	original := crypto.GenerateIdentifier
	crypto.GenerateIdentifier = func(int) (string, error) { return issued, nil }
	t.Cleanup(func() { crypto.GenerateIdentifier = original })

	repo := &stubInviteRepo{invite: &Invite{
		InviteUUID:      uuid.New(),
		TenantID:        7,
		Status:          shared.StatusPending,
		InvitedEmail:    "ada@example.com",
		InviteTokenHash: hashInviteToken("previous-token"),
	}}
	svc := &inviteService{audit: noopAudit(t), inviteRepo: repo, clientRepo: stubInviteClientRepo{}}

	_, err := svc.ResendInvite(context.Background(), repo.invite.InviteUUID, 7)

	require.Error(t, err, "the stub client repo ends the call after the token is issued")
	require.True(t, repo.resetCalled)
	assert.Equal(t, issued, repo.resetToken)
	assert.NotEqual(t, hashInviteToken(issued), repo.resetToken)
}

// --- SendInvite: what lands in the row vs what lands in the email ------------

type capturingInviteRepo struct {
	InviteRepository
	created *Invite
}

func (c *capturingInviteRepo) Create(_ context.Context, i *Invite) (*Invite, error) {
	c.created = i
	return i, nil
}

type activeIdentityClientRepo struct {
	ClientRepository
	tenantID int64
}

func (a activeIdentityClientRepo) FindSystemIdentityByTenantID(_ context.Context, tenantID int64) (*Client, error) {
	identifier := "identity-client"
	return &Client{ClientID: 5, TenantID: tenantID, Status: shared.StatusActive, Identifier: &identifier}, nil
}

type noopRegistrationFlowRepo struct{ RegistrationFlowRepository }

// The row must never hold the raw invite token. Any read of the invites table —
// a backup, a replica, a support query, a SQL injection — used to yield live
// account-creation credentials carrying the registration flow's role grants.
// The emailed link is the only place the raw token may appear.
func TestInviteService_SendInvite_PersistsOnlyTheDigest(t *testing.T) {
	const issued = "issued-raw-token"
	original := crypto.GenerateIdentifier
	crypto.GenerateIdentifier = func(int) (string, error) { return issued, nil }
	t.Cleanup(func() { crypto.GenerateIdentifier = original })

	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	// The tenant lookup that follows the commit is where this test stops; the
	// invite row has already been built and handed to Create by then.
	mock.ExpectQuery(`SELECT "name","is_system" FROM "invites"`).WillReturnError(assert.AnError)

	repo := &capturingInviteRepo{}
	svc := &inviteService{audit: noopAudit(t),
		db:                   db,
		inviteRepo:           repo,
		clientRepo:           activeIdentityClientRepo{tenantID: 7},
		registrationFlowRepo: noopRegistrationFlowRepo{},
	}

	_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, nil, nil)

	require.Error(t, err, "the post-commit tenant lookup is stubbed to fail")
	require.NotNil(t, repo.created, "the invite must have been created before that")
	assert.Equal(t, hashInviteToken(issued), repo.created.InviteTokenHash)
	assert.NotEqual(t, issued, repo.created.InviteTokenHash)
}

type inTxRegistrationFlowRepo struct {
	RegistrationFlowRepository
	db   *gorm.DB
	inTx bool
}

func (r *inTxRegistrationFlowRepo) FindByUUIDAndTenantID(ctx context.Context, _ uuid.UUID, tenantID int64, _ ...string) (*RegistrationFlow, error) {
	_, r.inTx = database.Conn(ctx, r.db).Statement.ConnPool.(gorm.TxCommitter)
	return &RegistrationFlow{RegistrationFlowID: 3, TenantID: tenantID, Status: shared.StatusInactive}, nil
}

// ADR-0005: the registration-flow lookup runs inside the invite's transaction,
// and an inactive flow rolls it back.
func TestInviteService_SendInvite_FlowLookupInTransaction(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	flows := &inTxRegistrationFlowRepo{db: db}
	svc := &inviteService{audit: noopAudit(t),
		db:                   db,
		inviteRepo:           &capturingInviteRepo{},
		clientRepo:           activeIdentityClientRepo{tenantID: 7},
		registrationFlowRepo: flows,
	}
	flowUUID := uuid.NewString()

	_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, &flowUUID, nil)

	require.ErrorContains(t, err, "inactive")
	assert.True(t, flows.inTx)
	require.NoError(t, mock.ExpectationsWereMet())
}

// DAT-004: client_uris rows are soft-deleted, so the callback-URL lookup must
// carry the deleted_at scope. A URI the admin removed comes back as no row and
// the callback is refused; a live URI still validates.
func TestInviteService_SendInvite_CallbackIgnoresDeletedRedirectURIs(t *testing.T) {
	const uriQuery = `SELECT \* FROM "client_uris" WHERE \(client_id = \$1 AND type = \$2\) AND "client_uris"."deleted_at" IS NULL`
	callback := "https://old-partner.example/cb"

	t.Run("deleted URI no longer validates", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(uriQuery).
			WithArgs(int64(5), shared.ClientURITypeRedirect).
			WillReturnRows(sqlmock.NewRows([]string{"uri", "type", "deleted_at"}))
		mock.ExpectRollback()
		repo := &capturingInviteRepo{}
		svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo,
			clientRepo: activeIdentityClientRepo{tenantID: 7}, registrationFlowRepo: noopRegistrationFlowRepo{}}

		_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, nil, &callback)

		var vErr *apperror.ValidationError
		require.ErrorAs(t, err, &vErr)
		assert.Contains(t, err.Error(), "invalid callback URL")
		assert.Nil(t, repo.created, "no invite may be created")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("live URI validates", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(uriQuery).
			WithArgs(int64(5), shared.ClientURITypeRedirect).
			WillReturnRows(sqlmock.NewRows([]string{"uri", "type", "deleted_at"}).
				AddRow(callback, shared.ClientURITypeRedirect, nil))
		mock.ExpectCommit()
		// The post-commit tenant lookup is where this test stops.
		mock.ExpectQuery(`SELECT "name","is_system"`).WillReturnError(assert.AnError)
		repo := &capturingInviteRepo{}
		svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo,
			clientRepo: activeIdentityClientRepo{tenantID: 7}, registrationFlowRepo: noopRegistrationFlowRepo{}}

		_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, nil, &callback)

		require.ErrorIs(t, err, assert.AnError)
		require.NotNil(t, repo.created)
		assert.Equal(t, callback, *repo.created.CallbackURL)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

type activeFlowRepo struct{ RegistrationFlowRepository }

func (activeFlowRepo) FindByUUIDAndTenantID(_ context.Context, _ uuid.UUID, tenantID int64, _ ...string) (*RegistrationFlow, error) {
	return &RegistrationFlow{RegistrationFlowID: 3, TenantID: tenantID, Status: shared.StatusActive}, nil
}

// DAT-004: a registration flow whose client was soft-deleted must not hand the
// invite that client, or its redirect URIs would validate the callback.
func TestInviteService_SendInvite_RefusesDeletedFlowClient(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT client_id FROM "registration_flows"`).
		WillReturnRows(sqlmock.NewRows([]string{"client_id"}).AddRow(int64(9)))
	mock.ExpectQuery(`SELECT tenant_id FROM "clients" WHERE client_id = \$1 AND deleted_at IS NULL`).
		WithArgs(int64(9)).
		WillReturnRows(sqlmock.NewRows([]string{"tenant_id"}))
	mock.ExpectRollback()
	repo := &capturingInviteRepo{}
	svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo,
		clientRepo: activeIdentityClientRepo{tenantID: 7}, registrationFlowRepo: activeFlowRepo{}}
	flowUUID := uuid.NewString()

	_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, &flowUUID, nil)

	require.ErrorContains(t, err, "registration flow client")
	assert.Nil(t, repo.created)
	require.NoError(t, mock.ExpectationsWereMet())
}
