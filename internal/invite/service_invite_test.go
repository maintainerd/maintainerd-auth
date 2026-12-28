package invite

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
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
			svc := &inviteService{db: txDB(t), audit: noopAudit(t), inviteRepo: repo}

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
	svc := &inviteService{db: txDB(t), audit: rec, inviteRepo: repo}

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
	svc := &inviteService{db: txDB(t), audit: rec, inviteRepo: repo}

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
			svc := &inviteService{db: txDB(t), audit: noopAudit(t), inviteRepo: repo}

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
	svc := &inviteService{db: txDB(t), audit: noopAudit(t), inviteRepo: repo}

	_, err := svc.ResendInvite(context.Background(), uuid.New(), 1)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "invite not found")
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
	svc := &inviteService{db: txDB(t), audit: noopAudit(t), inviteRepo: repo, clients: &fakeClients{}}

	_, err := svc.ResendInvite(context.Background(), repo.invite.InviteUUID, 7)

	require.Error(t, err, "the missing identity client ends the call after the token is issued")
	require.True(t, repo.resetCalled)
	assert.Equal(t, issued, repo.resetToken)
	assert.NotEqual(t, hashInviteToken(issued), repo.resetToken)
}

// --- SendInvite: what lands in the row vs what lands in the email ------------

type capturingInviteRepo struct {
	InviteRepository
	created *Invite
	deleted []any
	pending *Invite
}

func (c *capturingInviteRepo) FindPendingByEmail(context.Context, int64, string) (*Invite, error) {
	return c.pending, nil
}

// fakeUsers is the user domain behind UserEmailReader.
type fakeUsers struct {
	taken bool
	err   error
}

func (f fakeUsers) EmailTaken(context.Context, int64, string) (bool, error) { return f.taken, f.err }

func (c *capturingInviteRepo) DeleteByUUID(_ context.Context, id any) error {
	c.deleted = append(c.deleted, id)
	return nil
}

func (c *capturingInviteRepo) Create(_ context.Context, i *Invite) (*Invite, error) {
	c.created = i
	return i, nil
}

// fakeClients is the client domain behind ClientReader. With db set it records
// whether each call ran inside the caller's transaction.
type fakeClients struct {
	db       *gorm.DB
	identity *shared.ClientRef
	refs     map[int64]*shared.ClientRef
	refErr   error
	mismatch error
	matchErr error
	matched  []string
	inTx     []bool
}

func (f *fakeClients) note(ctx context.Context) {
	if f.db != nil {
		_, ok := database.Conn(ctx, f.db).Statement.ConnPool.(gorm.TxCommitter)
		f.inTx = append(f.inTx, ok)
	}
}

func (f *fakeClients) SystemIdentityClient(ctx context.Context, tenantID int64) (*shared.ClientRef, error) {
	f.note(ctx)
	if f.identity == nil {
		return nil, nil
	}
	ref := *f.identity
	ref.TenantID = tenantID
	return &ref, nil
}

func (f *fakeClients) ClientRef(ctx context.Context, clientID int64) (*shared.ClientRef, error) {
	f.note(ctx)
	return f.refs[clientID], f.refErr
}

func (f *fakeClients) MatchRedirectURI(ctx context.Context, tenantID, clientID int64, candidate string) (error, error) {
	f.note(ctx)
	f.matched = append(f.matched, fmt.Sprintf("%d/%d/%s", tenantID, clientID, candidate))
	return f.mismatch, f.matchErr
}

func activeIdentityClients() *fakeClients {
	return &fakeClients{identity: &shared.ClientRef{ClientID: 5, Identifier: "identity-client", Status: shared.StatusActive}}
}

type fakeFlows struct {
	db       *gorm.DB
	flow     *shared.RegistrationFlowRef
	flowErr  error
	roleIDs  []int64
	rolesErr error
	inTx     bool
}

func (f *fakeFlows) InviteFlow(ctx context.Context, _ uuid.UUID, _ int64) (*shared.RegistrationFlowRef, error) {
	if f.db != nil {
		_, f.inTx = database.Conn(ctx, f.db).Statement.ConnPool.(gorm.TxCommitter)
	}
	return f.flow, f.flowErr
}

