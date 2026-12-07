package setup

// TenantMetadataDTO represents the metadata structure for tenant configuration
type TenantMetadataDTO struct {
	ApplicationLogoURL *string `json:"application_logo_url,omitempty"`
	FaviconURL         *string `json:"favicon_url,omitempty"`
	Language           *string `json:"language,omitempty"`
	Timezone           *string `json:"timezone,omitempty"`
	DateFormat         *string `json:"date_format,omitempty"`
	TimeFormat         *string `json:"time_format,omitempty"`
	PrivacyPolicyURL   *string `json:"privacy_policy_url,omitempty"`
	TermOfServiceURL   *string `json:"term_of_service_url,omitempty"`
}

// CreateTenantRequestDTO for initial tenant setup
type CreateTenantRequestDTO struct {
	Name        string             `json:"name"`
	DisplayName string             `json:"display_name"`
	Description *string            `json:"description,omitempty"`
	Metadata    *TenantMetadataDTO `json:"metadata,omitempty"`
}

// CreateAdminRequestDTO for initial admin user setup
type CreateAdminRequestDTO struct {
	Username string  `json:"username"`
	Email    string  `json:"email"`
	Password string  `json:"password"`
	Fullname *string `json:"fullname,omitempty"`
	// AdditionalRoleNames are extra roles to grant the admin ATOMICALLY with
	// creation, before the setup window closes. See the proto for why this cannot
	// be a separate gated call.
	AdditionalRoleNames []string `json:"additional_role_names,omitempty"`
}

// SetupStatusResponseDTO for checking setup status
type SetupStatusResponseDTO struct {
	IsTenantSetup   bool `json:"is_tenant_setup"`
	IsAdminSetup    bool `json:"is_admin_setup"`
	IsProfileSetup  bool `json:"is_profile_setup"`
	IsSetupComplete bool `json:"is_setup_complete"`
	// Controlled is true when the control plane owns tenant lifecycle
	// (CONTROL_PLANE_ENABLED); the console then shows it read-only (TEN-017).
	Controlled bool `json:"controlled"`
	// SetupTokenRequired tells the wizard to ask for SETUP_BOOTSTRAP_TOKEN and
	// send it in X-Setup-Token. Never the token itself.
	SetupTokenRequired bool `json:"setup_token_required"`
}

type CompleteSetupResponseDTO struct {
	IsSetupComplete bool `json:"is_setup_complete"`
}

type RegisterControlServiceRequestDTO struct {
	// Statements is the control policy as MRN-scoped statements (IAM-028).
	// Empty falls back to AllowedActions, then to seeder.DefaultControlPolicy.
	Statements []PolicyStatement `json:"-"`
	// AllowedActions is the legacy form: the actions are granted on "*". Empty
	// means the default policy. It may not be sent with Statements.
	AllowedActions []string
	// PolicyName names this orchestrator's control policy. Empty means the
	// default. Distinct names let an instance serve more than one orchestrator
	// without them silently sharing a grant.
	PolicyName  string
	Name        string  `json:"name"`
	DisplayName string  `json:"display_name"`
	Description *string `json:"description,omitempty"`
	Version     string  `json:"version,omitempty"`
}

type RegisterControlServiceResponseDTO struct {
	ServiceUUID       string `json:"service_id"`
	Name              string `json:"name"`
	DisplayName       string `json:"display_name"`
	PolicyUUID        string `json:"policy_id"`
	PolicyName        string `json:"policy_name"`
	AlreadyExisted    bool   `json:"already_existed"`
	PolicyWasAttached bool   `json:"policy_was_attached"`
}

// CreateTenantResponseDTO for tenant creation response
type CreateTenantResponseDTO struct {
	Tenant            TenantResponseDTO `json:"tenant"`
	DefaultClientID   string            `json:"default_client_id,omitempty"`
	DefaultProviderID string            `json:"default_provider_id,omitempty"`
}

// CreateAdminResponseDTO for admin creation response
type CreateAdminResponseDTO struct {
	User          UserResponseDTO   `json:"user"`
	TokenResponse *LoginResponseDTO `json:"token_response,omitempty"`
}
