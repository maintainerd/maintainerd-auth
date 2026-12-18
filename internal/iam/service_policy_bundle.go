package iam

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/mrn"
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
	policySets        PolicySetCache // nil or policySetTTL <= 0: every decision reads the database
	policySetTTL      time.Duration
	clock             func() time.Time
}

// NewServiceAuthorizationService creates the IAM enforcement service.
// policySets caches each principal's resolved policy set for at most
// policySetTTL (PDP_POLICY_CACHE_TTL); nil or 0 disables the cache.
func NewServiceAuthorizationService(serviceRepo ServiceRepository, servicePolicyRepo ServicePolicyRepository, rolePolicyRepo RolePolicyRepository, policySets PolicySetCache, policySetTTL time.Duration) ServiceAuthorizationService {
	return &serviceAuthorizationService{
		serviceRepo:       serviceRepo,
		servicePolicyRepo: servicePolicyRepo,
		rolePolicyRepo:    rolePolicyRepo,
		policySets:        policySets,
		policySetTTL:      policySetTTL,
		clock:             time.Now,
	}
}

// resolvedPolicySet is what the PDP caches per principal: the parsed active
// documents and their version, never a decision (D3).
type resolvedPolicySet struct {
	Service  string           `json:"service,omitempty"`
	Version  string           `json:"version"`
	Policies []PolicyDocument `json:"policies"`
	// LoadedAt is when the set was read from the database; every cached copy
	// expires PDP_POLICY_CACHE_TTL after it (IAM-034).
	LoadedAt time.Time `json:"loaded_at"`
}

func policySetCacheKey(tenantID int64, principalType, principal string) string {
	return strconv.FormatInt(tenantID, 10) + ":" + principalType + ":" + principal
}

// resolvePolicySet serves a principal's policy set from the cache under the
// current version, or loads it from the database and caches it under the
// version read BEFORE the load, so an invalidation that lands during the load
// leaves the entry under a retired version. The decoded set is kept in process
// under the same version (IAM-034), so a decision with nothing changed reads
// the version and decodes nothing. Any cache failure falls through to the
// database; a load error is returned, never turned into a set.
func (s *serviceAuthorizationService) resolvePolicySet(ctx context.Context, key string, load func() (*resolvedPolicySet, error)) (*resolvedPolicySet, error) {
	if s.policySets == nil || s.policySetTTL <= 0 {
		return load()
	}
	gen, ok := s.policySets.PolicySetGeneration(ctx)
	if !ok {
		return load()
	}
	now := s.clock()
	kept, epoch, hit := s.policySets.LocalPolicySet(gen, key, now)
	if set, isSet := kept.(*resolvedPolicySet); hit && isSet {
		return set, nil
	}
	set, err := s.fetchPolicySet(ctx, gen, key, load)
	if err != nil {
		return nil, err
	}
	// Counted from the database read, not from this fill, so a lost
	// invalidation is still bounded by one PDP_POLICY_CACHE_TTL; capped at one
	// TTL from now against another replica's clock running ahead. A copy
	// written before LoadedAt existed reads as zero and is not kept.
	loadedAt := set.LoadedAt
	if loadedAt.After(now) {
		loadedAt = now
	}
	if expires := loadedAt.Add(s.policySetTTL); now.Before(expires) {
		s.policySets.KeepLocalPolicySet(gen, key, epoch, set, expires)
	}
	return set, nil
}

