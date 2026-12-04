package iam

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// PolicyBundle is the service-account policy bundle distributed to callers.
type PolicyBundle struct {
	Service     string           `json:"service"`
	Version     string           `json:"version"`
	Policies    []PolicyDocument `json:"policies"`
	GeneratedAt time.Time        `json:"generated_at"`
}

// ServiceIdentity identifies the service principal resolved from an access token.
type ServiceIdentity struct {
	ServiceName string
	ClientID    string
	TenantID    int64
}

// ServiceAuthorizationService resolves service policy bundles and evaluates
// service-to-service authorization questions.
type ServiceAuthorizationService interface {
	PolicyBundle(ctx context.Context, identity ServiceIdentity) (*PolicyBundle, string, error)
	Authorize(ctx context.Context, req AuthzRequest) Decision
}

type serviceAuthorizationService struct {
	serviceRepo       ServiceRepository
	servicePolicyRepo ServicePolicyRepository
	rolePolicyRepo    RolePolicyRepository
	clock             func() time.Time
}

// NewServiceAuthorizationService creates the IAM enforcement service.
func NewServiceAuthorizationService(serviceRepo ServiceRepository, servicePolicyRepo ServicePolicyRepository, rolePolicyRepo RolePolicyRepository) ServiceAuthorizationService {
	return &serviceAuthorizationService{
		serviceRepo:       serviceRepo,
		servicePolicyRepo: servicePolicyRepo,
		rolePolicyRepo:    rolePolicyRepo,
		clock:             time.Now,
	}
}

func (s *serviceAuthorizationService) PolicyBundle(ctx context.Context, identity ServiceIdentity) (*PolicyBundle, string, error) {
	// A service name is unique PER TENANT, not globally — the seeder creates a
	// service named "auth" in every tenant. Resolving without a tenant fell back to
	// FindByName, whose First() returns the lowest service_id, i.e. the oldest
	// (system) tenant. Every tenant-less principal therefore collapsed onto the
	// system tenant's service and received its policy bundle.
	if identity.TenantID <= 0 {
		return nil, "", apperror.NewForbidden("this token is not bound to a tenant")
	}
	service, err := s.serviceRepo.FindByNameAndTenantID(ctx, identity.ServiceName, identity.TenantID)
	if err != nil {
		return nil, "", err
	}
	if service == nil || service.Status != shared.StatusActive {
		return nil, "", apperror.NewNotFoundWithReason("service principal not found or inactive")
	}

	policies, err := s.servicePolicyRepo.FindPoliciesByServiceID(ctx, service.ServiceID)
	if err != nil {
		return nil, "", err
	}

	docs, version, err := activePolicyDocuments(policies)
	if err != nil {
		return nil, "", err
	}
	return &PolicyBundle{
		Service:     service.Name,
		Version:     version,
		Policies:    docs,
		GeneratedAt: s.clock().UTC(),
	}, `"` + version + `"`, nil
}

// activePolicyDocuments parses a principal's active policies and versions the
// set, so a service bundle and a user's role policies are read by one rule.
func activePolicyDocuments(policies []Policy) ([]PolicyDocument, string, error) {
	docs := make([]PolicyDocument, 0, len(policies))
	versionInputs := make([]string, 0, len(policies))
	for _, policy := range policies {
		if policy.Status != shared.StatusActive {
			continue
		}
		var doc PolicyDocument
		if err := json.Unmarshal(policy.Document, &doc); err != nil {
			// Fail the whole bundle rather than silently dropping one document: an
			// unparseable document may have carried a deny, and serving the
			// remaining allows without it would widen access.
			return nil, "", apperror.NewInternal(
				"a policy attached to this principal could not be parsed", err)
		}
		docs = append(docs, doc)
		versionInputs = append(versionInputs, policy.PolicyUUID.String()+":"+policy.UpdatedAt.UTC().Format(time.RFC3339Nano)+":"+string(policy.Document))
	}
	return docs, policyBundleVersion(versionInputs), nil
}

// userPolicies resolves a user principal (by uuid) to the policies of its
// active roles in the tenant (IAM-008).
func (s *serviceAuthorizationService) userPolicies(ctx context.Context, req AuthzRequest) ([]PolicyDocument, string, error) {
	userUUID, err := uuid.Parse(strings.TrimSpace(req.Principal))
	if err != nil {
		return nil, "", apperror.NewNotFoundWithReason("user principal must be a user uuid")
	}
	if req.TenantID <= 0 {
		return nil, "", apperror.NewForbidden("this token is not bound to a tenant")
	}
	if s.rolePolicyRepo == nil {
		return nil, "", apperror.NewInternal("user principals are not wired", nil)
	}
	policies, err := s.rolePolicyRepo.FindPoliciesByUserUUID(ctx, userUUID, req.TenantID)
	if err != nil {
		return nil, "", err
	}
	return activePolicyDocuments(policies)
}

func (s *serviceAuthorizationService) Authorize(ctx context.Context, req AuthzRequest) Decision {
	var docs []PolicyDocument
	var version string
	var err error
	switch req.PrincipalType {
	case "", PrincipalTypeService:
		var bundle *PolicyBundle
		if bundle, _, err = s.PolicyBundle(ctx, ServiceIdentity{ServiceName: req.Principal, TenantID: req.TenantID}); err == nil {
			docs, version = bundle.Policies, bundle.Version
		}
	case PrincipalTypeUser:
		docs, version, err = s.userPolicies(ctx, req)
	default:
		return Decision{Allowed: false, Reason: "unknown principal type"}
	}
	if err != nil {
		var notFound *apperror.NotFoundError
		var forbidden *apperror.ForbiddenError
		if errors.As(err, &notFound) || errors.As(err, &forbidden) {
			return Decision{Allowed: false, Reason: "principal bundle unavailable"}
		}
		slog.ErrorContext(ctx, "PDP could not resolve the principal's policy bundle",
			"principal", req.Principal, "tenant_id", req.TenantID, "error", err)
		return Decision{Allowed: false, Reason: "principal bundle unavailable", Unavailable: true}
	}
	decision := Evaluate(docs, req)
	decision.PolicyVersion = version
	return decision
}

func policyBundleVersion(inputs []string) string {
	sort.Strings(inputs)
	h := sha256.New()
	for _, input := range inputs {
		_, _ = h.Write([]byte(input))
		_, _ = h.Write([]byte{0})
	}
	return "v" + hex.EncodeToString(h.Sum(nil))[:12]
}
