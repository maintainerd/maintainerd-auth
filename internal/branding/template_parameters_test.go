package branding

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckTemplateParameters(t *testing.T) {
	doc := "| `{{.InviteURL}}` | link |\n| `{{.LogoURL}}` | logo |"
	check := func(name string, doc *string, html, plain string) error {
		return checkTemplateParameters(name, doc,
			templatePart{field: "body_html", text: html, html: true},
			templatePart{field: "body_plain", text: plain})
	}
	good := `{{if .LogoURL}}<img src="{{.LogoURL}}">{{end}}<a href="{{.InviteURL}}">{{.Organization}}</a>`

	assert.NoError(t, check("user:invite", &doc, good, "Go to {{.InviteURL}}"))
	assert.NoError(t, check("user:invite", &doc, good, ""), "the plain part is optional")
	assert.NoError(t, check("user:invite", nil, "<p>{{.Any}}</p>", ""), "nothing to check against")
	assert.NoError(t, check("user:device:approved", &doc, "<p>Hello</p>", ""), "no link or code belongs in this one")

	for _, body := range []string{
		"<p>{{.Nope}} {{.InviteURL}}</p>",
		`<p>{{template "x"}}{{.InviteURL}}</p>`,
	} {
		assert.ErrorContains(t, check("user:invite", &doc, body, ""), "body_html cannot be filled in", body)
	}
	for _, body := range []string{"<p>Welcome</p>", "<!-- {{.InviteURL}} --><p>Welcome</p>", "{{if false}}{{.InviteURL}}{{end}}"} {
		assert.ErrorContains(t, check("user:invite", &doc, body, ""), "body_html must contain {{.InviteURL}}", body)
	}
	assert.ErrorContains(t, check("user:invite", &doc, good, "Welcome"), "body_plain must contain {{.InviteURL}}")
}