// fetchPolicySet reads the shared Redis copy under gen, or loads the set and
// writes it there.
func (s *serviceAuthorizationService) fetchPolicySet(ctx context.Context, gen, key string, load func() (*resolvedPolicySet, error)) (*resolvedPolicySet, error) {
	if raw, hit := s.policySets.GetPolicySet(ctx, gen, key); hit {
		var set resolvedPolicySet
		if err := json.Unmarshal(raw, &set); err == nil {
			return &set, nil
		}
	}
	set, err := load()
	if err != nil {
		return nil, err
	}
	set.LoadedAt = s.clock()
	if raw, err := json.Marshal(set); err == nil {
		s.policySets.SetPolicySet(ctx, gen, key, raw, s.policySetTTL)
	}
	return set, nil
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
	key := policySetCacheKey(identity.TenantID, PrincipalTypeService, identity.ServiceName)
	set, err := s.resolvePolicySet(ctx, key, func() (*resolvedPolicySet, error) {
		service, err := s.serviceRepo.FindByNameAndTenantID(ctx, identity.ServiceName, identity.TenantID)
		if err != nil {
			return nil, err
		}
		if service == nil || service.Status != shared.StatusActive {
			return nil, apperror.NewNotFoundWithReason("service principal not found or inactive")
		}
		policies, err := s.servicePolicyRepo.FindPoliciesByServiceID(ctx, service.ServiceID)
		if err != nil {
			return nil, err
		}
		docs, version, err := activePolicyDocuments(policies)
		if err != nil {
			return nil, err
		}
		return &resolvedPolicySet{Service: service.Name, Version: version, Policies: docs}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return &PolicyBundle{
		Service:     set.Service,
		Version:     set.Version,
		Policies:    set.Policies,
		GeneratedAt: s.clock().UTC(),
	}, `"` + set.Version + `"`, nil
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

// roleGrantSidPrefix marks the statements bridged from role permissions, so a
// decision's matched_statements shows that RBAC decided it.
const roleGrantSidPrefix = "rbac."

// roleGrantDocument bridges a user's role permissions (RBAC, the token's
// `permissions` claim) into the PDP (IAM-029): each becomes an implicit allow
// of exactly that action on mrn:<api's service>:<user's tenant>:*:*, beside
// the role policies, so one evaluation answers both and a policy deny still
// wins. The resource stays inside the user's own tenant and the API's service,
// as the token is valid only at that API. A grant whose service or tenant name
// is not an MRN segment has no resource to place it on and grants nothing.
// It returns nil when no grant applies, and the inputs that version the set.
func roleGrantDocument(grants []RoleGrant) (*PolicyDocument, []string) {
	var stmts []PolicyStatement
	var inputs []string
	for _, g := range grants {
		if g.Tenant == "" {
			continue // an empty tenant segment is platform scope, never a tenant's grant
		}
		resource := mrn.Prefix + g.Service + ":" + g.Tenant + ":*:*"
		if _, err := mrn.ParsePattern(resource); err != nil {
			continue
		}
		stmts = append(stmts, PolicyStatement{
			Sid:      roleGrantSidPrefix + strings.ReplaceAll(g.Permission, ":", "."),
			Effect:   "allow",
			Action:   []string{g.Permission},
			Resource: []string{resource},
		})
		inputs = append(inputs, "rbac:"+g.Permission+"@"+resource)
	}
	if len(stmts) == 0 {
		return nil, nil
	}
	return &PolicyDocument{Version: policyVersionV1, Statement: stmts}, inputs
}

// userPolicies resolves a user principal (by uuid) to the policies of its
// active roles in the tenant (IAM-008) and the role permissions those roles
// hold (IAM-029).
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
	key := policySetCacheKey(req.TenantID, PrincipalTypeUser, userUUID.String())
	set, err := s.resolvePolicySet(ctx, key, func() (*resolvedPolicySet, error) {
		policies, err := s.rolePolicyRepo.FindPoliciesByUserUUID(ctx, userUUID, req.TenantID)
		if err != nil {
			return nil, err
		}
		grants, err := s.rolePolicyRepo.FindRoleGrantsByUserUUID(ctx, userUUID, req.TenantID)
		if err != nil {
			return nil, err
		}
		docs, version, err := activePolicyDocuments(policies)
		if err != nil {
			return nil, err
		}
		if doc, inputs := roleGrantDocument(grants); doc != nil {
			docs = append(docs, *doc)
			version = policyBundleVersion(append([]string{version}, inputs...))
		}
		return &resolvedPolicySet{Version: version, Policies: docs}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return set.Policies, set.Version, nil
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
			"principal", logging.Sanitize(req.Principal), "tenant_id", req.TenantID, "error", logging.Sanitize(err.Error()))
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
