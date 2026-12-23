package secpolicy

import (
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validIPRuleCreate() IPRestrictionRuleCreateRequestDTO {
	return IPRestrictionRuleCreateRequestDTO{
		Type:      shared.IPRuleTypeAllow,
		IPAddress: "192.168.1.1",
	}
}

func TestIPRestrictionRuleCreateRequestDto_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		assert.NoError(t, validIPRuleCreate().Validate())
	})

	t.Run("valid all types", func(t *testing.T) {
		for _, ruleType := range []string{shared.IPRuleTypeAllow, shared.IPRuleTypeDeny} {
			d := validIPRuleCreate()
			d.Type = ruleType
			assert.NoError(t, d.Validate(), "type: %s", ruleType)
		}
	})

	// TEN-021: the table CHECKs type IN ('allow','deny') and stores INET, so the
	// DTO matches it: legacy type names are refused up front (not a DB 500) and
	// IPv6 addresses and CIDR ranges are accepted.
	t.Run("legacy whitelist/blacklist types rejected", func(t *testing.T) {
		for _, ruleType := range []string{"whitelist", "blacklist"} {
			d := validIPRuleCreate()
			d.Type = ruleType
			require.Error(t, d.Validate(), ruleType)
		}
	})

	t.Run("ipv6 and CIDR accepted", func(t *testing.T) {
		for _, ip := range []string{"2001:db8::1", "203.0.113.0/24", "2001:db8::/32"} {
			d := validIPRuleCreate()
			d.IPAddress = ip
			assert.NoError(t, d.Validate(), ip)
		}
	})

	t.Run("description too long", func(t *testing.T) {
		d := validIPRuleCreate()
		d.Description = string(make([]byte, 501))
		require.Error(t, d.Validate())
	})

	t.Run("missing type", func(t *testing.T) {
		d := validIPRuleCreate()
		d.Type = ""
		require.Error(t, d.Validate())
	})

	t.Run("invalid type", func(t *testing.T) {
		d := validIPRuleCreate()
		d.Type = "block"
		require.Error(t, d.Validate())
	})

	t.Run("missing ip_address", func(t *testing.T) {
		d := validIPRuleCreate()
		d.IPAddress = ""
		require.Error(t, d.Validate())
	})

	t.Run("invalid ip_address format", func(t *testing.T) {
		d := validIPRuleCreate()
		d.IPAddress = "not-an-ip"
		require.Error(t, d.Validate())
	})

	t.Run("invalid status", func(t *testing.T) {
		d := validIPRuleCreate()
		bad := "pending"
		d.Status = &bad
		require.Error(t, d.Validate())
	})

	t.Run("valid inactive status", func(t *testing.T) {
		d := validIPRuleCreate()
		s := shared.StatusInactive
		d.Status = &s
		assert.NoError(t, d.Validate())
	})
}

func TestIPRestrictionRuleUpdateRequestDto_Validate(t *testing.T) {
	d := IPRestrictionRuleUpdateRequestDTO{
		Type:      shared.IPRuleTypeDeny,
		IPAddress: "10.0.0.1",
	}
	assert.NoError(t, d.Validate())

	d.Type = ""
	require.Error(t, d.Validate())
}

func TestIPRestrictionRuleUpdateStatusRequestDto_Validate(t *testing.T) {
	assert.NoError(t, IPRestrictionRuleUpdateStatusRequestDTO{Status: shared.StatusActive}.Validate())
	assert.NoError(t, IPRestrictionRuleUpdateStatusRequestDTO{Status: shared.StatusInactive}.Validate())
	require.Error(t, IPRestrictionRuleUpdateStatusRequestDTO{Status: ""}.Validate())
	require.Error(t, IPRestrictionRuleUpdateStatusRequestDTO{Status: "bad"}.Validate())
}

func TestIPRestrictionRuleFilterDto_Validate(t *testing.T) {
	t.Run("valid with pagination", func(t *testing.T) {
		f := IPRestrictionRuleFilterDTO{PaginationRequestDTO: validPagination()}
		assert.NoError(t, f.Validate())
	})

	t.Run("valid type filter", func(t *testing.T) {
		tp := shared.IPRuleTypeAllow
		f := IPRestrictionRuleFilterDTO{
			Type:                 &tp,
			PaginationRequestDTO: validPagination(),
		}
		assert.NoError(t, f.Validate())
	})

	t.Run("invalid type filter", func(t *testing.T) {
		tp := "block"
		f := IPRestrictionRuleFilterDTO{
			Type:                 &tp,
			PaginationRequestDTO: validPagination(),
		}
		require.Error(t, f.Validate())
	})

	t.Run("nil type allowed", func(t *testing.T) {
		f := IPRestrictionRuleFilterDTO{
			Type:                 nil,
			PaginationRequestDTO: validPagination(),
		}
		assert.NoError(t, f.Validate())
	})
}

// PLT-046: a description is stored as a person would read it: not blank, and
// bounded in characters, not bytes.
func TestIPRestrictionRuleDescription_ContentChecks(t *testing.T) {
	create := func(desc string) error {
		d := validIPRuleCreate()
		d.Description = desc
		return d.Validate()
	}
	update := func(desc string) error {
		return IPRestrictionRuleUpdateRequestDTO{Description: desc, Type: "deny", IPAddress: "203.0.113.4"}.Validate()
	}

	for name, validate := range map[string]func(string) error{"create": create, "update": update} {
		t.Run(name+" refuses a whitespace-only description", func(t *testing.T) {
			err := validate("   \t")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "blank")
		})
		t.Run(name+" accepts an empty description, as before", func(t *testing.T) {
			assert.NoError(t, validate(""))
		})
		t.Run(name+" counts characters", func(t *testing.T) {
			assert.NoError(t, validate(strings.Repeat("é", 500)), "500 two-byte characters fit")
			assert.Error(t, validate(strings.Repeat("é", 501)))
			assert.Error(t, validate(strings.Repeat("d", 5000)))
		})
	}
}
