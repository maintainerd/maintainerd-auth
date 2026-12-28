package federation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
)

// WorkloadIdentityFederationServiceDataResult is the service-layer view of a
// workload identity federation, enriched with the mapped client's UUID.
type WorkloadIdentityFederationServiceDataResult struct {
	WorkloadIdentityFederationUUID uuid.UUID
	ClientUUID                     uuid.UUID
	Name                           string
	Description                    string
	IssuerURL                      string
	Audience                       string
	SubjectClaim                   string
	SubjectPattern                 string
	AllowedScopes                  []string
	AttributeMapping               map[string]string
	IsActive                       bool
	CreatedAt                      time.Time
	UpdatedAt                      time.Time
}

// WorkloadIdentityFederationServiceListResult holds a paginated list.
type WorkloadIdentityFederationServiceListResult struct {
	Data       []WorkloadIdentityFederationServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

// WorkloadIdentityFederationListFilter carries the resolved list parameters.
type WorkloadIdentityFederationListFilter struct {
	Name      *string
	IsActive  *bool
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

// WorkloadIdentityFederationCreateInput carries the resolved create parameters.
type WorkloadIdentityFederationCreateInput struct {
	ClientUUID       uuid.UUID
	Name             string
	Description      string
	IssuerURL        string
	Audience         string
	SubjectClaim     string
	SubjectPattern   string
	AllowedScopes    []string
	AttributeMapping map[string]string
	IsActive         *bool
	ActorUserID      *int64
}

// WorkloadIdentityFederationUpdateInput carries the resolved update parameters.
type WorkloadIdentityFederationUpdateInput struct {
	Name             string
	Description      string
	IssuerURL        string
	Audience         string
	SubjectClaim     string
	SubjectPattern   string
	AllowedScopes    []string
	AttributeMapping map[string]string
	// IsActive nil means "leave unchanged".
	IsActive    *bool
	ActorUserID *int64
}

// WorkloadIdentityFederationService defines business operations on workload
// identity federations: tenant-scoped CRUD plus the token-exchange flow that
// converts an external OIDC token into a platform access token.
type WorkloadIdentityFederationService interface {
	GetAll(ctx context.Context, tenantID int64, filter WorkloadIdentityFederationListFilter) (*WorkloadIdentityFederationServiceListResult, error)
	GetByUUID(ctx context.Context, tenantID int64, federationUUID uuid.UUID) (*WorkloadIdentityFederationServiceDataResult, error)
	Create(ctx context.Context, tenantID int64, in WorkloadIdentityFederationCreateInput) (*WorkloadIdentityFederationServiceDataResult, error)
	Update(ctx context.Context, tenantID int64, federationUUID uuid.UUID, in WorkloadIdentityFederationUpdateInput) (*WorkloadIdentityFederationServiceDataResult, error)
	Delete(ctx context.Context, tenantID int64, federationUUID uuid.UUID) (*WorkloadIdentityFederationServiceDataResult, error)

	// ExchangeWorkloadToken validates an external OIDC subject token against a
	// configured federation and issues a platform access token. It returns
	// (nil, nil) when no federation trusts the token's issuer, signalling the
	// caller to fall back to the standard RFC 8693 token-exchange path.
	ExchangeWorkloadToken(ctx context.Context, in WorkloadExchangeInput) (*WorkloadExchangeResult, *apperror.OAuthError)
}

type workloadIdentityFederationService struct {
	clients   ClientReader
	services  ServiceNameReader
	actors    ActorPermissionReader
	repo      WorkloadIdentityFederationRepository
	auditor   ExchangeAuditor
	audiences ClientAudienceVerifier
	perms     ClientPermissionResolver
	lifetime  AccessTokenLifetime
	minter    AccessTokenMinter
	audit     *auditlog.Recorder
	provider  *providerCache
}

// WorkloadIdentityFederationDeps are the service's collaborators.
// ExchangeAuditor and Perms may be nil (no exchange row; no `permissions`
// claim, as on client_credentials); Lifetime may be nil (only the hard cap
// applies, IAM-018); Actors may be nil only where no elevated scope is ever
// granted (a nil reader refuses every elevated scope, IAM-044); Audiences may not (a nil verifier refuses every
// federation audience). Audit is required: granting a keyless-auth trust rule
// is at least as audit-worthy as using one.
type WorkloadIdentityFederationDeps struct {
	Clients         ClientReader
	Services        ServiceNameReader
	Actors          ActorPermissionReader
	Repo            WorkloadIdentityFederationRepository
	ExchangeAuditor ExchangeAuditor
	Audiences       ClientAudienceVerifier
	Perms           ClientPermissionResolver
	Lifetime        AccessTokenLifetime
	Minter          AccessTokenMinter
	Audit           *auditlog.Recorder
}

// NewWorkloadIdentityFederationService creates a new service.
func NewWorkloadIdentityFederationService(d WorkloadIdentityFederationDeps) (WorkloadIdentityFederationService, error) {
	if d.Audit == nil {
		return nil, errors.New("federation: workload identity federation service needs an audit recorder")
	}
	return &workloadIdentityFederationService{
		clients:   d.Clients,
		services:  d.Services,
		actors:    d.Actors,
		repo:      d.Repo,
		auditor:   d.ExchangeAuditor,
		audiences: d.Audiences,
		perms:     d.Perms,
		lifetime:  d.Lifetime,
		minter:    d.Minter,
		audit:     d.Audit,
		provider:  newProviderCache(),
	}, nil
}

// wifAuditResource is the audit resource type of a federation.
const wifAuditResource = "workload_identity_federation"

// auditSnapshot is the security-relevant view of a federation for the audit
// trail: the trust boundary (issuer / audience / subject pattern) and what it
// grants (scopes, mapped claims) are what a reviewer needs after the fact.
func auditSnapshot(d *WorkloadIdentityFederationServiceDataResult) map[string]any {
	if d == nil {
		return nil
	}
	return map[string]any{
		"name":              d.Name,
		"issuer_url":        d.IssuerURL,
		"audience":          d.Audience,
		"subject_claim":     d.SubjectClaim,
		"subject_pattern":   d.SubjectPattern,
		"allowed_scopes":    d.AllowedScopes,
		"attribute_mapping": d.AttributeMapping,
		"is_active":         d.IsActive,
		"client_id":         d.ClientUUID.String(),
	}
}

// recordMutation writes the audit row for a federation mutation. A success is
// recorded in the write's transaction, a failure on its own. A failed create names the requested federation by name, as it has no UUID yet.
func (s *workloadIdentityFederationService) recordMutation(ctx context.Context, tenantID int64, action, name string, federationUUID uuid.UUID, change auditlog.Change, err error) {
	e := auditlog.Event{TenantID: tenantID, Action: action, ResourceType: wifAuditResource, ResourceID: name, Change: change, Err: err}
	if federationUUID != uuid.Nil {
		e.ResourceID, e.ResourceUUID = federationUUID.String(), &federationUUID
	}
	s.audit.Record(ctx, e)
}

// workloadPrincipal returns the principal claims a client_credentials token for
// this client carries (IAM-021): the bound service's name for `svc`, and the
// client's permissions for the audience. Without them a WIF token could use no
// part of the IAM model. A resolver failure is an error, never an empty grant.
func (s *workloadIdentityFederationService) workloadPrincipal(ctx context.Context, client *shared.WorkloadClientRef, audience string) (string, []string, error) {
	service := ""
	if client.ServiceID != nil {
		if s.services == nil {
			return "", nil, errors.New("no service reader is wired")
		}
		name, err := s.services.ServiceNameInTenant(ctx, *client.ServiceID, client.TenantID)
		if err != nil {
			return "", nil, err
		}
		service = name
	}
	if s.perms == nil {
		return service, nil, nil
	}
	perms, err := s.perms.ResolvePermissions(ctx, client.ClientID, audience)
	if err != nil {
		return "", nil, err
	}
	return service, perms, nil
}

// assertScopesWithinAuthority refuses scopes a federation may not grant (IAM-044).
// allowed_scopes is the most the federation may ever mint, so a scope the mapped
// client itself is not allowed is refused (400), and so is an elevated scope the
// acting admin does not hold (403), the containment rule of every other grant
// path (the gRPC provisioning path, which has no acting user, skips that half).
// already lists the scopes the federation stores today; they are not
// re-checked. It fails closed: an unreadable actor permission set refuses.
func (s *workloadIdentityFederationService) assertScopesWithinAuthority(ctx context.Context, tenantID int64, actorUserID *int64, clientScopes, requested, already []string) error {
	stored := make(map[string]struct{}, len(already))
	for _, sc := range already {
		stored[sc] = struct{}{}
	}
	clientSet := make(map[string]struct{}, len(clientScopes))
	for _, sc := range clientScopes {
		clientSet[sc] = struct{}{}
	}
	// added is what the admin must hold. A permission name is always
	// "<resource>:<action>", so an OIDC scope such as "openid" names no permission
	// the admin could hold and is held to the client's list only.
	var added []string
	for _, sc := range requested {
		if _, ok := stored[sc]; ok {
			continue
		}
		if _, ok := clientSet[sc]; !ok {
			return apperror.NewValidation(fmt.Sprintf("allowed_scopes: scope %q is not an allowed scope of the client", sc))
		}
		if strings.Contains(sc, ":") {
			added = append(added, sc)
		}
	}
	if shared.FirstElevatedPermission(added) == "" {
		return nil
	}
	// No acting user means the gRPC provisioning path: its caller is authorised by
	// the gRPC interceptor and holds no user permissions to compare. The REST
	// handlers refuse a request without a user before they reach the service.
	if actorUserID == nil {
		return nil
	}
	if s.actors == nil {
		return apperror.NewInternal("could not resolve the acting user's permissions", errNoActorReader)
	}
	held, err := s.actors.EffectivePermissions(ctx, *actorUserID, tenantID)
	if err != nil {
		return apperror.NewInternal("could not resolve the acting user's permissions", err)
	}
	if unheld := shared.FirstUnheldElevatedPermission(added, shared.PermissionNames(held)); unheld != "" {
		return apperror.NewForbidden(fmt.Sprintf("you cannot grant scope %q because you do not hold it", unheld))
	}
	return nil
}

const errWIFAudienceNotLinked = "audience must be the identifier of an active API in this tenant that is linked to the federation's client"

// verifyIssuedAudience applies the credentialed grants' audience rule to the
// audience a federation mints for (IAM-004). federation.audience is free text the
// tenant admin types; without this a federation could mint platform-signed
// tokens addressed to another tenant's or a platform API.
func (s *workloadIdentityFederationService) verifyIssuedAudience(ctx context.Context, tenantID, clientID int64, audience string) error {
	if s.audiences == nil {
		return errors.New("no audience verifier is wired")
	}
	return s.audiences.VerifyClientAudience(ctx, tenantID, clientID, audience)
}

func toServiceResult(f *WorkloadIdentityFederation, clientUUID uuid.UUID) WorkloadIdentityFederationServiceDataResult {
	return WorkloadIdentityFederationServiceDataResult{
		WorkloadIdentityFederationUUID: f.WorkloadIdentityFederationUUID,
		ClientUUID:                     clientUUID,
		Name:                           f.Name,
		Description:                    ptr.Deref(f.Description),
		IssuerURL:                      f.IssuerURL,
		Audience:                       f.Audience,
		SubjectClaim:                   f.SubjectClaim,
		SubjectPattern:                 f.SubjectPattern,
		AllowedScopes:                  []string(f.AllowedScopes),
		AttributeMapping:               decodeAttributeMapping(f.AttributeMapping),
		IsActive:                       f.IsActive == nil || *f.IsActive,
		CreatedAt:                      f.CreatedAt,
		UpdatedAt:                      f.UpdatedAt,
	}
}

// resolveClientByUUID loads the mapped client scoped to the tenant.
func (s *workloadIdentityFederationService) resolveClientByUUID(ctx context.Context, tenantID int64, clientUUID uuid.UUID) (*shared.WorkloadClientRef, error) {
	if s.clients == nil {
		return nil, errNoClientReader
	}
	return s.clients.WorkloadClientByUUID(ctx, tenantID, clientUUID)
}

// resolveClientByID loads a client by internal id (used to enrich responses).
func (s *workloadIdentityFederationService) resolveClientByID(ctx context.Context, clientID int64) (*shared.WorkloadClientRef, error) {
	if s.clients == nil {
		return nil, errNoClientReader
	}
	return s.clients.WorkloadClientByID(ctx, clientID)
}

var (
	errNoClientReader = errors.New("no client reader is wired")
	errNoActorReader  = errors.New("no actor permission reader is wired")
)

// resolveClientUUIDs maps every distinct client_id in the page to its public UUID in
// a single query. A client that no longer resolves is absent from the map rather than
// an error: a soft-deleted client is a legitimate state, and the response says so by
// carrying the zero UUID for that row only.
func (s *workloadIdentityFederationService) resolveClientUUIDs(
	ctx context.Context,
	tenantID int64,
	federations []WorkloadIdentityFederation,
) (map[int64]uuid.UUID, error) {
	if len(federations) == 0 {
		return map[int64]uuid.UUID{}, nil
	}
	if s.clients == nil {
		return nil, errNoClientReader
	}

	ids := make([]int64, 0, len(federations))
	seen := map[int64]struct{}{}
	for i := range federations {
		id := federations[i].ClientID
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return s.clients.ClientUUIDs(ctx, tenantID, ids)
}

// GetAll retrieves a paginated list of federations for a tenant.
func (s *workloadIdentityFederationService) GetAll(ctx context.Context, tenantID int64, filter WorkloadIdentityFederationListFilter) (*WorkloadIdentityFederationServiceListResult, error) {
	ctx, span := tracer.Start(ctx, "workloadIdentityFederation.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	result, err := s.repo.FindPaginated(ctx, WorkloadIdentityFederationRepositoryGetFilter{
		TenantID:  &tenantID,
		Name:      filter.Name,
		IsActive:  filter.IsActive,
		Page:      filter.Page,
		Limit:     filter.Limit,
		SortBy:    filter.SortBy,
		SortOrder: filter.SortOrder,
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list failed")
		return nil, err
	}

	// One batched lookup for the whole page. This was a query per row, and each
	// failure was swallowed — leaving a zero UUID in the response, so a consumer
	// could not tell "client was deleted" from "the database errored".
	clientUUIDs, err := s.resolveClientUUIDs(ctx, tenantID, result.Data)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client lookup failed")
		return nil, apperror.NewInternal("failed to resolve the clients for these federations", err)
	}

	data := make([]WorkloadIdentityFederationServiceDataResult, len(result.Data))
	for i := range result.Data {
		f := result.Data[i]
		data[i] = toServiceResult(&f, clientUUIDs[f.ClientID])
	}

	span.SetStatus(codes.Ok, "")
	return &WorkloadIdentityFederationServiceListResult{
		Data:       data,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

// GetByUUID retrieves a single federation by UUID, verifying tenant ownership.
func (s *workloadIdentityFederationService) GetByUUID(ctx context.Context, tenantID int64, federationUUID uuid.UUID) (*WorkloadIdentityFederationServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "workloadIdentityFederation.get")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	f, err := s.repo.FindByUUIDAndTenantID(ctx, federationUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get failed")
		return nil, err
	}
	if f == nil {
		return nil, apperror.NewNotFoundWithReason("workload identity federation not found")
	}

	clientUUID, err := s.clientUUIDFor(ctx, f.ClientID)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to resolve the client for this federation", err)
	}

	result := toServiceResult(f, clientUUID)
	span.SetStatus(codes.Ok, "")
	return &result, nil
}

// clientUUIDFor returns the client's public UUID, or the zero UUID when the client no
// longer resolves (soft-deleted). A genuine DB error is returned rather than
// flattened into a zero UUID, which used to make the two indistinguishable.
func (s *workloadIdentityFederationService) clientUUIDFor(ctx context.Context, clientID int64) (uuid.UUID, error) {
	client, err := s.resolveClientByID(ctx, clientID)
	if err != nil {
		return uuid.Nil, err
	}
	if client == nil {
		return uuid.Nil, nil
	}
	return client.ClientUUID, nil
}

// Create validates the issuer via OIDC discovery, then persists the federation.
func (s *workloadIdentityFederationService) Create(ctx context.Context, tenantID int64, in WorkloadIdentityFederationCreateInput) (*WorkloadIdentityFederationServiceDataResult, error) {
	result, err := s.create(ctx, tenantID, in)
	if err != nil {
		s.recordMutation(ctx, tenantID, "create", in.Name, uuid.Nil, auditlog.Change{}, err)
	}
	return result, err
}

func (s *workloadIdentityFederationService) create(ctx context.Context, tenantID int64, in WorkloadIdentityFederationCreateInput) (*WorkloadIdentityFederationServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "workloadIdentityFederation.create")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	client, err := s.resolveClientByUUID(ctx, tenantID, in.ClientUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client lookup failed")
		return nil, apperror.NewInternal("failed to resolve client", err)
	}
	if client == nil {
		return nil, apperror.NewNotFoundWithReason("client not found")
	}
	if client.Status != shared.StatusActive {
		return nil, apperror.NewValidation("client is not active")
	}
	if err := s.verifyIssuedAudience(ctx, tenantID, client.ClientID, in.Audience); err != nil {
		return nil, apperror.NewValidation(errWIFAudienceNotLinked)
	}
	if err := s.assertScopesWithinAuthority(ctx, tenantID, in.ActorUserID, client.AllowedScopes, in.AllowedScopes, nil); err != nil {
		return nil, err
	}

	// Validate the issuer is a reachable OIDC issuer (extracts the JWKS URI).
	if err := s.probeIssuer(ctx, in.IssuerURL); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "issuer probe failed")
		// The underlying go-oidc error embeds the RAW HTTP RESPONSE BODY of the
		// fetched URL, which turned this into an arbitrary-GET-with-body-echo
		// primitive from the server's network position. Log it, never return it.
		slog.WarnContext(ctx, "workload identity federation issuer probe failed",
			"issuer_url", logging.Sanitize(in.IssuerURL), "error", logging.Sanitize(err.Error()))
		return nil, apperror.NewValidation(errWIFIssuerUnreachable)
	}

	subjectClaim := in.SubjectClaim
	if subjectClaim == "" {
		subjectClaim = claimSub
	}

	f := &WorkloadIdentityFederation{
		TenantID:         tenantID,
		ClientID:         client.ClientID,
		Name:             in.Name,
		Description:      ptr.PtrOrNil(in.Description),
		IssuerURL:        in.IssuerURL,
		Audience:         in.Audience,
		SubjectClaim:     subjectClaim,
		SubjectPattern:   in.SubjectPattern,
		AllowedScopes:    pq.StringArray(in.AllowedScopes),
		AttributeMapping: encodeAttributeMapping(in.AttributeMapping),
		IsActive:         in.IsActive,
		CreatedBy:        in.ActorUserID,
		UpdatedBy:        in.ActorUserID,
	}

	var result WorkloadIdentityFederationServiceDataResult
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		created, err := s.repo.Create(ctx, f)
		if err != nil {
			return err
		}
		result = toServiceResult(created, client.ClientUUID)
		s.recordMutation(ctx, tenantID, "create", in.Name, result.WorkloadIdentityFederationUUID, auditlog.Change{After: auditSnapshot(&result)}, nil)
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create failed")
		if isUniqueViolation(err) {
			return nil, duplicateFederationConflict(err)
		}
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return &result, nil
}

