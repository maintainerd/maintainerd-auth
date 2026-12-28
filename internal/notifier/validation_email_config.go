package notifier

import (
	"net"
	"net/url"
	"regexp"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
)

// logoURLMaxLength is the most characters a logo URL may hold.
const logoURLMaxLength = 2048

// Trim removes the whitespace around the values a person types into a form: a
// padded host fails to resolve at send time and a padded address is not an
// address (PLT-047). The password is never trimmed: it is a secret, and a space
// in it may be meant.
func (r *EmailConfigUpdateRequestDTO) Trim() {
	r.Provider = strings.TrimSpace(r.Provider)
	r.Host = strings.TrimSpace(r.Host)
	r.Username = strings.TrimSpace(r.Username)
	r.FromAddress = strings.TrimSpace(r.FromAddress)
	r.FromName = strings.TrimSpace(r.FromName)
	r.ReplyTo = strings.TrimSpace(r.ReplyTo)
	r.Encryption = strings.TrimSpace(r.Encryption)
	r.LogoURL = strings.TrimSpace(r.LogoURL)
}

// httpURLRule accepts an absolute http or https URL. The logo URL is rendered into
// template mail as {{.LogoURL}}, so a javascript: or data: URL must not be stored.
var httpURLRule = validation.By(func(value any) error {
	raw, _ := value.(string)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return validation.NewError("validation_http_url", "Logo URL must be an http or https URL")
	}
	return nil
})

// Validate validates the email config update request.
func (r EmailConfigUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Provider,
			validation.Required.Error("Provider is required"),
			// maintainerd delivers over SMTP only; any provider (SES, Mailgun,
			// SendGrid, …) is reached through its SMTP relay.
			validation.In("smtp").Error("Provider must be smtp"),
		),
		validation.Field(&r.FromAddress,
			validation.Required.Error("From address is required"),
			valid.Email.Error("From address must be a valid email"),
			validation.RuneLength(1, 255).Error("From address must not exceed 255 characters"),
		),
		validation.Field(&r.FromName,
			validation.RuneLength(0, 255).Error("From name must not exceed 255 characters"),
		),
		validation.Field(&r.ReplyTo,
			validation.When(r.ReplyTo != "", valid.Email.Error("Reply-to must be a valid email")),
			validation.RuneLength(0, 255).Error("Reply-to must not exceed 255 characters"),
		),
		validation.Field(&r.Encryption,
			validation.When(r.Encryption != "", validation.In("tls", "ssl", "none").Error("Encryption must be one of: tls, ssl, none")),
		),
		validation.Field(&r.Host,
			validation.RuneLength(0, 255).Error("Host must not exceed 255 characters"),
			validation.By(mailHost),
		),
		validation.Field(&r.Port,
			validation.When(r.Port != 0, validation.Min(1), validation.Max(65535).Error("Port must be between 1 and 65535")),
		),
		validation.Field(&r.Username,
			validation.RuneLength(0, 255).Error("Username must not exceed 255 characters"),
		),
		validation.Field(&r.LogoURL,
			validation.RuneLength(0, logoURLMaxLength).Error("Logo URL must not exceed 2048 characters"),
			httpURLRule,
		),
	)
}

var hostNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_.-]*[A-Za-z0-9_])?\.?$`)

// mailHost refuses what can never be dialled: a URL, a host:port or a text with
// spaces. Saved, it stopped every email and nobody was told. Empty stays allowed:
// it is a configuration that is not finished yet.
func mailHost(value any) error {
	host, _ := value.(string)
	if host == "" || net.ParseIP(host) != nil || hostNamePattern.MatchString(host) {
		return nil
	}
	return validation.NewError("validation_mail_host", "Host must be a server name such as smtp.example.com, without https://, port or spaces")
}