func (f *fakeFlows) FlowRoleIDs(_ context.Context, id int64) ([]int64, error) {
	if f.flow == nil || id != f.flow.RegistrationFlowID {
		return nil, errors.New("unexpected flow id")
	}
	return f.roleIDs, f.rolesErr
}

type fakeRoles struct {
	held  map[int64]bool
	err   error
	asked []string
}

func (f *fakeRoles) MayGrantRole(_ context.Context, userID, _, roleID int64) (bool, error) {
	f.asked = append(f.asked, fmt.Sprintf("%d/%d", userID, roleID))
	return f.held[roleID], f.err
}

type fakeTenants struct {
	name     string
	isSystem bool
	err      error
}

func (f fakeTenants) TenantSlug(context.Context, int64) (string, bool, error) {
	return f.name, f.isSystem, f.err
}

func (f fakeTenants) TenantDisplayName(context.Context, int64) (string, error) {
	return f.name, nil
}

// failingTemplates ends a send at the email step, after the link is built.
type failingTemplates struct {
	branding.EmailTemplateRepository
}

func (failingTemplates) FindByNameAndTenantID(context.Context, string, int64) (*branding.EmailTemplate, error) {
	return nil, assert.AnError
}
func (failingTemplates) FindByName(context.Context, string) (*branding.EmailTemplate, error) {
	return nil, assert.AnError
}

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
	clients := activeIdentityClients()
	clients.db = db
	repo := &capturingInviteRepo{}
	svc := &inviteService{audit: noopAudit(t),
		db:         db,
		inviteRepo: repo,
		clients:    clients,
		users:      fakeUsers{}, registrationFlows: &fakeFlows{},
		// The tenant lookup that follows the commit is where this test stops;
		// the invite row has already been built and handed to Create by then.
		tenants: fakeTenants{err: assert.AnError},
	}

	_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, nil, nil)

	require.ErrorContains(t, err, "failed to resolve invite tenant")
	require.ErrorIs(t, err, assert.AnError)
	require.NotNil(t, repo.created, "the invite must have been created before that")
	assert.Equal(t, hashInviteToken(issued), repo.created.InviteTokenHash)
	assert.NotEqual(t, issued, repo.created.InviteTokenHash)
	assert.Equal(t, int64(5), repo.created.ClientID)
	assert.Equal(t, []bool{true}, clients.inTx, "the identity client is read inside the transaction")
	require.NoError(t, mock.ExpectationsWereMet())
}

// The identity client must be active, carry an identifier and belong to the
// inviting tenant; anything else is a validation error and no row.
func TestInviteService_SendInvite_RequiresAnActiveIdentityClient(t *testing.T) {
	cases := map[string]*shared.ClientRef{
		"none":          nil,
		"inactive":      {ClientID: 5, Identifier: "id", Status: shared.StatusInactive},
		"no identifier": {ClientID: 5, Status: shared.StatusActive},
	}
	for name, ref := range cases {
		t.Run(name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectRollback()
			repo := &capturingInviteRepo{}
			svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo, clients: &fakeClients{identity: ref}}

			_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, nil, nil)

			require.ErrorContains(t, err, "no active system identity client")
			assert.Nil(t, repo.created)
		})
	}
}

