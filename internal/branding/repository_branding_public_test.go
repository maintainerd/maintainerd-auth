package branding

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

// The theming read must not carry the logo bytes: the response only needs
// logo_url, and the browser fetches the image from the cached logo endpoint. A
// SELECT * here costs up to 256 KB on every login page render, read and thrown
// away. The columns the page renders are proved against Postgres in
// tests/integration (PLT-058).
func TestFindPublicByID_LeavesOutTheLogoBytes(t *testing.T) {
	gdb, mock := newMockGormDBRegex(t)
	mock.ExpectQuery(`^SELECT .*"logo_url","branding"."logo_content_type".*"metadata".* FROM "branding" WHERE branding_id = \$1`).
		WillReturnRows(sqlmock.NewRows([]string{"branding_id"}).AddRow(5))

	_, err := NewBrandingRepository(gdb).FindPublicByID(context.Background(), 5)

	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
