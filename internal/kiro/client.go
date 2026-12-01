package kiro

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"easyllm/internal/httputil"
	"easyllm/internal/models"

	"github.com/google/uuid"
)

const (
	DefaultRegion = "us-east-1"
	KiroUserAgent = "KiroIDE"
)

var (
	validRegionRe = regexp.MustCompile(`^[a-z]{2}-[a-z]+-\d+$`)
	validHashRe   = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

	// Overridable hooks for unit testing.
	httpClientFactory = func() *http.Client {
		return &http.Client{
			Timeout: 20 * time.Second,
			Transport: &http.Transport{
				Proxy: httputil.DynamicProxyFromConfig,
			},
		}
	}
	socialAuthBaseURL = func(region string) string {
		return fmt.Sprintf("https://prod.%s.auth.desktop.kiro.dev", NormalizeRegion(region))
	}
	oidcBaseURL = func(region string) string {
		return fmt.Sprintf("https://oidc.%s.amazonaws.com", NormalizeRegion(region))
	}
	codeWhispererBaseURL = func(region string) string {
		return fmt.Sprintf("https://codewhisperer.%s.amazonaws.com", NormalizeRegion(region))
	}
	ssoCacheDirProvider = defaultSSOCacheDir
)

// NormalizeRegion validates and normalizes an AWS region string.
func NormalizeRegion(region string) string {
	r := strings.ToLower(strings.TrimSpace(region))
	if validRegionRe.MatchString(r) {
		return r
	}
	return DefaultRegion
}

// NormalizeAuthMethod normalizes Kiro authentication method to "social" or "idc".
func NormalizeAuthMethod(authMethod, provider, clientID, clientSecret string) string {
	m := strings.ToLower(strings.TrimSpace(authMethod))
	switch m {
	case "idc", "builder-id", "builderid", "enterprise", "aws_idc", "sso":
		return "idc"
	case "social", "google", "github":
		return "social"
	}
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "builderid" || p == "builder-id" || p == "enterprise" || p == "idc" {
		return "idc"
	}
	if strings.TrimSpace(clientID) != "" && strings.TrimSpace(clientSecret) != "" {
		return "idc"
	}
	return "social"
}

// LocalKiroTokenFile represents ~/.aws/sso/cache/kiro-auth-token.json.
type LocalKiroTokenFile struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken,omitempty"`
	ExpiresAt    string `json:"expiresAt,omitempty"`
	ClientIDHash string `json:"clientIdHash,omitempty"`
	AuthMethod   string `json:"authMethod,omitempty"`
	Provider     string `json:"provider,omitempty"`
	Region       string `json:"region,omitempty"`
	ProfileArn   string `json:"profileArn,omitempty"`
	StartURL     string `json:"startUrl,omitempty"`
}

// LocalOIDCClientFile represents ~/.aws/sso/cache/<clientIdHash>.json.
type LocalOIDCClientFile struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	ExpiresAt    string `json:"expiresAt,omitempty"`
	Region       string `json:"region,omitempty"`
	StartURL     string `json:"startUrl,omitempty"`
}

func defaultSSOCacheDir() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDir, ".aws", "sso", "cache"), nil
}

// GetLocalTokenPath returns the local path to Kiro's kiro-auth-token.json.
func GetLocalTokenPath() (string, error) {
	dir, err := ssoCacheDirProvider()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "kiro-auth-token.json"), nil
}

// RefreshAccountToken refreshes the Kiro access token using either Kiro Desktop Social auth
// or AWS SSO OIDC (Builder ID / IAM Identity Center).
func RefreshAccountToken(account *models.KiroAccount) error {
	if account == nil {
		return fmt.Errorf("账号不能为空")
	}
	refreshToken := strings.TrimSpace(account.RefreshToken)
	if refreshToken == "" {
		return fmt.Errorf("缺少 refresh_token，无法刷新凭据")
	}

	region := NormalizeRegion(account.Region)
	account.Region = region
	method := NormalizeAuthMethod(account.AuthMethod, account.Provider, account.ClientID, account.ClientSecret)
	account.AuthMethod = method

	if method == "idc" {
		return refreshOIDCToken(account, region, refreshToken)
	}
	return refreshSocialToken(account, region, refreshToken)
}

