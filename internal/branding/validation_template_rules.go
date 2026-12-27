package branding

import (
	"fmt"
	htmltemplate "html/template"
	"regexp"
	"strings"
	texttemplate "text/template"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// Bounds, in characters, on stored template content. An SMS is segmented by the
// carrier (70 or 160 characters a segment); 1600 is ten segments.
const (
	smsMessageMaxLength   = 1600
	emailSubjectMaxLength = 255
	emailBodyMaxLength    = 100000
)

// notBlank refuses a text that is empty or only whitespace. validation.Required
// accepts "   ", which then reaches the recipient as a blank subject or message.
func notBlank(message string) validation.RuleFunc {
	return func(value any) error {
		s, _ := value.(string)
		if strings.TrimSpace(s) == "" {
			return validation.NewError("validation_blank", message)
		}
		return nil
	}
}

// plainSubject refuses what a subject cannot hold: it is sent as written, so a
// variable would reach the recipient as "{{.OTP}}", and it is one header line.
func plainSubject(value any) error {
	s, _ := value.(string)
	if strings.Contains(s, "{{") {
		return validation.NewError("validation_subject", "Subject is sent as written: variables work only in the content")
	}
	if strings.ContainsAny(s, "\r\n") {
		return validation.NewError("validation_subject", "Subject must be one line")
	}
	return nil
}

// parsesAsHTMLTemplate refuses a body html/template cannot parse: it is what the
// mailer parses for the HTML part, so a body that fails here would fail at send
// time, when a user is waiting for a code (PLT-046).
func parsesAsHTMLTemplate(field string) validation.RuleFunc {
	return func(value any) error {
		s, _ := value.(string)
		if _, err := htmltemplate.New("html").Parse(s); err != nil {
			return validation.NewError("validation_template", fmt.Sprintf("%s is not a valid template: %s", field, templateFault(err)))
		}
		return nil
	}
}

// parsesAsTextTemplate is parsesAsHTMLTemplate for the plain-text part and the
// SMS message, which the sender parses with text/template.
func parsesAsTextTemplate(field string) validation.RuleFunc {
	return func(value any) error {
		s, ok := value.(string)
		if !ok {
			// A *string for the optional plain part: absent or empty is skipped.
			p, isPtr := value.(*string)
			if !isPtr || p == nil {
				return nil
			}
			s = *p
		}
		if s == "" {
			return nil
		}
		if _, err := texttemplate.New("text").Parse(s); err != nil {
			return validation.NewError("validation_template", fmt.Sprintf("%s is not a valid template: %s", field, templateFault(err)))
		}
		return nil
	}
}

var templateErrorPrefix = regexp.MustCompile(`^template: \w+:(\d+)(:\d+)?: `)

// templateFault turns "template: html:3: unexpected EOF" into "line 3: unexpected EOF".
func templateFault(err error) string {
	return templateErrorPrefix.ReplaceAllString(err.Error(), "line $1: ")
}