// errWIFIssuerUnreachable is shown on the issuer field.
const errWIFIssuerUnreachable = "issuer_url is not a reachable OIDC issuer: its /.well-known/openid-configuration did not answer as expected"

// duplicateFederationConflict says which of the two unique rules was hit: the
// name, or the trust itself (issuer, audience and subject pattern together).
func duplicateFederationConflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "uq_workload_identity_federations_trust_key" {
		return apperror.NewConflict("another federation already trusts this subject pattern from the same issuer and audience")
	}
	return apperror.NewConflict("a workload identity federation with this name already exists")
}

// Update mutates an existing federation, verifying tenant ownership.
func (s *workloadIdentityFederationService) Update(ctx context.Context, tenantID int64, federationUUID uuid.UUID, in WorkloadIdentityFederationUpdateInput) (*WorkloadIdentityFederationServiceDataResult, error) {
	result, err := s.update(ctx, tenantID, federationUUID, in)
	if err != nil {
		s.recordMutation(ctx, tenantID, "update", "", federationUUID, auditlog.Change{}, err)
	}
	return result, err
}

func (s *workloadIdentityFederationService) update(ctx context.Context, tenantID int64, federationUUID uuid.UUID, in WorkloadIdentityFederationUpdateInput) (*WorkloadIdentityFederationServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "workloadIdentityFederation.update")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	f, err := s.repo.FindByUUIDAndTenantID(ctx, federationUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find for update failed")
		return nil, err
	}
	if f == nil {
		return nil, apperror.NewNotFoundWithReason("workload identity federation not found")
	}
	if err := s.verifyIssuedAudience(ctx, tenantID, f.ClientID, in.Audience); err != nil {
		return nil, apperror.NewValidation(errWIFAudienceNotLinked)
	}
	// Only scopes this call adds are checked: an admin who edits another field
	// must not be refused because the stored list holds scopes they do not.
	client, err := s.resolveClientByID(ctx, f.ClientID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client lookup failed")
		return nil, apperror.NewInternal("failed to resolve client", err)
	}
	if client == nil {
		return nil, apperror.NewNotFoundWithReason("client not found")
	}
	if err := s.assertScopesWithinAuthority(ctx, tenantID, in.ActorUserID, client.AllowedScopes, in.AllowedScopes, []string(f.AllowedScopes)); err != nil {
		return nil, err
	}

	// Re-probe only when the issuer changed to avoid an unnecessary network call.
	if in.IssuerURL != f.IssuerURL {
		if err := s.probeIssuer(ctx, in.IssuerURL); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "issuer probe failed")
			// The underlying go-oidc error embeds the RAW HTTP RESPONSE BODY of the
			// fetched URL, which turned this into an arbitrary-GET-with-body-echo
			// primitive from the server's network position. Log it, never return it.
			slog.WarnContext(ctx, "workload identity federation issuer probe failed",
				"issuer_url", logging.Sanitize(in.IssuerURL), "error", logging.Sanitize(err.Error()))
			return nil, apperror.NewValidation(errWIFIssuerUnreachable)
		}
	}

	subjectClaim := in.SubjectClaim
	if subjectClaim == "" {
		subjectClaim = claimSub
	}

	// An explicit column map, not the loaded struct. GORM's struct-based Updates
	// skips every zero-valued field, which made `is_active = false` and an emptied
	// description unwritable — so a live trust rule could not be disabled or have its
	// description cleared, and a PUT silently behaved differently per field.
	updates := map[string]any{
		"name":              in.Name,
		"description":       ptr.PtrOrNil(in.Description),
		"issuer_url":        in.IssuerURL,
		"audience":          in.Audience,
		"subject_claim":     subjectClaim,
		"subject_pattern":   in.SubjectPattern,
		"allowed_scopes":    pq.StringArray(in.AllowedScopes),
		"attribute_mapping": encodeAttributeMapping(in.AttributeMapping),
		"updated_by":        in.ActorUserID,
	}
	if in.IsActive != nil {
		updates["is_active"] = *in.IsActive
	}

	clientUUID, err := s.clientUUIDFor(ctx, f.ClientID)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to resolve the client for this federation", err)
	}

	result, err := s.saveUpdate(ctx, tenantID, toServiceResult(f, clientUUID), updates)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update failed")
		if isUniqueViolation(err) {
			return nil, duplicateFederationConflict(err)
		}
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return result, nil
}

