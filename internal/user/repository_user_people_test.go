package user

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPeopleReader(t *testing.T) {
	db, mock := newMockGormDB(t)
	r := NewPeopleReader(db)

	none, err := r.FindPeople(context.Background(), 1, nil)
	require.NoError(t, err)
	assert.Empty(t, none, "nobody asked for, nothing read")

	id := uuid.New()
	mock.ExpectQuery(`FROM "users" LEFT JOIN profiles .*users.user_id IN \(\$1,\$2\).*users.*tenant_id = \$3`).
		WithArgs(int64(7), int64(8), int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_uuid", "name", "login"}).AddRow(7, id, "Maya Cruz", "maya@example.com"))
	people, err := r.FindPeople(context.Background(), 1, []int64{7, 8})
	require.NoError(t, err)
	require.Len(t, people, 1)
	assert.Equal(t, id, people[0].UserUUID)

	mock.ExpectQuery(`SELECT "user_id" FROM "users" WHERE \(\(?email ILIKE \$1 .* username ILIKE \$2 .*tenant_id = \$3.* LIMIT \$4`).
		WithArgs(`ma\_ya%`, `ma\_ya%`, int64(1), peopleSearchLimit).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(7))
	ids, err := r.FindIDsByLoginPrefix(context.Background(), 1, "ma_ya")
	require.NoError(t, err)
	assert.Equal(t, []int64{7}, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}
