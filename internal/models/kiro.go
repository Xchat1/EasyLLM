package models

import "time"

// KiroAccount represents an AWS Kiro IDE account with OAuth/SSO credentials and credit quota info.
type KiroAccount struct {
	ID          string  `json:"id" gorm:"primaryKey"`
	Email       string  `json:"email" gorm:"index"`
	UserID      string  `json:"user_id,omitempty"`
	DisplayName *string `json:"display_name,omitempty"`

	// Auth & Credentials
	AuthMethod   string     `json:"auth_method" gorm:"default:'social'"` // social, idc
	Provider     string     `json:"provider,omitempty"`                  // Google, Github, BuilderId, Enterprise
	Region       string     `json:"region" gorm:"default:'us-east-1'"`
	AccessToken  string     `json:"access_token"`
	RefreshToken string     `json:"refresh_token,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	ProfileArn   string     `json:"profile_arn,omitempty"`
	ClientID     string     `json:"client_id,omitempty"`
	ClientSecret string     `json:"client_secret,omitempty"`
	ClientIDHash string     `json:"client_id_hash,omitempty"`
	StartURL     string     `json:"start_url,omitempty"`

	// Subscription & Credits
	SubscriptionTitle string  `json:"subscription_title" gorm:"default:'KIRO FREE'"`
	SubscriptionType  string  `json:"subscription_type,omitempty"`
	CreditUsed        float64 `json:"credit_used"`
	CreditLimit       float64 `json:"credit_limit"`
	CreditRemaining   float64 `json:"credit_remaining"`
	CreditPercentage  int     `json:"credit_percentage"` // remaining % (0-100)

	// Free Trial Credits
	FreeTrialUsed   float64 `json:"free_trial_used"`
	FreeTrialLimit  float64 `json:"free_trial_limit"`
	FreeTrialStatus string  `json:"free_trial_status,omitempty"`
	FreeTrialExpiry string  `json:"free_trial_expiry,omitempty"`

	// Overage
	OverageEnabled bool    `json:"overage_enabled"`
	OverageUsed    float64 `json:"overage_used"`
	OverageCap     float64 `json:"overage_cap"`
	OverageCharges float64 `json:"overage_charges"`
	NextResetAt    string  `json:"next_reset_at,omitempty"`

	RawUsageJSON  *string    `json:"raw_usage_json,omitempty" gorm:"type:text"`
	Active        bool       `json:"active" gorm:"default:false;index"`
	Status        string     `json:"status" gorm:"default:'active'"` // active, expired, forbidden, error
	StatusMessage *string    `json:"status_message,omitempty"`
	TagName       *string    `json:"tag_name,omitempty"`
	TagColor      *string    `json:"tag_color,omitempty"`
	Notes         *string    `json:"notes,omitempty" gorm:"type:text"`
	LastRefreshAt *time.Time `json:"last_refresh_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// KiroWakeupResponse defines output from a Kiro wakeup connectivity test.
type KiroWakeupResponse struct {
	Success           bool    `json:"success"`
	Email             string  `json:"email"`
	SubscriptionTitle string  `json:"subscription_title"`
	CreditRemaining   float64 `json:"credit_remaining"`
	CreditLimit       float64 `json:"credit_limit"`
	DurationMS        int64   `json:"duration_ms"`
	Message           string  `json:"message"`
}