// ADR-0005: the registration-flow lookup runs inside the invite's transaction,
// and an inactive flow rolls it back.
func TestInviteService_SendInvite_FlowLookupInTransaction(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	flows := &fakeFlows{db: db, flow: &shared.RegistrationFlowRef{RegistrationFlowID: 3, ClientID: 9, Status: shared.StatusInactive}}
	svc := &inviteService{audit: noopAudit(t),
		db:         db,
		inviteRepo: &capturingInviteRepo{},
		clients:    activeIdentityClients(),
		users:      fakeUsers{}, registrationFlows: flows,
	}
	flowUUID := uuid.NewString()

	_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, &flowUUID, nil)

	require.ErrorContains(t, err, "inactive")
	assert.True(t, flows.inTx)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestInviteService_SendInvite_FlowLookupMisses(t *testing.T) {
	bad := "not-a-uuid"
	good := uuid.NewString()
	cases := map[string]struct {
		flowUUID *string
		flows    *fakeFlows
		want     string
	}{
		"invalid uuid": {&bad, &fakeFlows{}, "invalid registration flow UUID"},
		"no flow":      {&good, &fakeFlows{}, "registration flow not found"},
		"read error":   {&good, &fakeFlows{flowErr: assert.AnError}, "lookup failed"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectRollback()
			repo := &capturingInviteRepo{}
			svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo,
				clients: activeIdentityClients(), users: fakeUsers{}, registrationFlows: tc.flows}

			_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, tc.flowUUID, nil)

			require.ErrorContains(t, err, tc.want)
			assert.Nil(t, repo.created)
		})
	}
}

