package branding

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
)

type stubEmailTemplates struct {
	own, system *EmailTemplate
	err         error
}

func (s stubEmailTemplates) FindByNameAndTenantID(context.Context, string, int64) (*EmailTemplate, error) {
	return s.own, nil
}
func (s stubEmailTemplates) FindByName(context.Context, string) (*EmailTemplate, error) {
	return s.system, s.err
}

func TestRenderEmail(t *testing.T) {
	render := func(s stubEmailTemplates) (*email.RenderedEmail, error) {
		return RenderEmail(context.Background(), s, "user:invite", 7, map[string]string{"Link": "https://x.test/?a=1&b=2"})
	}
	plain := "{{.Link}}"
	own := &EmailTemplate{Subject: "own", BodyHTML: `<a href="{{.Link}}">x</a>`, BodyPlain: &plain}
	system := &EmailTemplate{Subject: "system", BodyHTML: "x"}

	got, err := render(stubEmailTemplates{own: own, system: system})
	require.NoError(t, err)
	assert.Equal(t, "own", got.Subject)
	assert.Equal(t, "https://x.test/?a=1&b=2", got.BodyPlain, "the plain part is not HTML")

	got, err = render(stubEmailTemplates{system: system})
	require.NoError(t, err)
	assert.Equal(t, "system", got.Subject, "a tenant without its own uses the system tenant's")

	_, err = render(stubEmailTemplates{})
	require.ErrorIs(t, err, email.ErrTemplateNotFound)
	down := errors.New("db down")
	_, err = render(stubEmailTemplates{err: down})
	require.ErrorIs(t, err, down)
	_, err = render(stubEmailTemplates{own: &EmailTemplate{BodyHTML: "{{"}})
	require.Error(t, err)
}
