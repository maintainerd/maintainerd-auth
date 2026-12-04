package branding

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSMSTemplateUpdateRequestDto_Validate(t *testing.T) {
	d := SMSTemplateUpdateRequestDTO{
		Message: "Your code is {{code}}",
	}
	assert.NoError(t, d.Validate())

	d.Message = ""
	require.Error(t, d.Validate())
}

func TestSMSTemplateUpdateStatusRequestDto_Validate(t *testing.T) {
	assert.NoError(t, SMSTemplateUpdateStatusRequestDTO{Status: shared.StatusActive}.Validate())
	assert.NoError(t, SMSTemplateUpdateStatusRequestDTO{Status: shared.StatusInactive}.Validate())
	require.Error(t, SMSTemplateUpdateStatusRequestDTO{Status: ""}.Validate())
	require.Error(t, SMSTemplateUpdateStatusRequestDTO{Status: "bad"}.Validate())
}

func TestSMSTemplateFilterDto_Validate(t *testing.T) {
	t.Run("valid with pagination", func(t *testing.T) {
		f := SMSTemplateFilterDTO{PaginationRequestDTO: validPagination()}
		assert.NoError(t, f.Validate())
	})

	t.Run("invalid status in list", func(t *testing.T) {
		f := SMSTemplateFilterDTO{
			PaginationRequestDTO: validPagination(),
			Status:               []string{"bad"},
		}
		require.Error(t, f.Validate())
	})

	t.Run("valid status list", func(t *testing.T) {
		f := SMSTemplateFilterDTO{
			PaginationRequestDTO: validPagination(),
			Status:               []string{shared.StatusActive},
		}
		assert.NoError(t, f.Validate())
	})
}
