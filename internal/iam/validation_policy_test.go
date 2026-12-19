package iam

import (
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func validPolicyDoc() datatypes.JSON {
	return datatypes.JSON(`{"version":"v1","statement":[{"effect":"allow","action":["user:*"],"resource":["auth:*"]}]}`)
}

func TestPolicyDocument_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		d := PolicyDocument{
			Version:   "v1",
			Statement: []PolicyStatement{{Effect: shared.PolicyEffectAllow, Action: []string{"user:*"}, Resource: []string{"auth:*"}}},
		}
		assert.NoError(t, d.Validate())
	})

	t.Run("missing version", func(t *testing.T) {
		d := PolicyDocument{Statement: []PolicyStatement{{Effect: shared.PolicyEffectAllow, Action: []string{"x"}, Resource: []string{"y"}}}}
		require.Error(t, d.Validate())
	})

	t.Run("missing statement", func(t *testing.T) {
		d := PolicyDocument{Version: "v1"}
		require.Error(t, d.Validate())
	})
}

func TestPolicyStatement_Validate(t *testing.T) {
	t.Run("valid allow", func(t *testing.T) {
		s := PolicyStatement{Effect: shared.PolicyEffectAllow, Action: []string{"user:*"}, Resource: []string{"auth:*"}}
		assert.NoError(t, s.Validate())
	})

	t.Run("valid deny", func(t *testing.T) {
		s := PolicyStatement{Effect: shared.PolicyEffectDeny, Action: []string{"role:delete"}, Resource: []string{"auth:roles"}}
		assert.NoError(t, s.Validate())
	})

	t.Run("invalid effect", func(t *testing.T) {
		s := PolicyStatement{Effect: "maybe", Action: []string{"user:*"}, Resource: []string{"auth:*"}}
		require.Error(t, s.Validate())
	})

	t.Run("missing action", func(t *testing.T) {
		s := PolicyStatement{Effect: shared.PolicyEffectAllow, Resource: []string{"auth:*"}}
		require.Error(t, s.Validate())
	})

	t.Run("missing resource", func(t *testing.T) {
		s := PolicyStatement{Effect: shared.PolicyEffectAllow, Action: []string{"user:*"}}
		require.Error(t, s.Validate())
	})

	// Anything with the "mrn:" prefix is committed to the MRN grammar. A
	// half-formed entry would never match at evaluation time, so storing it
	// creates a statement that does not do what its author believes — an allow
	// that grants nothing, or a deny that guards nothing.
	t.Run("valid MRN pattern resources accepted", func(t *testing.T) {
		s := PolicyStatement{Effect: shared.PolicyEffectAllow, Action: []string{"storage:read"}, Resource: []string{
			"mrn:storage:acme:billing:bucket/invoices/*",
			"mrn:core:acme::role/admin",
			"mrn:core:::agent/*",
			"mrn:storage:*:*:*",
		}}
		assert.NoError(t, s.Validate())
	})

	t.Run("malformed MRN resource rejected with the bad entry named", func(t *testing.T) {
		s := PolicyStatement{Effect: shared.PolicyEffectAllow, Action: []string{"storage:read"}, Resource: []string{
			"auth:*",           // legacy, fine
			"mrn:storage:acme", // too few parts
		}}
		err := s.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), `"mrn:storage:acme"`)
	})

	t.Run("mid-path MRN wildcard rejected", func(t *testing.T) {
		s := PolicyStatement{Effect: shared.PolicyEffectAllow, Action: []string{"storage:read"}, Resource: []string{
			"mrn:storage:acme:proj:bucket/*/object",
		}}
		require.Error(t, s.Validate())
	})

	t.Run("legacy flat resources untouched by MRN validation", func(t *testing.T) {
		s := PolicyStatement{Effect: shared.PolicyEffectAllow, Action: []string{"user:*"}, Resource: []string{"auth:*", "account:profile", "*"}}
		assert.NoError(t, s.Validate())
	})
}

// The gRPC CreatePolicy/UpdatePolicy handlers run the same DTO Validate() the
// REST handlers do, so exercising the DTO with an MRN-bearing document proves
// transport parity for the malformed-MRN rejection.
func TestPolicyCreateRequestDto_Validate_MRNResources(t *testing.T) {
	base := PolicyCreateRequestDTO{
		Name:    "storage:invoices:read",
		Version: "v1",
		Status:  shared.StatusActive,
	}

	t.Run("valid MRN document accepted", func(t *testing.T) {
		d := base
		d.Document = datatypes.JSON(`{"version":"v1","statement":[{"effect":"allow","action":["storage:read"],"resource":["mrn:storage:acme:billing:bucket/invoices/*"]}]}`)
		assert.NoError(t, d.Validate())
	})

	t.Run("malformed MRN document rejected", func(t *testing.T) {
		d := base
		d.Document = datatypes.JSON(`{"version":"v1","statement":[{"effect":"allow","action":["storage:read"],"resource":["mrn:storage:acme"]}]}`)
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "mrn:storage:acme")
	})
}

