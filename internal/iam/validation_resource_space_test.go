package iam

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A resource with a space can never match a request, so it is refused like an
// action with one.
func TestPolicyStatement_ResourceWithoutSpaces(t *testing.T) {
	st := func(r string) error {
		return PolicyStatement{Effect: "allow", Action: []string{"a:read"}, Resource: []string{r}}.Validate()
	}
	assert.NoError(t, st("orders/*"))
	assert.ErrorContains(t, st("x y"), "Statement resource must not contain spaces")
}
