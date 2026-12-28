package notifier

import (
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validSMSConfigUpdate() SMSConfigUpdateRequestDTO {
	return SMSConfigUpdateRequestDTO{
		Provider:   "twilio",
		AccountSID: "AC123",
		AuthToken:  "token123",
		FromNumber: "+15551234567",
		SenderID:   "MySender",
		Region:     "ap-southeast-1",
	}
}

func TestSMSConfigUpdateRequestDTO_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		assert.NoError(t, validSMSConfigUpdate().Validate())
	})

	t.Run("valid all providers", func(t *testing.T) {
		for _, p := range []string{"twilio", "sns", "vonage"} {
			d := validSMSConfigUpdate()
			d.Provider = p
			assert.NoError(t, d.Validate(), "provider: %s", p)
		}
	})

	// PLT-065: a configuration that can never send is refused, on the field.
	t.Run("what each provider needs", func(t *testing.T) {
		for name, tc := range map[string]struct {
			change func(*SMSConfigUpdateRequestDTO)
			want   string
		}{
			"twilio without account": {func(d *SMSConfigUpdateRequestDTO) { d.AccountSID = "" }, "Account SID is required"},
			"twilio without number":  {func(d *SMSConfigUpdateRequestDTO) { d.FromNumber = "" }, "From number is required"},
			"vonage without key":     {func(d *SMSConfigUpdateRequestDTO) { d.Provider, d.AccountSID = "vonage", "" }, "API key is required"},
			"vonage without sender":  {func(d *SMSConfigUpdateRequestDTO) { d.Provider, d.FromNumber, d.SenderID = "vonage", "", "" }, "From number or sender ID"},
			"sns without region":     {func(d *SMSConfigUpdateRequestDTO) { d.Provider, d.Region = "sns", "" }, "Region is required"},
			"sns with a wrong one":   {func(d *SMSConfigUpdateRequestDTO) { d.Provider, d.Region = "sns", "Singapore" }, "must be an AWS region"},
			"sender id with spaces":  {func(d *SMSConfigUpdateRequestDTO) { d.Provider, d.SenderID = "sns", "My App" }, "1 to 11 letters"},
			"sender id too long":     {func(d *SMSConfigUpdateRequestDTO) { d.Provider, d.SenderID = "sns", "AcmeCorporation" }, "1 to 11 letters"},
			"sender id only digits":  {func(d *SMSConfigUpdateRequestDTO) { d.Provider, d.SenderID = "vonage", "12345" }, "1 to 11 letters"},
		} {
			d := validSMSConfigUpdate()
			tc.change(&d)
			assert.ErrorContains(t, d.Validate(), tc.want, name)
		}
	})

	t.Run("missing provider", func(t *testing.T) {
		d := validSMSConfigUpdate()
		d.Provider = ""
		require.Error(t, d.Validate())
	})

	// PLT-006: messagebird has no implementation; log is development-only.
	t.Run("messagebird rejected", func(t *testing.T) {
		d := validSMSConfigUpdate()
		d.Provider = "messagebird"
		require.Error(t, d.Validate())
	})

	t.Run("log only in development", func(t *testing.T) {
		orig := config.AppEnv
		t.Cleanup(func() { config.AppEnv = orig })
		d := validSMSConfigUpdate()
		d.Provider = "log"
		config.AppEnv = "production"
		require.Error(t, d.Validate())
		config.AppEnv = "development"
		require.NoError(t, d.Validate())
	})

	// UIX-010: the config response lists exactly what Validate accepts.
	t.Run("allowed providers follow the environment", func(t *testing.T) {
		orig := config.AppEnv
		t.Cleanup(func() { config.AppEnv = orig })
		config.AppEnv = "production"
		assert.Equal(t, []string{"twilio", "sns", "vonage"}, toSMSConfigResponseDTO(&SMSConfigServiceDataResult{}).AllowedProviders)
		config.AppEnv = "development"
		assert.Contains(t, toSMSConfigResponseDTO(&SMSConfigServiceDataResult{}).AllowedProviders, "log")
	})

	t.Run("invalid provider", func(t *testing.T) {
		d := validSMSConfigUpdate()
		d.Provider = "unknown"
		require.Error(t, d.Validate())
	})

	t.Run("account_sid too long", func(t *testing.T) {
		d := validSMSConfigUpdate()
		d.AccountSID = strings.Repeat("a", 256)
		require.Error(t, d.Validate())
	})

	t.Run("from_number too long", func(t *testing.T) {
		d := validSMSConfigUpdate()
		d.FromNumber = strings.Repeat("1", 51)
		require.Error(t, d.Validate())
	})

	t.Run("sender_id too long", func(t *testing.T) {
		d := validSMSConfigUpdate()
		d.SenderID = strings.Repeat("a", 51)
		require.Error(t, d.Validate())
	})
}

// PLT-047: the API refuses what the form refuses.
func TestSMSConfigUpdateRequestDTO_FromNumberAndLimit(t *testing.T) {
	t.Run("a malformed from number is refused", func(t *testing.T) {
		for _, bad := range []string{"abc", "12", "+", "++15551234567", "0123456789"} {
			d := validSMSConfigUpdate()
			d.FromNumber = bad
			err := d.Validate()
			require.Error(t, err, bad)
			assert.Contains(t, err.Error(), "from_number", bad)
		}
	})
	t.Run("phone numbers the form accepts pass", func(t *testing.T) {
		for _, ok := range []string{"+15551234567", "15551234567", "555-123-4567"} {
			d := validSMSConfigUpdate()
			d.FromNumber = ok
			assert.NoError(t, d.Validate(), ok)
		}
	})
	t.Run("a negative daily limit is refused, zero and positive pass", func(t *testing.T) {
		neg, zero, pos := -5, 0, 1000
		d := validSMSConfigUpdate()
		d.DailySendLimit = &neg
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "daily_send_limit")
		d.DailySendLimit = &zero
		assert.NoError(t, d.Validate())
		d.DailySendLimit = &pos
		assert.NoError(t, d.Validate())
		d.DailySendLimit = nil
		assert.NoError(t, d.Validate())
	})
	t.Run("Trim cleans the typed values and leaves the token", func(t *testing.T) {
		d := SMSConfigUpdateRequestDTO{Provider: " twilio ", AccountSID: " AC1 ", AuthToken: " tok ", FromNumber: " +15551234567 ", SenderID: " Me "}
		d.Trim()
		assert.Equal(t, "twilio", d.Provider)
		assert.Equal(t, "AC1", d.AccountSID)
		assert.Equal(t, " tok ", d.AuthToken)
		assert.Equal(t, "+15551234567", d.FromNumber)
		assert.Equal(t, "Me", d.SenderID)
		assert.NoError(t, d.Validate())
	})
}