func TestPolicyCreateRequestDto_Validate(t *testing.T) {
	valid := PolicyCreateRequestDTO{
		Name:     "auth:user:read",
		Document: validPolicyDoc(),
		Version:  "v1",
		Status:   shared.StatusActive,
	}

	t.Run("valid", func(t *testing.T) {
		assert.NoError(t, valid.Validate())
	})

	t.Run("missing name", func(t *testing.T) {
		d := valid
		d.Name = ""
		require.Error(t, d.Validate())
	})

	t.Run("invalid name characters", func(t *testing.T) {
		d := valid
		d.Name = "Auth Policy"
		require.Error(t, d.Validate())
	})

	t.Run("missing document", func(t *testing.T) {
		d := valid
		d.Document = nil
		require.Error(t, d.Validate())
	})

	t.Run("invalid document structure", func(t *testing.T) {
		d := valid
		d.Document = datatypes.JSON(`{"version":"v1"}`)
		require.Error(t, d.Validate())
	})

	t.Run("missing version", func(t *testing.T) {
		d := valid
		d.Version = ""
		require.Error(t, d.Validate())
	})

	t.Run("invalid status", func(t *testing.T) {
		d := valid
		d.Status = "unknown"
		require.Error(t, d.Validate())
	})
}

func TestPolicyFilterDto_Validate(t *testing.T) {
	t.Run("valid with pagination", func(t *testing.T) {
		f := PolicyFilterDTO{PaginationRequestDTO: validPagination()}
		assert.NoError(t, f.Validate())
	})

	t.Run("invalid status", func(t *testing.T) {
		f := PolicyFilterDTO{PaginationRequestDTO: validPagination(), Status: []string{"bad"}}
		require.Error(t, f.Validate())
	})
}

func TestPolicyStatusUpdateDto_Validate(t *testing.T) {
	assert.NoError(t, PolicyStatusUpdateDTO{Status: shared.StatusActive}.Validate())
	require.Error(t, PolicyStatusUpdateDTO{Status: ""}.Validate())
	require.Error(t, PolicyStatusUpdateDTO{Status: "unknown"}.Validate())
}

func TestPolicyUpdateRequestDto_Validate(t *testing.T) {
	valid := PolicyUpdateRequestDTO{
		Name:     "auth:user:read",
		Document: validPolicyDoc(),
		Version:  "v1",
		Status:   shared.StatusActive,
	}

	t.Run("valid", func(t *testing.T) {
		assert.NoError(t, valid.Validate())
	})

	t.Run("missing name", func(t *testing.T) {
		d := valid
		d.Name = ""
		require.Error(t, d.Validate())
	})

	t.Run("invalid status", func(t *testing.T) {
		d := valid
		d.Status = "unknown"
		require.Error(t, d.Validate())
	})

	t.Run("missing version", func(t *testing.T) {
		d := valid
		d.Version = ""
		require.Error(t, d.Validate())
	})
}

func TestPolicyServicesFilterDto_Validate(t *testing.T) {
	t.Run("valid empty", func(t *testing.T) {
		f := PolicyServicesFilterDTO{PaginationRequestDTO: validPagination()}
		assert.NoError(t, f.Validate())
	})

	t.Run("name too long", func(t *testing.T) {
		f := PolicyServicesFilterDTO{PaginationRequestDTO: validPagination(), Name: strPtr(string(make([]byte, 151)))}
		require.Error(t, f.Validate())
	})

	t.Run("display_name too long", func(t *testing.T) {
		f := PolicyServicesFilterDTO{PaginationRequestDTO: validPagination(), DisplayName: strPtr(string(make([]byte, 151)))}
		require.Error(t, f.Validate())
	})

	t.Run("description too long", func(t *testing.T) {
		f := PolicyServicesFilterDTO{PaginationRequestDTO: validPagination(), Description: strPtr(string(make([]byte, 501)))}
		require.Error(t, f.Validate())
	})
}

func TestValidatePolicyDocumentStructure(t *testing.T) {
	t.Run("non-datatypes.JSON value returns error", func(t *testing.T) {
		err := validatePolicyDocumentStructure("just-a-string")
		require.Error(t, err)
	})

	t.Run("invalid JSON bytes returns error", func(t *testing.T) {
		err := validatePolicyDocumentStructure(datatypes.JSON([]byte("not-json")))
		require.Error(t, err)
	})

	t.Run("invalid statement returns error", func(t *testing.T) {
		// Document structure is valid but statement has bad effect → hits statement.Validate() error
		doc := datatypes.JSON(`{"version":"v1","statement":[{"effect":"bad","action":["x"],"resource":["y"]}]}`)
		err := validatePolicyDocumentStructure(doc)
		require.Error(t, err)
	})
}

