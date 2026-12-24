package iam

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDepsTableNames(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "tenant", got: Tenant{}.TableName(), want: "tenants"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.got)
		})
	}
}
