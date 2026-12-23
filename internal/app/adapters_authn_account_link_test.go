package app

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeLinkAccounts struct {
	asked   int64
	account *shared.UserAccount
	err     error
}

func (f *fakeLinkAccounts) FindByID(_ context.Context, userID int64) (*shared.UserAccount, error) {
	f.asked = userID
	return f.account, f.err
}

// The owner notice reads the account's email through the user domain, not
// the users table (ADR-0005); a failed or empty read sends nothing.
func TestAccountLinkIdentityLinker_LinkIdentityReadsTheOwnerThroughTheUserDomain(t *testing.T) {
	for name, accounts := range map[string]*fakeLinkAccounts{
		"no email":    {account: &shared.UserAccount{UserID: 5}},
		"read fails":  {err: assert.AnError},
		"no account":  {},
		"has address": {account: &shared.UserAccount{UserID: 5, Email: "owner@example.com"}},
	} {
		t.Run(name, func(t *testing.T) {
			db, mock, done := newIdentityAdapterDB(t)
			defer done()
			mock.ExpectBegin()
			mock.ExpectQuery(`INSERT INTO "user_identities"`).
				WillReturnRows(sqlmock.NewRows([]string{"user_identity_id"}).AddRow(int64(1)))
			mock.ExpectCommit()
			linker := &accountLinkIdentityLinker{repo: user.NewUserIdentityRepository(db), accounts: accounts, mailer: email.NewMailer(nil, nil, nil)}

			require.NoError(t, linker.LinkIdentity(context.Background(), 7, 5, 3, "google", "sub-1", nil))
			assert.Equal(t, int64(5), accounts.asked)
		})
	}
}
