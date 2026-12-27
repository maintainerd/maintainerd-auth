package notifier

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validEmailConfigUpdate() EmailConfigUpdateRequestDTO {
	return EmailConfigUpdateRequestDTO{
		Provider:    "smtp",
		Host:        "smtp.example.com",
		Port:        587,
		Username:    "user",
		Password:    "pass",
		FromAddress: "noreply@example.com",
		FromName:    "Acme",
		ReplyTo:     "support@example.com",
		Encryption:  "tls",
	}
}

func TestEmailConfigUpdateRequestDTO_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		assert.NoError(t, validEmailConfigUpdate().Validate())
	})

	t.Run("smtp is the only valid provider", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Provider = "smtp"
		assert.NoError(t, d.Validate())
	})

	t.Run("rejects former SaaS providers (SMTP-only now)", func(t *testing.T) {
		for _, p := range []string{"ses", "sendgrid", "mailgun", "postmark", "resend"} {
			d := validEmailConfigUpdate()
			d.Provider = p
			assert.Error(t, d.Validate(), "provider: %s", p)
		}
	})

	t.Run("valid all encryption types", func(t *testing.T) {
		for _, e := range []string{"tls", "ssl", "none"} {
			d := validEmailConfigUpdate()
			d.Encryption = e
			assert.NoError(t, d.Validate(), "encryption: %s", e)
		}
	})

	t.Run("empty encryption allowed", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Encryption = ""
		assert.NoError(t, d.Validate())
	})

	t.Run("missing provider", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Provider = ""
		require.Error(t, d.Validate())
	})

	t.Run("invalid provider", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Provider = "unknown"
		require.Error(t, d.Validate())
	})

	t.Run("missing from_address", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.FromAddress = ""
		require.Error(t, d.Validate())
	})

	t.Run("invalid from_address", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.FromAddress = "not-an-email"
		require.Error(t, d.Validate())
	})

	t.Run("from_address too long", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.FromAddress = strings.Repeat("a", 250) + "@b.com"
		require.Error(t, d.Validate())
	})

	t.Run("from_name too long", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.FromName = strings.Repeat("a", 256)
		require.Error(t, d.Validate())
	})

	t.Run("invalid reply_to", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.ReplyTo = "not-an-email"
		require.Error(t, d.Validate())
	})

	t.Run("reply_to too long", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.ReplyTo = strings.Repeat("a", 250) + "@b.com"
		require.Error(t, d.Validate())
	})

	t.Run("invalid encryption", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Encryption = "starttls"
		require.Error(t, d.Validate())
	})

	t.Run("host too long", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Host = strings.Repeat("a", 256)
		require.Error(t, d.Validate())
	})

	t.Run("username too long", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Username = strings.Repeat("a", 256)
		require.Error(t, d.Validate())
	})

	t.Run("empty reply_to allowed", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.ReplyTo = ""
		assert.NoError(t, d.Validate())
	})

	t.Run("port zero allowed", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Port = 0
		assert.NoError(t, d.Validate())
	})

	t.Run("port valid", func(t *testing.T) {
		for _, p := range []int{1, 25, 465, 587, 65535} {
			d := validEmailConfigUpdate()
			d.Port = p
			assert.NoError(t, d.Validate(), "port: %d", p)
		}
	})

	t.Run("port exceeds max", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Port = 65536
		require.Error(t, d.Validate())
	})

	t.Run("port negative", func(t *testing.T) {
		d := validEmailConfigUpdate()
		d.Port = -1
		require.Error(t, d.Validate())
	})
}

// PLT-047: the logo URL is rendered into mail as {{.LogoURL}}; only http(s) is stored.
func TestEmailConfigUpdateRequestDTO_LogoURL(t *testing.T) {
	logo := func(u string) error {
		d := validEmailConfigUpdate()
		d.LogoURL = u
		return d.Validate()
	}
	for _, ok := range []string{"", "https://cdn.example.com/logo.png", "http://example.com/a.png"} {
		assert.NoError(t, logo(ok), ok)
	}
	for _, bad := range []string{"javascript:alert(1)", "data:text/html;base64,AAAA", "ftp://example.com/logo.png", "//example.com/logo.png", "https://", "not a url"} {
		err := logo(bad)
		require.Error(t, err, bad)
		assert.Contains(t, err.Error(), "logo_url", bad)
	}
	t.Run("the length counts characters", func(t *testing.T) {
		assert.NoError(t, logo("https://example.com/"+strings.Repeat("é", 2048-len("https://example.com/"))))
		require.Error(t, logo("https://example.com/"+strings.Repeat("a", 2049-len("https://example.com/"))))
	})
}

func TestEmailConfigUpdateRequestDTO_Trim(t *testing.T) {
	d := EmailConfigUpdateRequestDTO{
		Provider: " smtp ", Host: "  smtp.qa.example  ", Username: " user ", Password: " keep spaces ",
		FromAddress: "  noreply@qa.example ", FromName: " QA ", ReplyTo: " r@qa.example ", Encryption: " tls ", LogoURL: " https://x.example/l.png ",
	}
	d.Trim()
	assert.Equal(t, "smtp", d.Provider)
	assert.Equal(t, "smtp.qa.example", d.Host)
	assert.Equal(t, "user", d.Username)
	assert.Equal(t, " keep spaces ", d.Password, "a secret is stored as sent")
	assert.Equal(t, "noreply@qa.example", d.FromAddress)
	assert.Equal(t, "QA", d.FromName)
	assert.Equal(t, "r@qa.example", d.ReplyTo)
	assert.Equal(t, "tls", d.Encryption)
	assert.Equal(t, "https://x.example/l.png", d.LogoURL)
	assert.NoError(t, d.Validate())
}

func TestEmailConfigHostShape(t *testing.T) {
	for host, ok := range map[string]bool{
		"smtp.example.com": true, "mail_server": true, "127.0.0.1": true, "::1": true, "": true, "smtp.example.com.": true,
		"https://smtp.example.com": false, "smtp.example.com:587": false, "smtp example com": false, "smtp.example.com/x": false, "-smtp": false,
	} {
		d := validEmailConfigUpdate()
		d.Host = host
		assert.Equal(t, ok, d.Validate() == nil, host)
	}
}
