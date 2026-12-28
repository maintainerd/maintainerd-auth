package authevent

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

func ref[T any](v T) *T { return &v }

type fakePeople struct {
	asked  []int64
	people []shared.PersonRef
	err    error
}

func (f *fakePeople) FindPeople(_ context.Context, _ int64, ids []int64) ([]shared.PersonRef, error) {
	f.asked = append(f.asked, ids...)
	return f.people, f.err
}

func (f *fakePeople) FindIDsByLoginPrefix(_ context.Context, _ int64, prefix string) ([]int64, error) {
	if prefix != "maya" {
		return nil, f.err
	}
	return []int64{7}, f.err
}

func TestAuthEventsNameTheirUsers(t *testing.T) {
	maya := shared.PersonRef{UserID: 7, UserUUID: uuid.New(), Name: "Maya Cruz", Login: "maya@example.com"}
	var got AuthEventRepositoryGetFilter
	repo := &mockAuthEventRepo{
		findPaginatedFn: func(f AuthEventRepositoryGetFilter) (*PaginationResult[AuthEvent], error) {
			got = f
			return &PaginationResult[AuthEvent]{Data: []AuthEvent{
				{ActorUserID: ref(int64(7)), TargetUserID: ref(int64(8)), CreatedAt: time.Now(), UserAgent: ref("=HYPERLINK(1)")},
				{ActorUserID: ref(int64(7))},
				{},
			}}, nil
		},
		findByUUIDAndTIDFn: func(string, int64) (*AuthEvent, error) { return &AuthEvent{ActorUserID: ref(int64(7))}, nil },
	}
	people := &fakePeople{people: []shared.PersonRef{maya}}
	svc := NamePeople(NewAuthEventService(repo), people)
	filter := AuthEventRepositoryGetFilter{TenantID: ref(int64(1)), Search: ref("maya")}

	page, err := svc.FindPaginated(context.Background(), filter)
	require.NoError(t, err)
	assert.Equal(t, []int64{7}, got.SearchUserIDs, "the term is looked up as a login too")
	assert.Equal(t, []int64{7, 8}, people.asked, "each user is asked for once")
	assert.Equal(t, "Maya Cruz", page.Data[0].Actor.Name)
	assert.Nil(t, page.Data[0].Target, "a user of another tenant stays unnamed")
	assert.Equal(t, "Maya Cruz", page.Data[1].Actor.Name)
	assert.Nil(t, page.Data[2].Actor)

	one, err := svc.FindByUUID(context.Background(), 1, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, "maya@example.com", one.Actor.Login)

	out, err := svc.(*authEventService).Export(context.Background(), filter, "csv")
	require.NoError(t, err)
	assert.Contains(t, string(out.Data), "maya@example.com,"+maya.UserUUID.String())
	assert.Contains(t, string(out.Data), "'=HYPERLINK(1)", "a spreadsheet must not run it")

	people.err = assert.AnError
	page, err = svc.FindPaginated(context.Background(), filter)
	require.NoError(t, err, "the log is still shown when names cannot be read")
	assert.Nil(t, page.Data[0].Actor)
}

func TestCSVCell(t *testing.T) {
	for in, want := range map[string]string{"": "", "10.0.0.1": "10.0.0.1", "=1+1": "'=1+1", "@x": "'@x", "-2": "'-2", "+3": "'+3"} {
		assert.Equal(t, want, csvCell(in))
	}
}
