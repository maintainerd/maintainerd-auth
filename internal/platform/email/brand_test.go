package email

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

type brandedSource struct{ brand Brand }

func (b brandedSource) EmailBrand(context.Context, int64) Brand { return b.brand }

func TestRender_HasTheBrand(t *testing.T) {
	body := `{{if .LogoURL}}<img src="{{.LogoURL}}">{{end}}<a style="background: {{.BrandColor}}; color: {{.BrandTextColor}}" href="{{.URL}}">{{.CompanyName}}</a>`
	data := struct{ URL, LogoURL string }{URL: "https://example.com/go", LogoURL: "https://example.com/settings.png"}

	t.Run("of the theme", func(t *testing.T) {
		brand := BrandFrom(context.Background(), brandedSource{Brand{LogoURL: "https://example.com/theme.png", CompanyName: "Acme", Color: "#ffdd00", TextColor: "#0f172a"}}, 1)
		out, err := Render(StoredTemplate{BodyHTML: body}, brand, data)
		require.NoError(t, err)
		assert.Contains(t, out.BodyHTML, `background: #ffdd00; color: #0f172a`)
		assert.Contains(t, out.BodyHTML, "theme.png")
		assert.Contains(t, out.BodyHTML, "Acme")
	})

	t.Run("or the default look, with the logo of the email settings", func(t *testing.T) {
		out, err := Render(StoredTemplate{BodyHTML: body}, BrandFrom(context.Background(), nil, 1), data)
		require.NoError(t, err)
		assert.Contains(t, out.BodyHTML, "background: "+DefaultBrand.Color)
		assert.Contains(t, out.BodyHTML, "settings.png")
	})

	t.Run("and an uploaded logo has a full address", func(t *testing.T) {
		brand := BrandFrom(context.Background(), brandedSource{Brand{LogoURL: "/public/branding/images/1"}}, 1)
		assert.Equal(t, strings.TrimRight(config.AppPublicHostname, "/")+"/api/v1/public/branding/images/1", brand.LogoURL)
	})

	t.Run("and an unknown variable is still an error", func(t *testing.T) {
		_, err := Render(StoredTemplate{BodyHTML: "{{.Nope}}"}, DefaultBrand, data)
		assert.Error(t, err)
	})
}
