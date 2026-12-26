package authn

import (
	"context"
	"encoding/json"
	"net/http"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
)

// PasswordCheckRequestDTO is a candidate password and the identity it must not
// restate. Only the password is required.
type PasswordCheckRequestDTO struct {
	Password string `json:"password"`
	Email    string `json:"email,omitempty"`
	Username string `json:"username,omitempty"`
}

func (r *PasswordCheckRequestDTO) Validate() error {
	return validation.ValidateStruct(r,
		validation.Field(&r.Password, validation.Required, validation.RuneLength(1, 1024)),
		validation.Field(&r.Email, validation.RuneLength(0, 255)),
		validation.Field(&r.Username, validation.RuneLength(0, 255)),
	)
}

// PasswordCheckResultDTO tells the password form what the tenant's enforced
// policy says about a candidate, so the checklist and the server agree
// (UIX-113). Valid and Message come from the same validator registration,
// reset and change use; the breach (HIBP) check is not run here, so this
// endpoint is no breach oracle and makes no outbound call.
type PasswordCheckResultDTO struct {
	Valid            bool   `json:"valid"`
	Message          string `json:"message,omitempty"`
	StrengthScore    int    `json:"strength_score"`
	MinStrengthScore int    `json:"min_strength_score"`
}

// CheckPassword evaluates a candidate against the effective policy of the
// client's tenant.
func (s *loginService) CheckPassword(ctx context.Context, clientID string, req PasswordCheckRequestDTO) (*PasswordCheckResultDTO, error) {
	client, err := resolvePublicClient(ctx, s.tenants, s.clientRepo, &clientID, nil)
	if err != nil || client == nil {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("invalid client"))
	}
	policy, err := secpolicy.LoadPasswordPolicy(ctx, s.securitySettingRepo, clientTenantID(client))
	if err != nil {
		return nil, err
	}
	policy.CheckHIBP = false
	result := &PasswordCheckResultDTO{
		Valid:            true,
		StrengthScore:    security.PasswordStrengthScore(req.Password),
		MinStrengthScore: policy.MinStrengthScore,
	}
	if err := security.ValidatePasswordPolicyForUser(ctx, req.Password, policy, security.PasswordUserContext{
		Email:    req.Email,
		Username: req.Username,
	}); err != nil {
		result.Valid, result.Message = false, err.Error()
	}
	return result, nil
}

// PasswordCheckPublic handles POST /password/check?client_id=. The password is
// never logged.
func (h *LoginHandler) PasswordCheckPublic(w http.ResponseWriter, r *http.Request) {
	clientID, _, ok := authenticationContextQuery(r)
	if !ok {
		resp.Error(w, http.StatusBadRequest, "Public password check requires client_id and does not accept tenant_id")
		return
	}
	var req PasswordCheckRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}
	result, err := h.loginService.CheckPassword(r.Context(), *clientID, req)
	if err != nil {
		resp.HandleServiceError(w, r, "Password check failed", err)
		return
	}
	resp.Success(w, result, "Password checked")
}
