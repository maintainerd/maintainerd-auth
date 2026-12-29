package branding

import (
	"fmt"
	htmltemplate "html/template"
	"io"
	"regexp"
	"strings"
	texttemplate "text/template"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// essentialParameter is the one variable a message is useless without: the link
// to follow or the code to type. Keyed by template name.
var essentialParameter = map[string]string{
	"user:invite":             "InviteURL",
	"user:password:reset":     "ResetURL",
	"user:magic_link":         "MagicLinkURL",
	"user:email:verification": "OTP",
	"user:email:change":       "OTP",
	"user:mfa:enroll":         "OTP",
	"user:mfa:stepup":         "OTP",
	"user:ciba:notification":  "ApproveURL",
	"sms:login:otp":           "OTP",
	"sms:mfa:stepup":          "OTP",
	"sms:mfa:enroll":          "OTP",
}

// laterParameters were added to a template after some tenants got theirs, so
// their stored parameter list does not name them.
var laterParameters = map[string][]string{
	"user:invite":            {"Organization"},
	"user:ciba:notification": {"ApproveURL"},
}

// brandParameters are in every email: the look of the active theme (UIX-388).
var brandParameters = []string{"LogoURL", "CompanyName", "BrandColor", "BrandTextColor"}

var documentedParameter = regexp.MustCompile(`\{\{\s*\.(\w+)\s*\}\}`)

// templatePart is one stored text of a template and the request field it came in.
type templatePart struct {
	field string
	text  string
	html  bool
}

// checkTemplateParameters fills the parts the way the sender does. A variable
// the sender does not know fails there, when a person waits for the message, and
// a message without its link or code cannot be acted on. Both are refused here.
func checkTemplateParameters(name string, parametersDoc *string, parts ...templatePart) error {
	if parametersDoc == nil {
		return nil // nothing says which variables exist
	}
	sample := map[string]any{}
	for _, m := range documentedParameter.FindAllStringSubmatch(*parametersDoc, -1) {
		sample[m[1]] = "sample" + m[1]
	}
	for _, p := range laterParameters[name] {
		sample[p] = "sample" + p
	}
	if !strings.HasPrefix(name, "sms:") {
		for _, p := range brandParameters {
			sample[p] = "sample" + p
		}
	}
	for _, part := range parts {
		if strings.TrimSpace(part.text) == "" {
			continue
		}
		var out strings.Builder
		if err := fillPart(&out, part, sample); err != nil {
			return apperror.NewValidation(fmt.Sprintf("%s cannot be filled in: use only the variables listed for this template", part.field))
		}
		if p := essentialParameter[name]; p != "" && !strings.Contains(out.String(), "sample"+p) {
			return apperror.NewValidation(fmt.Sprintf("%s must contain {{.%s}}: without it the recipient cannot go on", part.field, p))
		}
	}
	return nil
}

func fillPart(w io.Writer, part templatePart, sample map[string]any) error {
	if part.html {
		t, err := htmltemplate.New("html").Option("missingkey=error").Parse(part.text)
		if err != nil {
			return err
		}
		return t.Execute(w, sample)
	}
	t, err := texttemplate.New("text").Option("missingkey=error").Parse(part.text)
	if err != nil {
		return err
	}
	return t.Execute(w, sample)
}
