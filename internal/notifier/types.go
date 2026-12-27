package notifier

import "time"

// EmailConfigResponseDTO is the JSON representation of an email config record.
type EmailConfigResponseDTO struct {
	EmailConfigID string    `json:"email_config_id"`
	Provider      string    `json:"provider"`
	Host          string    `json:"host"`
	Port          int       `json:"port"`
	Username      string    `json:"username"`
	PasswordSet   bool      `json:"password_set"`
	FromAddress   string    `json:"from_address"`
	FromName      string    `json:"from_name"`
	ReplyTo       string    `json:"reply_to"`
	Encryption    string    `json:"encryption"`
	LogoURL       string    `json:"logo_url"`
	TestMode      bool      `json:"test_mode"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type EmailConfigUpdateRequestDTO struct {
	Provider    string `json:"provider"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	FromAddress string `json:"from_address"`
	FromName    string `json:"from_name"`
	ReplyTo     string `json:"reply_to"`
	Encryption  string `json:"encryption"`
	LogoURL     string `json:"logo_url"`
	TestMode    *bool  `json:"test_mode"`
}

type SMSConfigResponseDTO struct {
	SMSConfigID    string `json:"sms_config_id"`
	Provider       string `json:"provider"`
	AccountSID     string `json:"account_sid"`
	FromNumber     string `json:"from_number"`
	SenderID       string `json:"sender_id"`
	Region         string `json:"region"`
	TestMode       bool   `json:"test_mode"`
	DailySendLimit int    `json:"daily_send_limit"`
	Status         string `json:"status"`
	// AllowedProviders are the providers this deployment accepts on update
	// ("log" in development only), so the console offers no refused choice.
	AllowedProviders []string  `json:"allowed_providers"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type SMSConfigUpdateRequestDTO struct {
	Provider       string `json:"provider"`
	AccountSID     string `json:"account_sid"`
	AuthToken      string `json:"auth_token"`
	FromNumber     string `json:"from_number"`
	SenderID       string `json:"sender_id"`
	Region         string `json:"region"`
	DailySendLimit *int   `json:"daily_send_limit"`
	TestMode       *bool  `json:"test_mode"`
}

// ConfigStatusResponseDTO reports whether a delivery channel (email/SMS) is
// configured well enough to send. Lightweight; exposes no secrets.
type ConfigStatusResponseDTO struct {
	Configured bool   `json:"configured"`
	Provider   string `json:"provider,omitempty"`
	Status     string `json:"status,omitempty"`
}
