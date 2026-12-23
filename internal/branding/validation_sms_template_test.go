package branding

import (
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSMSTemplateUpdateRequestDto_Validate(t *testing.T) {
	d := SMSTemplateUpdateRequestDTO{
		Message: "Your code is {{.OTP}}",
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

// PLT-046: a message is stored only when the sender can render it.
func TestSMSTemplateUpdateRequestDto_ContentChecks(t *testing.T) {
	msg := func(m string) error { return SMSTemplateUpdateRequestDTO{Message: m}.Validate() }

	t.Run("an unparsable template is refused with the parse error", func(t *testing.T) {
		err := msg("{{.OTP")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a valid template")
	})
	t.Run("a whitespace-only message is refused", func(t *testing.T) {
		require.Error(t, msg("   \n\t"))
	})
	t.Run("the limit counts characters", func(t *testing.T) {
		assert.NoError(t, msg(strings.Repeat("é", 1600)))
		err := msg(strings.Repeat("a", 1601))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "1600")
		require.Error(t, msg(strings.Repeat("a", 5000)))
	})
	t.Run("a template with its parameter parses and renders", func(t *testing.T) {
		require.NoError(t, msg("Your code is {{.OTP}}. Valid for {{.Minutes}} minutes."))
	})
}