// DAT-004: a registration flow whose client was soft-deleted (the client
// domain answers no row), belongs to another tenant, or cannot be read must not
// hand the invite that client, or its redirect URIs would validate the callback.
func TestInviteService_SendInvite_RefusesAnUnusableFlowClient(t *testing.T) {
	cases := map[string]*fakeClients{
		"deleted":      {refs: map[int64]*shared.ClientRef{}},
		"other tenant": {refs: map[int64]*shared.ClientRef{9: {ClientID: 9, TenantID: 8, Identifier: "x"}}},
		"read error":   {refs: map[int64]*shared.ClientRef{9: {ClientID: 9, TenantID: 7}}, refErr: assert.AnError},
	}
	for name, clients := range cases {
		t.Run(name, func(t *testing.T) {
			clients.identity = activeIdentityClients().identity
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectRollback()
			repo := &capturingInviteRepo{}
			svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo, clients: clients,
				users: fakeUsers{}, registrationFlows: &fakeFlows{flow: &shared.RegistrationFlowRef{RegistrationFlowID: 3, ClientID: 9, Status: shared.StatusActive}}}
			flowUUID := uuid.NewString()

			_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, &flowUUID, nil)

			if name == "read error" {
				require.Equal(t, apperror.KindInternal, apperror.Classify(err).Kind)
			} else {
				require.Equal(t, apperror.KindNotFound, apperror.Classify(err).Kind)
				require.ErrorContains(t, err, "registration flow client")
			}
			assert.Nil(t, repo.created)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// The inviter may only hand out the flow's roles when they hold every one.
func TestInviteService_SendInvite_FlowRoles(t *testing.T) {
	flow := &shared.RegistrationFlowRef{RegistrationFlowID: 3, ClientID: 9, Status: shared.StatusActive}
	flowClient := map[int64]*shared.ClientRef{9: {ClientID: 9, TenantID: 7, Identifier: "flow-client"}}
	cases := map[string]struct {
		flows   *fakeFlows
		roles   *fakeRoles
		wantErr string
		asked   []string
	}{
		"holds every role": {&fakeFlows{flow: flow, roleIDs: []int64{11, 12}}, &fakeRoles{held: map[int64]bool{11: true, 12: true}}, "", []string{"2/11", "2/12"}},
		"misses one role":  {&fakeFlows{flow: flow, roleIDs: []int64{11, 12}}, &fakeRoles{held: map[int64]bool{11: true}}, "you cannot grant a role that you could not assign to a user yourself", []string{"2/11", "2/12"}},
		"role read error":  {&fakeFlows{flow: flow, roleIDs: []int64{11}}, &fakeRoles{err: assert.AnError}, assert.AnError.Error(), []string{"2/11"}},
		"flow roles error": {&fakeFlows{flow: flow, rolesErr: assert.AnError}, &fakeRoles{}, assert.AnError.Error(), nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			if tc.wantErr == "" {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			repo := &capturingInviteRepo{}
			clients := activeIdentityClients()
			clients.refs = flowClient
			svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo, clients: clients,
				users: fakeUsers{}, registrationFlows: tc.flows, roles: tc.roles,
				tenants: fakeTenants{name: "acme"}, emailTemplateRepo: failingTemplates{}}
			flowUUID := uuid.NewString()

			_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, &flowUUID, nil)

			assert.Equal(t, tc.asked, tc.roles.asked)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				assert.Nil(t, repo.created)
				return
			}
			// The email step is where this case stops; the row is written.
			require.ErrorContains(t, err, "failed to send invite email")
			require.NotNil(t, repo.created)
			assert.Equal(t, int64(9), repo.created.ClientID, "the flow's client replaces the identity client")
			assert.Equal(t, int64(3), *repo.created.RegistrationFlowID)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// DAT-004: the callback must match one of the client's live redirect URIs; the
// client domain decides, inside the invite's transaction.
func TestInviteService_SendInvite_CallbackURL(t *testing.T) {
	callback := "https://old-partner.example/cb"
	cases := map[string]struct {
		mismatch, matchErr error
		want               string
	}{
		"no match":   {mismatch: errors.New("redirect_uri does not match"), want: "invalid callback URL: redirect_uri does not match"},
		"read error": {matchErr: assert.AnError, want: assert.AnError.Error()},
		"match":      {want: "failed to resolve invite tenant"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			if name == "match" {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			clients := activeIdentityClients()
			clients.db, clients.mismatch, clients.matchErr = db, tc.mismatch, tc.matchErr
			repo := &capturingInviteRepo{}
			svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo, clients: clients,
				users: fakeUsers{}, tenants: fakeTenants{}}

			_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, nil, &callback)

			require.ErrorContains(t, err, tc.want)
			assert.Equal(t, []string{"7/5/" + callback}, clients.matched)
			assert.Equal(t, []bool{true, true}, clients.inTx)
			if name == "no match" {
				var vErr *apperror.ValidationError
				require.ErrorAs(t, err, &vErr)
			}
			if name == "match" {
				require.NotNil(t, repo.created)
				assert.Equal(t, callback, *repo.created.CallbackURL)
			} else {
				assert.Nil(t, repo.created, "no invite may be created")
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// A resent invite with a registration flow links to the flow's client; a
// client the client domain no longer answers for is an internal error.
func TestInviteService_ResendInvite_FlowClient(t *testing.T) {
	flowID := int64(3)
	cases := map[string]struct {
		clients *fakeClients
		want    string
	}{
		"flow client":       {&fakeClients{refs: map[int64]*shared.ClientRef{9: {ClientID: 9, Identifier: "flow-client"}}}, "failed to send invite email"},
		"gone":              {&fakeClients{refs: map[int64]*shared.ClientRef{}}, "failed to resolve invite client"},
		"no identifier":     {&fakeClients{refs: map[int64]*shared.ClientRef{9: {ClientID: 9}}}, "failed to resolve invite client"},
		"tenant unresolved": {&fakeClients{refs: map[int64]*shared.ClientRef{9: {ClientID: 9, Identifier: "flow-client"}}}, "failed to resolve invite tenant"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &stubInviteRepo{invite: &Invite{InviteUUID: uuid.New(), TenantID: 7, ClientID: 9,
				RegistrationFlowID: &flowID, Status: shared.StatusPending, InvitedEmail: "ada@example.com"}}
			tenants := fakeTenants{name: "acme"}
			if name == "tenant unresolved" {
				tenants = fakeTenants{}
			}
			svc := &inviteService{db: txDB(t), audit: noopAudit(t), inviteRepo: repo, clients: tc.clients,
				tenants: tenants, emailTemplateRepo: failingTemplates{}}

			_, err := svc.ResendInvite(context.Background(), repo.invite.InviteUUID, 7)

			require.ErrorContains(t, err, tc.want)
			assert.True(t, repo.resetCalled)
		})
	}
}

// Without a flow, resend links to the tenant's identity client.
func TestInviteService_ResendInvite_IdentityClient(t *testing.T) {
	repo := &stubInviteRepo{invite: &Invite{InviteUUID: uuid.New(), TenantID: 7, Status: shared.StatusPending, InvitedEmail: "ada@example.com"}}
	svc := &inviteService{db: txDB(t), audit: noopAudit(t), inviteRepo: repo, clients: activeIdentityClients(),
		tenants: fakeTenants{name: "acme"}, emailTemplateRepo: failingTemplates{}}

	_, err := svc.ResendInvite(context.Background(), repo.invite.InviteUUID, 7)

	require.ErrorContains(t, err, "failed to send invite email")
}

// stubDelivery is the mailer's delivery-config source.
type stubDelivery struct{ own, system *email.Config }

func (s stubDelivery) ActiveConfig(context.Context, int64) (*email.Config, error) { return s.own, nil }
func (s stubDelivery) SystemConfig(context.Context) (*email.Config, error)        { return s.system, nil }

// TEN-030: with no email delivery configured an invite is refused with a clear
// validation answer naming the fix, and nothing is created (no half-done
// invite, no transaction).
func TestInviteService_Send_NoEmailDeliveryIsRefusedBeforeAnythingIsCreated(t *testing.T) {
	db, mock := newMockGormDB(t) // no Begin expected: nothing may be written
	repo := &capturingInviteRepo{}
	svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo, clients: activeIdentityClients(),
		users: fakeUsers{}, registrationFlows: &fakeFlows{}, tenants: fakeTenants{name: "acme"},
		mailer: email.NewMailer(stubDelivery{}, nil, nil)}

	for name, send := range map[string]func() error{
		"invite": func() error {
			_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, nil, nil)
			return err
		},
		"member": func() error {
			_, err := svc.SendMemberInvite(context.Background(), 7, "ada@example.com", 2, "admin")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			var validation *apperror.ValidationError
			err := send()
			require.ErrorAs(t, err, &validation, "a 4xx the operator can act on, not a bare 500")
			assert.Contains(t, err.Error(), "email")
			assert.Contains(t, err.Error(), "configure")
			assert.Nil(t, repo.created)
		})
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

// ECO-038: core's InviteTenantOwner (service principal, user 0) runs during
// provisioning, before any email config exists. It is not refused up front: the
// invite is created, and a failed send removes it again.
func TestInviteService_SendMemberInvite_ServicePrincipalIsNotRefusedForMissingEmailConfig(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	repo := &capturingInviteRepo{}
	svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo, clients: activeIdentityClients(),
		users: fakeUsers{}, registrationFlows: &fakeFlows{}, tenants: fakeTenants{name: "acme"},
		mailer: email.NewMailer(stubDelivery{}, nil, nil), emailTemplateRepo: failingTemplates{}}

	_, err := svc.SendMemberInvite(context.Background(), 7, "owner@acme.test", 0, "owner")
	var validation *apperror.ValidationError
	require.Error(t, err, "the stubbed template source fails the send")
	assert.False(t, errors.As(err, &validation), "not the not-configured refusal")
	require.NotNil(t, repo.created, "the invite was created: the pre-check did not run")
	require.NoError(t, mock.ExpectationsWereMet())
}

// The system tenant's delivery config counts for a tenant that has none.
func TestInviteService_RequireEmailDelivery(t *testing.T) {
	svc := &inviteService{}
	require.NoError(t, svc.requireEmailDelivery(context.Background(), 7), "a nil mailer is no delivery by design, as for SendEmail")

	svc.mailer = email.NewMailer(stubDelivery{system: &email.Config{}}, nil, nil)
	require.NoError(t, svc.requireEmailDelivery(context.Background(), 7))
	svc.mailer = email.NewMailer(stubDelivery{own: &email.Config{}}, nil, nil)
	require.NoError(t, svc.requireEmailDelivery(context.Background(), 7))
	svc.mailer = email.NewMailer(nil, nil, nil)
	var validation *apperror.ValidationError
	require.ErrorAs(t, svc.requireEmailDelivery(context.Background(), 7), &validation)
}

// A send that fails after the row was written removes the row again.
func TestInviteService_SendFailureRemovesTheInvite(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	repo := &capturingInviteRepo{}
	svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo, clients: activeIdentityClients(),
		users: fakeUsers{}, registrationFlows: &fakeFlows{}, tenants: fakeTenants{name: "acme"}, emailTemplateRepo: failingTemplates{}}

	_, err := svc.SendInvite(context.Background(), 7, "ada@example.com", 2, nil, nil)
	require.Error(t, err)
	require.NotNil(t, repo.created)
	assert.Len(t, repo.deleted, 1, "the invitee was never told: no pending invite is left")
	require.NoError(t, mock.ExpectationsWereMet())
}

// IDP-040: an address that already has an account is refused with a 409 and
// nothing is stored or mailed.
func TestInviteService_SendInvite_RefusesAnExistingUsersAddress(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	repo := &capturingInviteRepo{}
	svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo, clients: activeIdentityClients(),
		users: fakeUsers{taken: true}, registrationFlows: &fakeFlows{}, tenants: fakeTenants{name: "acme"}}

	_, err := svc.SendInvite(context.Background(), 7, "Ada@Example.com", 2, nil, nil)

	var conflict *apperror.ConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Nil(t, repo.created, "nothing is created for an address that cannot register")
	require.NoError(t, mock.ExpectationsWereMet())
}

// IDP-039: a live pending invitation for the address (the repository compares
// case-insensitively) refuses a second one with a 409.
func TestInviteService_SendInvite_RefusesAnAddressWithAPendingInvite(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	repo := &capturingInviteRepo{pending: &Invite{InviteUUID: uuid.New(), Status: shared.StatusPending}}
	svc := &inviteService{audit: noopAudit(t), db: db, inviteRepo: repo, clients: activeIdentityClients(),
		users: fakeUsers{}, registrationFlows: &fakeFlows{}, tenants: fakeTenants{name: "acme"}}

	_, err := svc.SendInvite(context.Background(), 7, "ADA@example.com", 2, nil, nil)

	var conflict *apperror.ConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Nil(t, repo.created, "a second live link is never stored")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestInviteRepository_FindPendingByEmail(t *testing.T) {
	t.Run("case-insensitive, live and tenant scoped", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		// Every spelling of one address takes the same lock.
		mock.ExpectExec(`SELECT pg_advisory_xact_lock\(hashtextextended\(\$1, \$2\)\)`).
			WithArgs("invite:ada@example.com", int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`lower\(invited_email\) = lower\(\$1\) AND status = \$2 AND \(expires_at IS NULL OR expires_at > \$3\)`).
			WillReturnRows(sqlmock.NewRows([]string{"invite_id", "tenant_id", "invited_email"}).AddRow(1, 7, "ada@example.com"))
		got, err := NewInviteRepository(db).FindPendingByEmail(context.Background(), 7, " ADA@example.com ")
		require.NoError(t, err)
		require.NotNil(t, got)
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("blank email never matches", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		got, err := NewInviteRepository(db).FindPendingByEmail(context.Background(), 7, "  ")
		require.NoError(t, err)
		assert.Nil(t, got)
	})
}

type preloadSpyRepo struct {
	InviteRepository
	preloads []string
}

func (p *preloadSpyRepo) FindByUUIDAndTenantID(_ context.Context, _ uuid.UUID, _ int64, preloads ...string) (*Invite, error) {
	p.preloads = preloads
	return &Invite{}, nil
}

// IDP-041: the details route loads the registration flow the list route loads.
func TestInviteService_GetByUUID_PreloadsTheRegistrationFlow(t *testing.T) {
	repo := &preloadSpyRepo{}
	svc := &inviteService{db: txDB(t), audit: noopAudit(t), inviteRepo: repo}
	_, err := svc.GetByUUID(context.Background(), uuid.New(), 7)
	require.NoError(t, err)
	assert.Equal(t, []string{"RegistrationFlow"}, repo.preloads)
}
