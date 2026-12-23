package iam

import (
	"context"
	"database/sql/driver"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// UIX-237: one `search` parameter matches ANY text column of a row, where the
// per-field filters are ANDed.

// handlerSearchCase drives one list handler and reports the search the service saw.
type handlerSearchCase struct {
	name string
	path string
	// call serves the request and returns the status, whether the service ran
	// and the search term it received.
	call func(r *http.Request) (status int, called bool, search *string)
}

func handlerSearchCases() []handlerSearchCase {
	return []handlerSearchCase{
		{"apis", "/apis", func(r *http.Request) (int, bool, *string) {
			var got *string
			called := false
			h := NewAPIHandler(&mockAPIService{getFn: func(f APIServiceGetFilter) (*APIServiceGetResult, error) {
				called, got = true, f.Search
				return &APIServiceGetResult{}, nil
			}})
			w := httptest.NewRecorder()
			h.Get(w, r)
			return w.Code, called, got
		}},
		{"permissions", "/permissions", func(r *http.Request) (int, bool, *string) {
			var got *string
			called := false
			h := NewPermissionHandler(&mockPermissionService{getFn: func(f PermissionServiceGetFilter) (*PermissionServiceGetResult, error) {
				called, got = true, f.Search
				return &PermissionServiceGetResult{}, nil
			}})
			w := httptest.NewRecorder()
			h.Get(w, r)
			return w.Code, called, got
		}},
		{"policies", "/policies", func(r *http.Request) (int, bool, *string) {
			var got *string
			called := false
			h := NewPolicyHandler(&mockPolicyService{getFn: func(f PolicyServiceGetFilter) (*PolicyServiceGetResult, error) {
				called, got = true, f.Search
				return &PolicyServiceGetResult{}, nil
			}})
			w := httptest.NewRecorder()
			h.Get(w, r)
			return w.Code, called, got
		}},
		{"services", "/services", func(r *http.Request) (int, bool, *string) {
			var got *string
			called := false
			h := NewServiceHandler(&mockServiceService{getFn: func(f ServiceServiceGetFilter) (*ServiceServiceGetResult, error) {
				called, got = true, f.Search
				return &ServiceServiceGetResult{}, nil
			}})
			w := httptest.NewRecorder()
			h.Get(w, r)
			return w.Code, called, got
		}},
	}
}

func TestListHandlers_SearchParameter(t *testing.T) {
	for _, tc := range handlerSearchCases() {
		t.Run(tc.name+" passes the term through", func(t *testing.T) {
			q := url.Values{"search": {"50%_x"}, "page": {"1"}, "limit": {"10"}}
			status, called, got := tc.call(withTenant(httptest.NewRequest(http.MethodGet, tc.path+"?"+q.Encode(), nil)))
			require.Equal(t, http.StatusOK, status)
			require.True(t, called)
			require.NotNil(t, got)
			assert.Equal(t, "50%_x", *got)
		})
		t.Run(tc.name+" without the parameter sends no search", func(t *testing.T) {
			status, called, got := tc.call(withTenant(httptest.NewRequest(http.MethodGet, tc.path+"?page=1&limit=10", nil)))
			require.Equal(t, http.StatusOK, status)
			require.True(t, called)
			assert.Nil(t, got)
		})
		t.Run(tc.name+" accepts a term of the maximum length", func(t *testing.T) {
			status, called, _ := tc.call(withTenant(httptest.NewRequest(http.MethodGet, tc.path+"?search="+strings.Repeat("é", 100), nil)))
			assert.Equal(t, http.StatusOK, status)
			assert.True(t, called)
		})
		t.Run(tc.name+" refuses an over-long term", func(t *testing.T) {
			status, called, _ := tc.call(withTenant(httptest.NewRequest(http.MethodGet, tc.path+"?search="+strings.Repeat("é", 101), nil)))
			assert.Equal(t, http.StatusBadRequest, status)
			assert.False(t, called, "the service never runs")
		})
	}
}

func TestListFilterDTOs_RefuseAnOverLongSearch(t *testing.T) {
	long, ok := strings.Repeat("a", 101), strings.Repeat("a", 100)
	page := PaginationRequestDTO{Page: 1, Limit: 10}
	for name, validate := range map[string]func(s *string) error{
		"API":        func(s *string) error { return APIFilterDTO{Search: s, PaginationRequestDTO: page}.Validate() },
		"permission": func(s *string) error { return PermissionFilterDTO{Search: s, PaginationRequestDTO: page}.Validate() },
		"policy":     func(s *string) error { return PolicyFilterDTO{Search: s, PaginationRequestDTO: page}.Validate() },
		"service":    func(s *string) error { return ServiceFilterDTO{Search: s, PaginationRequestDTO: page}.Validate() },
	} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, validate(nil))
			assert.NoError(t, validate(&ok))
			assert.Error(t, validate(&long))
		})
	}
}

// searchRepoCase runs one FindPaginated and returns the error.
type searchRepoCase struct {
	name    string
	table   string
	columns int // text columns the search ORs
	run     func(db *gorm.DB, search string) error
}

func searchRepoCases() []searchRepoCase {
	tenant := tenantID
	return []searchRepoCase{
		{"apis", "apis", 4, func(db *gorm.DB, s string) error {
			_, err := NewAPIRepository(db).FindPaginated(context.Background(), APIRepositoryGetFilter{TenantID: tenant, Search: &s, Page: 1, Limit: 10})
			return err
		}},
		{"permissions", "permissions", 2, func(db *gorm.DB, s string) error {
			_, err := NewPermissionRepository(db).FindPaginated(context.Background(), PermissionRepositoryGetFilter{TenantID: tenant, Search: &s, Page: 1, Limit: 10})
			return err
		}},
		{"policies", "policies", 3, func(db *gorm.DB, s string) error {
			_, err := NewPolicyRepository(db).FindPaginated(context.Background(), PolicyRepositoryGetFilter{TenantID: tenant, Search: &s, Page: 1, Limit: 10})
			return err
		}},
		{"services", "services", 4, func(db *gorm.DB, s string) error {
			_, err := NewServiceRepository(db).FindPaginated(context.Background(), ServiceRepositoryGetFilter{TenantID: &tenant, Search: &s, Page: 1, Limit: 10})
			return err
		}},
	}
}

func TestListRepositories_SearchMatchesAnyColumnInsideTheTenant(t *testing.T) {
	for _, tc := range searchRepoCases() {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			// The count and the select both carry the tenant predicate and then ONE
			// parenthesised OR group over the columns with ESCAPE, every pattern
			// bound to the escaped, lower-cased term. A per-field filter would AND.
			var args []driver.Value
			for i := 0; i < tc.columns; i++ {
				args = append(args, `%100\%\_x%`)
			}
			args = append(args, tenantID)
			group := `\(\(LOWER\([a-z_.]+\) LIKE \$\d+ ESCAPE '\\'( OR LOWER\([a-z_.]+\) LIKE \$\d+ ESCAPE '\\'){` + strconv.Itoa(tc.columns-1) + `}\)\)`
			mock.ExpectQuery(`SELECT count\(\*\) FROM "` + tc.table + `" WHERE ` + group + `.*tenant_id`).
				WithArgs(args...).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			mock.ExpectQuery(`SELECT .* FROM "` + tc.table + `" WHERE ` + group + `.*tenant_id`).
				WillReturnRows(sqlmock.NewRows([]string{"x"}))

			require.NoError(t, tc.run(db, "100%_X"))
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