// saveUpdate writes the update and its audit row in one transaction.
func (s *workloadIdentityFederationService) saveUpdate(ctx context.Context, tenantID int64, before WorkloadIdentityFederationServiceDataResult, updates map[string]any) (*WorkloadIdentityFederationServiceDataResult, error) {
	var result WorkloadIdentityFederationServiceDataResult
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		updated, err := s.repo.UpdateByUUID(ctx, before.WorkloadIdentityFederationUUID, updates)
		if err != nil {
			return err
		}
		result = toServiceResult(updated, before.ClientUUID)
		s.recordMutation(ctx, tenantID, "update", "", before.WorkloadIdentityFederationUUID, auditlog.Change{Before: auditSnapshot(&before), After: auditSnapshot(&result)}, nil)
		return nil
	})
	return &result, err
}

// Delete soft-deletes a federation, verifying tenant ownership.
func (s *workloadIdentityFederationService) Delete(ctx context.Context, tenantID int64, federationUUID uuid.UUID) (*WorkloadIdentityFederationServiceDataResult, error) {
	result, err := s.delete(ctx, tenantID, federationUUID)
	if err != nil {
		s.recordMutation(ctx, tenantID, "delete", "", federationUUID, auditlog.Change{}, err)
	}
	return result, err
}

func (s *workloadIdentityFederationService) delete(ctx context.Context, tenantID int64, federationUUID uuid.UUID) (*WorkloadIdentityFederationServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "workloadIdentityFederation.delete")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	f, err := s.repo.FindByUUIDAndTenantID(ctx, federationUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find for delete failed")
		return nil, err
	}
	if f == nil {
		return nil, apperror.NewNotFoundWithReason("workload identity federation not found")
	}

	clientUUID, err := s.clientUUIDFor(ctx, f.ClientID)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to resolve the client for this federation", err)
	}

	result := toServiceResult(f, clientUUID)
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.repo.DeleteByUUID(ctx, federationUUID); err != nil {
			return err
		}
		s.recordMutation(ctx, tenantID, "delete", "", federationUUID, auditlog.Change{Before: auditSnapshot(&result)}, nil)
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return &result, nil
}

// encodeAttributeMapping serialises a string map to JSONB, defaulting to '{}'.
func encodeAttributeMapping(m map[string]string) datatypes.JSON {
	if len(m) == 0 {
		return datatypes.JSON([]byte(`{}`))
	}
	raw, err := jsonMarshal(m)
	if err != nil {
		return datatypes.JSON([]byte(`{}`))
	}
	return datatypes.JSON(raw)
}

// decodeAttributeMapping parses the JSONB attribute mapping into a string map.
func decodeAttributeMapping(j datatypes.JSON) map[string]string {
	out := map[string]string{}
	if len(j) == 0 {
		return out
	}
	_ = jsonUnmarshal([]byte(j), &out)
	return out
}
