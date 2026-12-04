package branding

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmailTemplateUpdateRequestDto_Validate(t *testing.T) {
	d := EmailTemplateUpdateRequestDTO{
		Subject:  "Updated subject",
		BodyHTML: "<h1>Updated!</h1>",
	}
	assert.NoError(t, d.Validate())

	d.Subject = ""
	require.Error(t, d.Validate())
}

func TestEmailTemplateUpdateStatusRequestDto_Validate(t *testing.T) {
	assert.NoError(t, EmailTemplateUpdateStatusRequestDTO{Status: shared.StatusActive}.Validate())
	assert.NoError(t, EmailTemplateUpdateStatusRequestDTO{Status: shared.StatusInactive}.Validate())
	require.Error(t, EmailTemplateUpdateStatusRequestDTO{Status: ""}.Validate())
	require.Error(t, EmailTemplateUpdateStatusRequestDTO{Status: "bad"}.Validate())
}

func TestEmailTemplateFilterDto_Validate(t *testing.T) {
	t.Run("valid with pagination", func(t *testing.T) {
		f := EmailTemplateFilterDTO{PaginationRequestDTO: validPagination()}
		assert.NoError(t, f.Validate())
	})

	t.Run("invalid status in list", func(t *testing.T) {
		f := EmailTemplateFilterDTO{
			PaginationRequestDTO: validPagination(),
			Status:               []string{"bad"},
		}
		require.Error(t, f.Validate())
	})

	t.Run("valid status list", func(t *testing.T) {
		f := EmailTemplateFilterDTO{
			PaginationRequestDTO: validPagination(),
			Status:               []string{shared.StatusActive, shared.StatusInactive},
		}
		assert.NoError(t, f.Validate())
	})
}
