package branding

import (
	"strings"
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

// PLT-046: subject and bodies are stored only when the mailer can render them.
func TestEmailTemplateUpdateRequestDto_ContentChecks(t *testing.T) {
	plain := func(s string) *string { return &s }
	valid := func() EmailTemplateUpdateRequestDTO {
		return EmailTemplateUpdateRequestDTO{Subject: "Your code", BodyHTML: "<p>{{.OTP}}</p>", BodyPlain: plain("Code: {{.OTP}}")}
	}

	t.Run("valid", func(t *testing.T) {
		assert.NoError(t, valid().Validate())
	})
	t.Run("a whitespace-only subject is refused", func(t *testing.T) {
		d := valid()
		d.Subject = "   "
		require.Error(t, d.Validate())
	})
	t.Run("a whitespace-only HTML body is refused", func(t *testing.T) {
		d := valid()
		d.BodyHTML = " \n "
		require.Error(t, d.Validate())
	})
	t.Run("an unparsable HTML body is refused with the parse error", func(t *testing.T) {
		d := valid()
		d.BodyHTML = "<p>{{.Unclosed</p>"
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "body_html")
		assert.Contains(t, err.Error(), "not a valid template")
	})
	t.Run("an unparsable plain body is refused", func(t *testing.T) {
		d := valid()
		d.BodyPlain = plain("{{if}}")
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "body_plain")
	})
	t.Run("an empty or absent plain body is allowed", func(t *testing.T) {
		d := valid()
		d.BodyPlain = nil
		assert.NoError(t, d.Validate())
		d.BodyPlain = plain("")
		assert.NoError(t, d.Validate())
	})
	t.Run("lengths count characters", func(t *testing.T) {
		d := valid()
		d.Subject = strings.Repeat("é", 255)
		assert.NoError(t, d.Validate())
		d.Subject = strings.Repeat("é", 256)
		require.Error(t, d.Validate())

		d = valid()
		d.BodyHTML = strings.Repeat("é", 100001)
		require.Error(t, d.Validate())
		d = valid()
		d.BodyPlain = plain(strings.Repeat("é", 100001))
		require.Error(t, d.Validate())
	})
}

func TestEmailTemplateSubjectIsPlain(t *testing.T) {
	d := EmailTemplateUpdateRequestDTO{Subject: "Your code", BodyHTML: "<p>{{.OTP}}</p>"}
	assert.NoError(t, d.Validate())
	d.Subject = "Code {{.OTP}}"
	assert.ErrorContains(t, d.Validate(), "sent as written")
	d.Subject = "Hi\r\nBcc: x@example.com"
	assert.ErrorContains(t, d.Validate(), "one line")
}
