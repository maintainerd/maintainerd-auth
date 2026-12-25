package oauth

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// validatePrompt accepts the OIDC Core §3.1.2.1 prompt values as a
// space-delimited set; none may not be combined with anything (OAU-014).

// promptConsent is the OIDC prompt value that asks for consent again.
const promptConsent = "consent"

// promptNone is the OIDC prompt value that forbids any interaction (OAU-014).
// It is not the "none" token endpoint auth method (TokenAuthMethodNone).
const promptNone = "none"

// screenHintSignup is the screen_hint value that opens the registration screen.
const screenHintSignup = "signup"

// OAuth error codes (RFC 6749 §4.1.2.1, OIDC Core §3.1.2.6) this package emits
// or compares against by name.
const (
	errCodeAccessDenied  = "access_denied"
	errCodeLoginRequired = "login_required"
)

// jwkThumbprintPattern is an unpadded base64url SHA-256 (RFC 7638), a dpop_jkt value.
var jwkThumbprintPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// tokenTypeBearer is the token_type of an unbound access token (RFC 6750).
const tokenTypeBearer = "Bearer"

func validatePrompt(value any) error {
	prompt, _ := value.(string)
	values := strings.Fields(prompt)
	for _, v := range values {
		switch v {
		case promptNone:
			if len(values) > 1 {
				return errors.New("prompt=none must not be combined with other values")
			}
		case "login", promptConsent, "select_account":
		default:
			return errors.New("prompt must be none, login, consent or select_account")
		}
	}
	return nil
}

// Validate sanitises inputs and checks required OAuth parameters.
func (r *OAuthAuthorizeRequestDTO) Validate() error {
	r.ResponseType = security.SanitizeInput(r.ResponseType)
	r.ClientID = security.SanitizeInput(r.ClientID)
	r.RedirectURI = security.SanitizeInput(r.RedirectURI)
	r.Scope = security.SanitizeInput(r.Scope)
	r.State = security.SanitizeInput(r.State)
	r.Nonce = security.SanitizeInput(r.Nonce)
	r.IdpHint = security.SanitizeInput(r.IdpHint)
	r.ScreenHint = security.SanitizeInput(r.ScreenHint)
	r.RegistrationFlow = security.SanitizeInput(r.RegistrationFlow)
	r.Prompt = security.SanitizeInput(r.Prompt)
	r.CodeChallenge = security.SanitizeInput(r.CodeChallenge)
	r.CodeChallengeMethod = security.SanitizeInput(r.CodeChallengeMethod)
	r.ACRValues = security.SanitizeInput(r.ACRValues)
	r.MaxAge = security.SanitizeInput(r.MaxAge)
	r.LoginHint = security.SanitizeInput(r.LoginHint)
	r.ResponseMode = security.SanitizeInput(r.ResponseMode)
	r.UILocales = security.SanitizeInput(r.UILocales)

	// OIDC Core §6: a request object changes the request's meaning. Accepting the
	// query parameters while dropping the signed object it was supposed to
	// override would authorize something the RP did not ask for, so refuse with
	// the error code the spec defines for exactly this.
	if r.Request != "" {
		return errors.New("request_not_supported: signed request objects (JAR) are not supported; use PAR (request_uri)")
	}

	if r.ClientID == "" {
		return errors.New("client_id is required")
	}

	// Parsed rather than merely length-checked: enforcement compares it against
	// the session's auth_time, and a value that cannot be parsed must not silently
	// become "no limit".
	if r.MaxAge != "" {
		seconds, err := strconv.ParseInt(r.MaxAge, 10, 64)
		if err != nil || seconds < 0 {
			return errors.New("max_age must be a non-negative number of seconds")
		}
		r.MaxAgeSeconds = seconds
		r.MaxAgeSet = true
	}

	return validation.ValidateStruct(r,
		validation.Field(&r.ResponseType,
			validation.Required.Error("response_type is required"),
			validation.In("code").Error("response_type must be 'code'"),
		),
		validation.Field(&r.ClientID,
			validation.RuneLength(0, 255).Error("client_id must not exceed 255 characters"),
		),
		validation.Field(&r.RedirectURI,
			validation.Required.Error("redirect_uri is required"),
			validation.RuneLength(1, 2048).Error("redirect_uri must not exceed 2048 characters"),
		),
		validation.Field(&r.CodeChallenge,
			validation.When(r.CodeChallenge != "",
				validation.RuneLength(43, 128).Error("code_challenge must be between 43 and 128 characters"),
			),
		),
		validation.Field(&r.CodeChallengeMethod,
			validation.When(r.CodeChallengeMethod != "",
				validation.In("S256").Error("code_challenge_method must be 'S256'"),
			),
		),
		validation.Field(&r.State,
			validation.RuneLength(0, 512).Error("state must not exceed 512 characters"),
		),
		validation.Field(&r.Scope,
			validation.RuneLength(0, 1024).Error("scope must not exceed 1024 characters"),
		),
		validation.Field(&r.DPoPJKT, validation.Match(jwkThumbprintPattern).Error("dpop_jkt must be a base64url SHA-256 JWK thumbprint")),
		validation.Field(&r.Nonce,
			validation.RuneLength(0, 512).Error("nonce must not exceed 512 characters"),
		),
		validation.Field(&r.IdpHint,
			validation.RuneLength(0, 255).Error("idp_hint must not exceed 255 characters"),
		),
		validation.Field(&r.Prompt, validation.By(validatePrompt)),
		validation.Field(&r.ScreenHint,
			validation.When(r.ScreenHint != "",
				validation.In(screenHintSignup, "login").Error("screen_hint must be 'signup' or 'login'"),
			),
		),
		validation.Field(&r.RegistrationFlow,
			validation.RuneLength(0, 255).Error("registration_flow must not exceed 255 characters"),
		),
		validation.Field(&r.ACRValues,
			validation.RuneLength(0, 255).Error("acr_values must not exceed 255 characters"),
		),
		validation.Field(&r.LoginHint,
			validation.RuneLength(0, 320).Error("login_hint must not exceed 320 characters"),
		),
		validation.Field(&r.UILocales,
			validation.RuneLength(0, 255).Error("ui_locales must not exceed 255 characters"),
		),
		validation.Field(&r.ResponseMode,
			validation.When(r.ResponseMode != "",
				// Only the query response mode is implemented. Accepting
				// fragment/form_post and then answering in query would put the code
				// somewhere the RP is not reading it — or, worse, somewhere it did not
				// intend it to be exposed.
				validation.In("query").Error("only response_mode 'query' is supported"),
			),
		),
	)
}

// Validate sanitises inputs and checks that the challenge ID is a valid UUID.
func (r *OAuthConsentDecisionDTO) Validate() error {
	r.ChallengeID = security.SanitizeInput(r.ChallengeID)

	return validation.ValidateStruct(r,
		validation.Field(&r.ChallengeID,
			validation.Required.Error("challenge_id is required"),
			validation.By(func(value any) error {
				s, _ := value.(string)
				if _, err := uuid.Parse(s); err != nil {
					return validation.NewError("validation_uuid", "challenge_id must be a valid UUID")
				}
				return nil
			}),
		),
	)
}
