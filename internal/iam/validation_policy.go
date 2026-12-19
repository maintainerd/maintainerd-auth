package iam

import (
	"bytes"
	"encoding/json"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"regexp"
	"strconv"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/maintainerd/maintainerd-auth/internal/platform/mrn"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/datatypes"
)

// Policy document limits (IAM-010): every bundle resolution decodes every
// attached document, so their size is bounded at write time.
const (
	maxPolicyDocumentBytes    = 64 * 1024
	maxPolicyStatements       = 100
	maxPolicyStatementEntries = 100
)

// policyActionPattern is one action: printable, no whitespace.
var policyActionPattern = regexp.MustCompile(`^[^\s]+$`)

// policySidPattern is a statement id: it is echoed in decisions and audit.
var policySidPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// IsUniversalPattern reports whether a statement action or resource pattern
// matches everything: "*", "**", "*:*", or "/*" (every gRPC method path).
// The guards on universal grants compare by meaning, not by one spelling.
func IsUniversalPattern(p string) bool {
	p = strings.TrimPrefix(strings.TrimSpace(p), "/")
	return strings.Contains(p, "*") && strings.Trim(p, "*:") == ""
}

// policyNamePattern matches valid policy name characters (compiled once for performance).
var policyNamePattern = regexp.MustCompile(`^[a-z0-9_:/\\-]+$`)

func (p PolicyDocument) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Version,
			validation.Required.Error("Document must contain a 'version' field"),
			// The evaluator reads only v1 and fails every decision on anything
			// else, so another version must be refused here, not at runtime.
			validation.In(policyVersionV1).Error("Document version must be \"v1\""),
		),
		validation.Field(&p.Statement,
			validation.Required.Error("Document must contain at least one 'statement'"),
			validation.RuneLength(1, maxPolicyStatements).Error("Document must contain between 1 and "+strconv.Itoa(maxPolicyStatements)+" statements"),
		),
	)
}

func (s PolicyStatement) Validate() error {
	return validation.ValidateStruct(&s,
		validation.Field(&s.Sid,
			validation.RuneLength(0, 128).Error("Statement sid must be at most 128 characters"),
			validation.Match(policySidPattern).Error("Statement sid may contain only letters, digits, '_', '-' and '.'"),
		),
		validation.Field(&s.Effect,
			validation.Required.Error("Statement effect is required"),
			validation.In(shared.PolicyEffectAllow, shared.PolicyEffectDeny).Error("Statement effect must be 'allow' or 'deny'"),
		),
		validation.Field(&s.Action,
			validation.Required.Error("Statement must contain at least one action"),
			validation.RuneLength(1, maxPolicyStatementEntries).Error("Statement must contain between 1 and "+strconv.Itoa(maxPolicyStatementEntries)+" actions"),
			// Match skips empty strings, so NotBlank is what refuses "" and "  ".
			validation.Each(
				shared.NotBlank("Statement action must be a non-empty name without spaces"),
				validation.Match(policyActionPattern).Error("Statement action must be a non-empty name without spaces"),
			),
		),
		validation.Field(&s.Resource,
			validation.Required.Error("Statement must contain at least one resource"),
			validation.RuneLength(1, maxPolicyStatementEntries).Error("Statement must contain between 1 and "+strconv.Itoa(maxPolicyStatementEntries)+" resources"),
			validation.Each(shared.NotBlank("Statement resource must be a non-empty string")),
			validation.By(validateStatementMRNResources),
		),
	)
}

// validateStatementMRNResources rejects malformed MRN-scheme resources at
// write time. The "mrn:" prefix is a commitment to the MRN grammar: a
// half-formed entry like "mrn:storage:acme" would never match anything at
// evaluation time (the evaluator refuses malformed MRNs rather than falling
// back to legacy glob matching), so accepting it here would store a statement
// that silently does not do what its author believes — an allow that grants
// nothing, or worse, a deny that guards nothing. Legacy flat resource strings
// (no "mrn:" prefix) are untouched.
//
// Both transports funnel through this rule: the REST handlers and the gRPC
// CreatePolicy/UpdatePolicy handlers all run the DTO Validate(), which
// validates every statement via PolicyStatement.Validate.
func validateStatementMRNResources(value any) error {
	resources, ok := value.([]string)
	if !ok {
		// The Required/Length rules on the field own the shape complaint.
		return nil
	}
	for _, raw := range resources {
		trimmed := strings.TrimSpace(raw)
		if !mrn.IsMRN(trimmed) {
			continue
		}
		if _, err := mrn.ParsePattern(trimmed); err != nil {
			return validation.NewError("validation_error",
				"Statement resource "+strconv.Quote(raw)+" is not a valid MRN pattern: "+err.Error())
		}
	}
	return nil
}

