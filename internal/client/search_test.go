package client

import (
	"context"
	"database/sql/driver"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// UIX-232: one `search` parameter matches the name OR the display name, where
// the per-field filters are ANDed.

func TestClientHandler_Get_SearchParameter(t *testing.T) {
	run := func(rawQuery string) (status int, called bool, search *string) {
		h := NewClientHandler(&mockClientService{getFn: func(f ClientServiceGetFilter) (*ClientServiceGetResult, error) {
			called, search = true, f.Search
			return &ClientServiceGetResult{}, nil
		}})
		w := httptest.NewRecorder()
		h.Get(w, withTenant(httptest.NewRequest(http.MethodGet, "/clients?"+rawQuery, nil)))
		return w.Code, called, search
	}

	status, called, got := run(url.Values{"search": {"50%_x"}, "page": {"1"}, "limit": {"10"}}.Encode())
	require.Equal(t, http.StatusOK, status)
	require.True(t, called)
	require.NotNil(t, got)
	assert.Equal(t, "50%_x", *got)

	_, _, got = run("page=1&limit=10")
	assert.Nil(t, got, "no parameter, no search")

	status, called, _ = run("search=" + strings.Repeat("é", 100))
	assert.Equal(t, http.StatusOK, status, "100 characters is the limit")
	assert.True(t, called)

	status, called, _ = run("search=" + strings.Repeat("é", 101))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.False(t, called, "an over-long term never reaches the service")
}

func TestClientRepository_FindPaginated_SearchMatchesAnyColumnInsideTheTenant(t *testing.T) {
	gdb, mock := newMockGormDBRegex(t)
	// One parenthesised OR group over name and display name, each bound to the
	// escaped, lower-cased term, ANDed with the tenant predicate.
	group := `\(\(LOWER\(clients\.name\) LIKE \$1 ESCAPE '\\'  *OR LOWER\(clients\.display_name\) LIKE \$2 ESCAPE '\\'\)\) AND clients\.tenant_id = \$3`
	mock.ExpectQuery(`SELECT count\(\*\) FROM "clients" WHERE `+group).
		WithArgs(driver.Value(`%100\%\_x%`), driver.Value(`%100\%\_x%`), int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT .* FROM "clients" WHERE ` + group).
		WillReturnRows(sqlmock.NewRows([]string{"client_id"}))

	term := "100%_X"
	_, err := NewClientRepository(gdb).FindPaginated(context.Background(), ClientRepositoryGetFilter{TenantID: 1, Search: &term, Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestClientFilterDTO_RefusesAnOverLongSearch(t *testing.T) {
	page := PaginationRequestDTO{Page: 1, Limit: 10}
	ok, long := strings.Repeat("a", 100), strings.Repeat("a", 101)
	assert.NoError(t, ClientFilterDTO{PaginationRequestDTO: page}.Validate())
	assert.NoError(t, ClientFilterDTO{Search: &ok, PaginationRequestDTO: page}.Validate())
	assert.Error(t, ClientFilterDTO{Search: &long, PaginationRequestDTO: page}.Validate())
}