// IAM-010: a document is decoded strictly, versioned v1 and bounded, so what
// the author wrote is exactly what the evaluator enforces.
func TestValidatePolicyDocumentStructure_Strict(t *testing.T) {
	refused := map[string]string{
		"condition":         `{"version":"v1","statement":[{"effect":"allow","action":["x:read"],"resource":["y"],"condition":{"IpAddress":{}}}]}`,
		"not_action":        `{"version":"v1","statement":[{"effect":"deny","not_action":["x:read"],"action":["x:*"],"resource":["y"]}]}`,
		"principal":         `{"version":"v1","statement":[{"effect":"allow","principal":"svc","action":["x:read"],"resource":["y"]}]}`,
		"top-level key":     `{"version":"v1","id":"p","statement":[{"effect":"allow","action":["x:read"],"resource":["y"]}]}`,
		"aws version":       `{"version":"2012-10-17","statement":[{"effect":"allow","action":["x:read"],"resource":["y"]}]}`,
		"row version":       `{"version":"1.0.0","statement":[{"effect":"allow","action":["x:read"],"resource":["y"]}]}`,
		"blank action":      `{"version":"v1","statement":[{"effect":"allow","action":[" "],"resource":["y"]}]}`,
		"action with space": `{"version":"v1","statement":[{"effect":"allow","action":["x: read"],"resource":["y"]}]}`,
	}
	for name, doc := range refused {
		t.Run(name, func(t *testing.T) {
			require.Error(t, validatePolicyDocumentStructure(datatypes.JSON(doc)))
		})
	}

	t.Run("too many statements", func(t *testing.T) {
		stmts := make([]string, maxPolicyStatements+1)
		for i := range stmts {
			stmts[i] = `{"effect":"allow","action":["x:read"],"resource":["y"]}`
		}
		doc := `{"version":"v1","statement":[` + strings.Join(stmts, ",") + `]}`
		require.Error(t, validatePolicyDocumentStructure(datatypes.JSON(doc)))
	})

	t.Run("document too large", func(t *testing.T) {
		doc := `{"version":"v1","statement":[{"effect":"allow","action":["x:read"],"resource":["` + strings.Repeat("a", maxPolicyDocumentBytes) + `"]}]}`
		require.Error(t, validatePolicyDocumentStructure(datatypes.JSON(doc)))
	})

	t.Run("valid v1 document passes", func(t *testing.T) {
		require.NoError(t, validatePolicyDocumentStructure(validPolicyDoc()))
	})
}

func TestIsUniversalPattern(t *testing.T) {
	for _, p := range []string{"*", "**", "***", "*:*", "*:**", "/*", " ** "} {
		assert.True(t, IsUniversalPattern(p), p)
	}
	for _, p := range []string{"", "/", "user:*", "auth:*", "mrn:*", "/maintainerd.auth.v1.X/*"} {
		assert.False(t, IsUniversalPattern(p), p)
	}
}

// IAM-037: an empty or blank action/resource entry is refused.
func TestPolicyStatement_BlankEntries(t *testing.T) {
	for _, bad := range []string{"", " ", "\t"} {
		s := PolicyStatement{Effect: shared.PolicyEffectAllow, Action: []string{bad}, Resource: []string{"auth:*"}}
		err := s.Validate()
		require.Error(t, err, "action %q", bad)
		assert.Contains(t, err.Error(), "action")

		s = PolicyStatement{Effect: shared.PolicyEffectAllow, Action: []string{"user:read"}, Resource: []string{bad}}
		err = s.Validate()
		require.Error(t, err, "resource %q", bad)
		assert.Contains(t, err.Error(), "resource")

		s = PolicyStatement{Effect: shared.PolicyEffectAllow, Action: []string{"user:read", bad}, Resource: []string{"auth:*"}}
		require.Error(t, s.Validate(), "second action %q", bad)
	}
}

// IAM-039: a whitespace-only version is a 400, not a table CHECK failure.
func TestPolicyRequestDto_BlankVersion(t *testing.T) {
	c := PolicyCreateRequestDTO{Name: "auth:user:read", Document: validPolicyDoc(), Version: "   ", Status: shared.StatusActive}
	err := c.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Version is required")

	u := PolicyUpdateRequestDTO{Name: "auth:user:read", Document: validPolicyDoc(), Version: "   ", Status: shared.StatusActive}
	err = u.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Version is required")
}