func (r PolicyCreateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name,
			validation.Required.Error("Policy name is required"),
			validation.RuneLength(3, 150).Error("Policy name must be between 3 and 150 characters"),
			validation.Match(policyNamePattern).Error("Policy name must contain only lowercase letters, numbers, underscores, colons, forward slashes, backslashes, and hyphens"),
		),
		validation.Field(&r.Description,
			validation.RuneLength(0, 500).Error("Description must be at most 500 characters"),
		),
		validation.Field(&r.Document,
			validation.Required.Error("Policy document is required"),
			validation.By(validatePolicyDocumentStructure),
		),
		validation.Field(&r.Version,
			validation.Required.Error("Version is required"),
			shared.NotBlank("Version is required"),
			validation.RuneLength(1, 20).Error("Version must be between 1 and 20 characters"),
		),
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be one of: active, inactive"),
		),
	)
}

func (r PolicyUpdateRequestDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name,
			validation.Required.Error("Policy name is required"),
			validation.RuneLength(3, 150).Error("Policy name must be between 3 and 150 characters"),
			validation.Match(policyNamePattern).Error("Policy name must contain only lowercase letters, numbers, underscores, colons, forward slashes, backslashes, and hyphens"),
		),
		validation.Field(&r.Description,
			validation.RuneLength(0, 500).Error("Description must be at most 500 characters"),
		),
		validation.Field(&r.Document,
			validation.Required.Error("Policy document is required"),
			validation.By(validatePolicyDocumentStructure),
		),
		validation.Field(&r.Version,
			validation.Required.Error("Version is required"),
			shared.NotBlank("Version is required"),
			validation.RuneLength(1, 20).Error("Version must be between 1 and 20 characters"),
		),
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be one of: active, inactive"),
		),
	)
}

func (r PolicyFilterDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Search,
			validation.When(r.Search != nil,
				validation.RuneLength(0, database.MaxSearchLength).Error("Search must be at most 100 characters"),
			),
		),
		validation.Field(&r.Name,
			validation.When(r.Name != nil,
				validation.RuneLength(1, 150).Error("Name filter must be between 1 and 150 characters"),
			),
		),
		validation.Field(&r.Description,
			validation.When(r.Description != nil,
				validation.RuneLength(1, 500).Error("Description filter must be between 1 and 500 characters"),
			),
		),
		validation.Field(&r.Version,
			validation.When(r.Version != nil,
				validation.RuneLength(1, 20).Error("Version filter must be between 1 and 20 characters"),
			),
		),
		validation.Field(&r.Status,
			validation.When(len(r.Status) > 0,
				validation.Each(validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be 'active' or 'inactive'")),
				validation.RuneLength(1, 2).Error("Status filter can have at most 2 values"),
			),
		),
		validation.Field(&r.ServiceID,
			validation.When(r.ServiceID != nil,
				is.UUID.Error("Service ID must be a valid UUID"),
			),
		),
		validation.Field(&r.PaginationRequestDTO),
	)
}

func (r PolicyStatusUpdateDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Status,
			validation.Required.Error("Status is required"),
			validation.In(shared.StatusActive, shared.StatusInactive).Error("Status must be one of: active, inactive"),
		),
	)
}

func (r PolicyServicesFilterDTO) Validate() error {
	return validation.ValidateStruct(&r,
		validation.Field(&r.Name,
			validation.When(r.Name != nil,
				validation.RuneLength(0, 150).Error("Name filter must be at most 150 characters"),
			),
		),
		validation.Field(&r.DisplayName,
			validation.When(r.DisplayName != nil,
				validation.RuneLength(0, 150).Error("Display name filter must be at most 150 characters"),
			),
		),
		validation.Field(&r.Description,
			validation.When(r.Description != nil,
				validation.RuneLength(0, 500).Error("Description filter must be at most 500 characters"),
			),
		),
		validation.Field(&r.PaginationRequestDTO),
	)
}

// validatePolicyDocumentStructure validates the JSON structure of a policy document
func validatePolicyDocumentStructure(value any) error {
	document, ok := value.(datatypes.JSON)
	if !ok {
		return validation.NewError("validation_error", "Document must be valid JSON")
	}

	if len(document) > maxPolicyDocumentBytes {
		return validation.NewError("validation_error", "Document must be at most "+strconv.Itoa(maxPolicyDocumentBytes)+" bytes")
	}

	// Strict decode (IAM-010): a key the evaluator does not read, such as
	// "condition", "not_action" or "principal", would otherwise be dropped and
	// leave an unconditional grant behind.
	var policyDoc PolicyDocument
	dec := json.NewDecoder(bytes.NewReader(document))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&policyDoc); err != nil {
		return validation.NewError("validation_error", "Document must be valid JSON with only version, statement, sid, effect, action and resource (conditions are not supported in v1): "+err.Error())
	}

	// Validate the document structure (ozzo-validation auto-validates each PolicyStatement element)
	if err := policyDoc.Validate(); err != nil {
		return err
	}

	return nil
}