func refreshSocialToken(account *models.KiroAccount, region, refreshToken string) error {
	endpoint := strings.TrimRight(socialAuthBaseURL(region), "/") + "/refreshToken"
	payload, _ := json.Marshal(map[string]string{
		"refreshToken": refreshToken,
	})

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", KiroUserAgent)

	resp, err := httpClientFactory().Do(req)
	if err != nil {
		return fmt.Errorf("连接 Kiro 认证服务失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		account.Status = "expired"
		msg := fmt.Sprintf("Kiro Refresh Token 已失效 (%d)", resp.StatusCode)
		account.StatusMessage = &msg
		return fmt.Errorf("%s", msg)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("刷新 Kiro Social Token 失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var out struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		ExpiresIn    int    `json:"expiresIn"`
		ProfileArn   string `json:"profileArn"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return fmt.Errorf("解析 Kiro Token 刷新响应失败: %w", err)
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return fmt.Errorf("Kiro Token 刷新响应中缺少 accessToken")
	}

	account.AccessToken = strings.TrimSpace(out.AccessToken)
	if strings.TrimSpace(out.RefreshToken) != "" {
		account.RefreshToken = strings.TrimSpace(out.RefreshToken)
	}
	if strings.TrimSpace(out.ProfileArn) != "" {
		account.ProfileArn = strings.TrimSpace(out.ProfileArn)
	}
	if out.ExpiresIn > 0 {
		exp := time.Now().UTC().Add(time.Duration(out.ExpiresIn) * time.Second)
		account.ExpiresAt = &exp
	}
	return nil
}

func refreshOIDCToken(account *models.KiroAccount, region, refreshToken string) error {
	if strings.TrimSpace(account.ClientID) == "" || strings.TrimSpace(account.ClientSecret) == "" {
		return fmt.Errorf("IdC / Builder ID 刷新需要提供 client_id 和 client_secret")
	}
	endpoint := strings.TrimRight(oidcBaseURL(region), "/") + "/token"
	payload, _ := json.Marshal(map[string]string{
		"clientId":     strings.TrimSpace(account.ClientID),
		"clientSecret": strings.TrimSpace(account.ClientSecret),
		"refreshToken": refreshToken,
		"grantType":    "refresh_token",
	})

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", KiroUserAgent)

	resp, err := httpClientFactory().Do(req)
	if err != nil {
		return fmt.Errorf("连接 AWS SSO OIDC 服务失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		account.Status = "expired"
		msg := fmt.Sprintf("AWS SSO OIDC 凭据已失效 (%d)", resp.StatusCode)
		account.StatusMessage = &msg
		return fmt.Errorf("%s", msg)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("刷新 AWS SSO OIDC Token 失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var out struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		ExpiresIn    int    `json:"expiresIn"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return fmt.Errorf("解析 AWS SSO OIDC 响应失败: %w", err)
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return fmt.Errorf("AWS SSO OIDC 响应中缺少 accessToken")
	}

	account.AccessToken = strings.TrimSpace(out.AccessToken)
	if strings.TrimSpace(out.RefreshToken) != "" {
		account.RefreshToken = strings.TrimSpace(out.RefreshToken)
	}
	if out.ExpiresIn > 0 {
		exp := time.Now().UTC().Add(time.Duration(out.ExpiresIn) * time.Second)
		account.ExpiresAt = &exp
	}
	return nil
}

type kiroUsageLimitsResponse struct {
	NextDateReset        json.RawMessage `json:"nextDateReset"`
	OverageConfiguration *struct {
		OverageStatus string `json:"overageStatus"`
	} `json:"overageConfiguration"`
	SubscriptionInfo *struct {
		SubscriptionTitle string `json:"subscriptionTitle"`
		Type              string `json:"type"`
	} `json:"subscriptionInfo"`
	UserInfo *struct {
		Email  string `json:"email"`
		UserID string `json:"userId"`
	} `json:"userInfo"`
	UsageBreakdownList []kiroUsageBreakdown `json:"usageBreakdownList"`
}

type kiroUsageBreakdown struct {
	ResourceType              string          `json:"resourceType"`
	DisplayName               string          `json:"displayName"`
	CurrentUsage              float64         `json:"currentUsage"`
	CurrentUsageWithPrecision *float64        `json:"currentUsageWithPrecision"`
	UsageLimit                float64         `json:"usageLimit"`
	UsageLimitWithPrecision   *float64        `json:"usageLimitWithPrecision"`
	CurrentOverages           float64         `json:"currentOverages"`
	OverageCap                float64         `json:"overageCap"`
	OverageCapWithPrecision   *float64        `json:"overageCapWithPrecision"`
	OverageCharges            float64         `json:"overageCharges"`
	NextDateReset             json.RawMessage `json:"nextDateReset"`
	FreeTrialInfo             *struct {
		FreeTrialStatus           string          `json:"freeTrialStatus"`
		CurrentUsage              float64         `json:"currentUsage"`
		CurrentUsageWithPrecision *float64        `json:"currentUsageWithPrecision"`
		UsageLimit                float64         `json:"usageLimit"`
		UsageLimitWithPrecision   *float64        `json:"usageLimitWithPrecision"`
		FreeTrialExpiry           json.RawMessage `json:"freeTrialExpiry"`
	} `json:"freeTrialInfo"`
}

func parseFlexibleTimestamp(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var strVal string
	if err := json.Unmarshal(raw, &strVal); err == nil {
		return strings.TrimSpace(strVal)
	}
	var numVal float64
	if err := json.Unmarshal(raw, &numVal); err == nil && numVal > 0 {
		// Values > 1e12 are milliseconds; otherwise seconds.
		if numVal > 1e12 {
			return time.UnixMilli(int64(numVal)).UTC().Format(time.RFC3339)
		}
		return time.Unix(int64(numVal), 0).UTC().Format(time.RFC3339)
	}
	return ""
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func parseUsageLimits(body []byte) (*kiroUsageLimitsResponse, error) {
	var resp kiroUsageLimitsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析 Kiro 配额响应失败: %w", err)
	}
	if resp.SubscriptionInfo == nil && len(resp.UsageBreakdownList) == 0 && resp.UserInfo == nil {
		return nil, fmt.Errorf("Kiro 配额响应未包含有效的套餐或额度数据")
	}
	return &resp, nil
}

// FetchAccountQuota queries Kiro's CodeWhisperer getUsageLimits endpoint and updates account metrics.
// If the access token is missing or expired (or returns 401), it refreshes automatically when a refresh token is available.
func FetchAccountQuota(account *models.KiroAccount) error {
	if account == nil {
		return fmt.Errorf("账号不能为空")
	}

	account.Region = NormalizeRegion(account.Region)
	account.AuthMethod = NormalizeAuthMethod(account.AuthMethod, account.Provider, account.ClientID, account.ClientSecret)

	refreshed := false
	needsRefresh := strings.TrimSpace(account.AccessToken) == "" ||
		(account.ExpiresAt != nil && time.Until(*account.ExpiresAt) < 2*time.Minute)
	if needsRefresh && strings.TrimSpace(account.RefreshToken) != "" {
		if err := RefreshAccountToken(account); err != nil {
			if strings.TrimSpace(account.AccessToken) == "" {
				account.Status = "expired"
				msg := err.Error()
				account.StatusMessage = &msg
				return err
			}
		} else {
			refreshed = true
		}
	}

	if strings.TrimSpace(account.AccessToken) == "" {
		account.Status = "expired"
		msg := "缺少 access_token，无法查询 Kiro 配额"
		account.StatusMessage = &msg
		return fmt.Errorf("%s", msg)
	}

	bodyBytes, statusCode, err := requestUsageLimits(account)
	if err != nil {
		account.Status = "error"
		msg := fmt.Sprintf("连接 Kiro API 失败: %v", err)
		account.StatusMessage = &msg
		return err
	}

	// Retry once after token refresh on 401.
	if statusCode == http.StatusUnauthorized && !refreshed && strings.TrimSpace(account.RefreshToken) != "" {
		if refreshErr := RefreshAccountToken(account); refreshErr == nil {
			bodyBytes, statusCode, err = requestUsageLimits(account)
			if err != nil {
				account.Status = "error"
				msg := fmt.Sprintf("连接 Kiro API 失败: %v", err)
				account.StatusMessage = &msg
				return err
			}
		}
	}

	if statusCode == http.StatusUnauthorized {
		account.Status = "expired"
		msg := "Kiro Token 已过期或未授权 (401)"
		account.StatusMessage = &msg
		return fmt.Errorf("kiro 凭据无效或已失效 (401)")
	}
	if statusCode == http.StatusForbidden {
		account.Status = "forbidden"
		msg := "Kiro API 拒绝访问 (403)"
		account.StatusMessage = &msg
		return fmt.Errorf("kiro 访问受限 (403)")
	}
	if statusCode != http.StatusOK {
		account.Status = "error"
		msg := fmt.Sprintf("Kiro API 返回错误 (%d): %s", statusCode, strings.TrimSpace(string(bodyBytes)))
		account.StatusMessage = &msg
		return fmt.Errorf("%s", msg)
	}

	usage, err := parseUsageLimits(bodyBytes)
	if err != nil {
		account.Status = "error"
		msg := err.Error()
		account.StatusMessage = &msg
		return err
	}

	applyUsageLimits(account, usage, bodyBytes)
	return nil
}

func requestUsageLimits(account *models.KiroAccount) ([]byte, int, error) {
	base := strings.TrimRight(codeWhispererBaseURL(account.Region), "/")
	u, err := url.Parse(base + "/getUsageLimits")
	if err != nil {
		return nil, 0, err
	}
	q := u.Query()
	q.Set("isEmailRequired", "true")
	q.Set("origin", "AI_EDITOR")
	q.Set("resourceType", "AGENTIC_REQUEST")
	if strings.TrimSpace(account.ProfileArn) != "" {
		q.Set("profileArn", strings.TrimSpace(account.ProfileArn))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(account.AccessToken))
	req.Header.Set("User-Agent", KiroUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := httpClientFactory().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return bodyBytes, resp.StatusCode, nil
}

func applyUsageLimits(account *models.KiroAccount, usage *kiroUsageLimitsResponse, rawBody []byte) {
	account.Status = "active"
	account.StatusMessage = nil

	if usage.UserInfo != nil {
		if email := strings.TrimSpace(usage.UserInfo.Email); email != "" {
			if account.Email == "" || strings.HasSuffix(account.Email, "@kiro.local") || strings.HasSuffix(account.Email, "@example.com") {
				account.Email = email
			}
		}
		if uid := strings.TrimSpace(usage.UserInfo.UserID); uid != "" {
			account.UserID = uid
		}
	}

	if usage.SubscriptionInfo != nil {
		if title := strings.TrimSpace(usage.SubscriptionInfo.SubscriptionTitle); title != "" {
			account.SubscriptionTitle = title
		}
		if subType := strings.TrimSpace(usage.SubscriptionInfo.Type); subType != "" {
			account.SubscriptionType = subType
		}
	}

	if usage.OverageConfiguration != nil {
		account.OverageEnabled = strings.EqualFold(usage.OverageConfiguration.OverageStatus, "ENABLED")
	}

	if resetAt := parseFlexibleTimestamp(usage.NextDateReset); resetAt != "" {
		account.NextResetAt = resetAt
	}

	var breakdown *kiroUsageBreakdown
	for i := range usage.UsageBreakdownList {
		if strings.EqualFold(usage.UsageBreakdownList[i].ResourceType, "CREDIT") {
			breakdown = &usage.UsageBreakdownList[i]
			break
		}
	}
	if breakdown == nil && len(usage.UsageBreakdownList) > 0 {
		breakdown = &usage.UsageBreakdownList[0]
	}

	if breakdown != nil {
		used := breakdown.CurrentUsage
		if breakdown.CurrentUsageWithPrecision != nil {
			used = *breakdown.CurrentUsageWithPrecision
		}
		limit := breakdown.UsageLimit
		if breakdown.UsageLimitWithPrecision != nil {
			limit = *breakdown.UsageLimitWithPrecision
		}

		overageCap := breakdown.OverageCap
		if breakdown.OverageCapWithPrecision != nil {
			overageCap = *breakdown.OverageCapWithPrecision
		}

		account.OverageUsed = round2(breakdown.CurrentOverages)
		account.OverageCap = round2(overageCap)
		account.OverageCharges = round2(breakdown.OverageCharges)

		if resetAt := parseFlexibleTimestamp(breakdown.NextDateReset); resetAt != "" {
			account.NextResetAt = resetAt
		}

		account.FreeTrialUsed = 0
		account.FreeTrialLimit = 0
		account.FreeTrialStatus = ""
		account.FreeTrialExpiry = ""

		totalUsed := used
		totalLimit := limit
		if breakdown.FreeTrialInfo != nil {
			ft := breakdown.FreeTrialInfo
			ftUsed := ft.CurrentUsage
			if ft.CurrentUsageWithPrecision != nil {
				ftUsed = *ft.CurrentUsageWithPrecision
			}
			ftLimit := ft.UsageLimit
			if ft.UsageLimitWithPrecision != nil {
				ftLimit = *ft.UsageLimitWithPrecision
			}
			account.FreeTrialUsed = round2(ftUsed)
			account.FreeTrialLimit = round2(ftLimit)
			account.FreeTrialStatus = strings.TrimSpace(ft.FreeTrialStatus)
			account.FreeTrialExpiry = parseFlexibleTimestamp(ft.FreeTrialExpiry)

			if strings.EqualFold(account.FreeTrialStatus, "ACTIVE") && ftLimit > 0 {
				totalUsed += ftUsed
				totalLimit += ftLimit
			}
		}

		account.CreditUsed = round2(totalUsed)
		account.CreditLimit = round2(totalLimit)
		remaining := totalLimit - totalUsed
		if remaining < 0 {
			remaining = 0
		}
		account.CreditRemaining = round2(remaining)

		if totalLimit > 0 {
			pct := int(math.Round((remaining * 100) / totalLimit))
			if pct < 0 {
				pct = 0
			} else if pct > 100 {
				pct = 100
			}
			account.CreditPercentage = pct
		} else if totalUsed > 0 {
			account.CreditPercentage = 0
		} else {
			account.CreditPercentage = 100
		}
	}

	rawStr := string(rawBody)
	account.RawUsageJSON = &rawStr
	now := time.Now()
	account.LastRefreshAt = &now
}

// DetectLocalKiroAccount inspects ~/.aws/sso/cache/kiro-auth-token.json (and optional OIDC client cache)
// and returns a populated KiroAccount.
func DetectLocalKiroAccount() (*models.KiroAccount, error) {
	cacheDir, err := ssoCacheDirProvider()
	if err != nil {
		return nil, err
	}
	tokenPath := filepath.Join(cacheDir, "kiro-auth-token.json")
	data, err := os.ReadFile(tokenPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("未检测到本地 Kiro 凭据文件: %s (请确认已安装并登录 Kiro IDE)", tokenPath)
		}
		return nil, fmt.Errorf("读取本地 Kiro 凭据文件失败: %w", err)
	}

	var tokenFile LocalKiroTokenFile
	if err := json.Unmarshal(data, &tokenFile); err != nil {
		return nil, fmt.Errorf("解析本地 Kiro 凭据 JSON 失败: %w", err)
	}
	if strings.TrimSpace(tokenFile.AccessToken) == "" && strings.TrimSpace(tokenFile.RefreshToken) == "" {
		return nil, fmt.Errorf("本地 Kiro 凭据中未找到有效 Token (请先在 Kiro IDE 中登录)")
	}

	var clientID, clientSecret string
	startURL := strings.TrimSpace(tokenFile.StartURL)
	region := strings.TrimSpace(tokenFile.Region)
	hash := strings.TrimSpace(tokenFile.ClientIDHash)
	if hash != "" && validHashRe.MatchString(hash) {
		clientPath := filepath.Join(cacheDir, hash+".json")
		if clientData, err := os.ReadFile(clientPath); err == nil {
			var clientFile LocalOIDCClientFile
			if json.Unmarshal(clientData, &clientFile) == nil {
				clientID = strings.TrimSpace(clientFile.ClientID)
				clientSecret = strings.TrimSpace(clientFile.ClientSecret)
				if startURL == "" {
					startURL = strings.TrimSpace(clientFile.StartURL)
				}
				if region == "" {
					region = strings.TrimSpace(clientFile.Region)
				}
			}
		}
	}

	var expiresAt *time.Time
	if strings.TrimSpace(tokenFile.ExpiresAt) != "" {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(tokenFile.ExpiresAt)); err == nil {
			expiresAt = &t
		}
	}

	authMethod := NormalizeAuthMethod(tokenFile.AuthMethod, tokenFile.Provider, clientID, clientSecret)
	acc := &models.KiroAccount{
		ID:                uuid.New().String(),
		Email:             fmt.Sprintf("kiro-%s@kiro.local", uuid.New().String()[:6]),
		AuthMethod:        authMethod,
		Provider:          strings.TrimSpace(tokenFile.Provider),
		Region:            NormalizeRegion(region),
		AccessToken:       strings.TrimSpace(tokenFile.AccessToken),
		RefreshToken:      strings.TrimSpace(tokenFile.RefreshToken),
		ExpiresAt:         expiresAt,
		ProfileArn:        strings.TrimSpace(tokenFile.ProfileArn),
		ClientID:          clientID,
		ClientSecret:      clientSecret,
		ClientIDHash:      hash,
		StartURL:          startURL,
		SubscriptionTitle: "KIRO FREE",
		Status:            "active",
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}

	_ = FetchAccountQuota(acc)
	return acc, nil
}

// SyncToLocalKiro atomically writes the account credentials to ~/.aws/sso/cache/kiro-auth-token.json
// (and <clientIdHash>.json when IdC/Builder ID OIDC client credentials are present).
func SyncToLocalKiro(account *models.KiroAccount) error {
	if account == nil {
		return fmt.Errorf("账号不能为空")
	}
	cacheDir, err := ssoCacheDirProvider()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cacheDir, 0700); err != nil {
		return fmt.Errorf("创建 AWS SSO 缓存目录失败: %w", err)
	}

	region := NormalizeRegion(account.Region)
	method := NormalizeAuthMethod(account.AuthMethod, account.Provider, account.ClientID, account.ClientSecret)

	clientIDHash := strings.TrimSpace(account.ClientIDHash)
	if method == "idc" && strings.TrimSpace(account.ClientID) != "" && strings.TrimSpace(account.ClientSecret) != "" {
		if clientIDHash == "" || !validHashRe.MatchString(clientIDHash) {
			seed := strings.TrimSpace(account.StartURL)
			if seed == "" {
				seed = strings.TrimSpace(account.ClientID)
			}
			sum := sha1.Sum([]byte(seed))
			clientIDHash = hex.EncodeToString(sum[:])
		}
		oidcPayload := LocalOIDCClientFile{
			ClientID:     strings.TrimSpace(account.ClientID),
			ClientSecret: strings.TrimSpace(account.ClientSecret),
			Region:       region,
			StartURL:     strings.TrimSpace(account.StartURL),
		}
		if err := writeJSONAtomic(filepath.Join(cacheDir, clientIDHash+".json"), oidcPayload); err != nil {
			return fmt.Errorf("写入本地 OIDC 客户端缓存失败: %w", err)
		}
	}

	expStr := ""
	if account.ExpiresAt != nil && !account.ExpiresAt.IsZero() {
		expStr = account.ExpiresAt.UTC().Format(time.RFC3339)
	} else {
		expStr = time.Now().UTC().Add(1 * time.Hour).Format(time.RFC3339)
	}

	authMethodWire := "social"
	if method == "idc" {
		authMethodWire = "IdC"
	}

	tokenPayload := LocalKiroTokenFile{
		AccessToken:  strings.TrimSpace(account.AccessToken),
		RefreshToken: strings.TrimSpace(account.RefreshToken),
		ExpiresAt:    expStr,
		ClientIDHash: clientIDHash,
		AuthMethod:   authMethodWire,
		Provider:     strings.TrimSpace(account.Provider),
		Region:       region,
		ProfileArn:   strings.TrimSpace(account.ProfileArn),
		StartURL:     strings.TrimSpace(account.StartURL),
	}

	if err := writeJSONAtomic(filepath.Join(cacheDir, "kiro-auth-token.json"), tokenPayload); err != nil {
		return fmt.Errorf("写入本地 Kiro 凭据文件失败: %w", err)
	}
	return nil
}

func writeJSONAtomic(targetPath string, value interface{}) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(targetPath)
	tmpFile, err := os.CreateTemp(dir, ".kiro-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Chmod(0600); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Wakeup tests connectivity to Kiro API with account credentials.
func Wakeup(account *models.KiroAccount) (*models.KiroWakeupResponse, error) {
	start := time.Now()
	err := FetchAccountQuota(account)
	duration := time.Since(start).Milliseconds()

	if err != nil {
		return &models.KiroWakeupResponse{
			Success:           false,
			Email:             account.Email,
			SubscriptionTitle: account.SubscriptionTitle,
			DurationMS:        duration,
			Message:           fmt.Sprintf("唤醒失败: %v", err),
		}, err
	}

	return &models.KiroWakeupResponse{
		Success:           true,
		Email:             account.Email,
		SubscriptionTitle: account.SubscriptionTitle,
		CreditRemaining:   account.CreditRemaining,
		CreditLimit:       account.CreditLimit,
		DurationMS:        duration,
		Message:           "唤醒连通测试成功！Kiro API 响应正常。",
	}, nil
}
