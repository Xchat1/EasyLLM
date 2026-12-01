package kiro

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"easyllm/internal/models"
)

func TestNormalizeRegion(t *testing.T) {
	if got := NormalizeRegion(""); got != "us-east-1" {
		t.Fatalf("expected us-east-1, got %q", got)
	}
	if got := NormalizeRegion("EU-CENTRAL-1"); got != "eu-central-1" {
		t.Fatalf("expected eu-central-1, got %q", got)
	}
	if got := NormalizeRegion("us-east-1.evil.com"); got != "us-east-1" {
		t.Fatalf("expected fallback us-east-1 for unsafe region, got %q", got)
	}
}

func TestFetchAccountQuotaAndAutoRefreshSocial(t *testing.T) {
	var refreshCalls int32
	var usageCalls int32

	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&refreshCalls, 1)
		if r.URL.Path != "/refreshToken" {
			t.Errorf("unexpected auth path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"accessToken":  "fresh-access-token",
			"refreshToken": "fresh-refresh-token",
			"expiresIn":    3600,
			"profileArn":   "arn:aws:codewhisperer:us-east-1:123456789012:profile/TEST",
		})
	}))
	defer authSrv.Close()

	cwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := atomic.AddInt32(&usageCalls, 1)
		if call == 1 && r.Header.Get("Authorization") == "Bearer stale-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Authorization") != "Bearer fresh-access-token" {
			t.Errorf("expected refreshed bearer token, got %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"nextDateReset": "2026-07-01T00:00:00Z",
			"overageConfiguration": {"overageStatus": "ENABLED"},
			"userInfo": {"email": "dev@example.com", "userId": "u-123"},
			"subscriptionInfo": {"subscriptionTitle": "KIRO PRO", "type": "Q_DEVELOPER_STANDALONE_PRO"},
			"usageBreakdownList": [{
				"resourceType": "CREDIT",
				"currentUsage": 120,
				"currentUsageWithPrecision": 125.5,
				"usageLimit": 500,
				"usageLimitWithPrecision": 500,
				"currentOverages": 0,
				"overageCapWithPrecision": 1000,
				"overageCharges": 0
			}]
		}`))
	}))
	defer cwSrv.Close()

	origAuth := socialAuthBaseURL
	origCW := codeWhispererBaseURL
	origClient := httpClientFactory
	t.Cleanup(func() {
		socialAuthBaseURL = origAuth
		codeWhispererBaseURL = origCW
		httpClientFactory = origClient
	})
	socialAuthBaseURL = func(string) string { return authSrv.URL }
	codeWhispererBaseURL = func(string) string { return cwSrv.URL }
	httpClientFactory = func() *http.Client { return authSrv.Client() }

	acc := &models.KiroAccount{
		ID:           "acc-1",
		Email:        "kiro-temp@kiro.local",
		AuthMethod:   "social",
		Region:       "us-east-1",
		AccessToken:  "stale-token",
		RefreshToken: "old-refresh",
	}

	if err := FetchAccountQuota(acc); err != nil {
		t.Fatalf("FetchAccountQuota failed: %v", err)
	}
	if atomic.LoadInt32(&refreshCalls) != 1 {
		t.Fatalf("expected 1 refresh call, got %d", refreshCalls)
	}
	if acc.Email != "dev@example.com" {
		t.Fatalf("expected email dev@example.com, got %q", acc.Email)
	}
	if acc.SubscriptionTitle != "KIRO PRO" {
		t.Fatalf("expected KIRO PRO, got %q", acc.SubscriptionTitle)
	}
	if acc.CreditUsed != 125.5 || acc.CreditLimit != 500 || acc.CreditRemaining != 374.5 {
		t.Fatalf("unexpected credit metrics: used=%v limit=%v remaining=%v", acc.CreditUsed, acc.CreditLimit, acc.CreditRemaining)
	}
	if acc.CreditPercentage != 75 {
		t.Fatalf("expected 75%% remaining, got %d%%", acc.CreditPercentage)
	}
	if !acc.OverageEnabled || acc.OverageCap != 1000 {
		t.Fatalf("unexpected overage fields: enabled=%v cap=%v", acc.OverageEnabled, acc.OverageCap)
	}
}

func TestFreeTrialCreditsIncludedWhenActive(t *testing.T) {
	cwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"userInfo": {"email": "trial@example.com"},
			"subscriptionInfo": {"subscriptionTitle": "KIRO FREE"},
			"usageBreakdownList": [{
				"resourceType": "CREDIT",
				"currentUsageWithPrecision": 10,
				"usageLimitWithPrecision": 50,
				"freeTrialInfo": {
					"freeTrialStatus": "ACTIVE",
					"currentUsageWithPrecision": 40,
					"usageLimitWithPrecision": 450,
					"freeTrialExpiry": 1798761600
				}
			}]
		}`))
	}))
	defer cwSrv.Close()

	origCW := codeWhispererBaseURL
	origClient := httpClientFactory
	t.Cleanup(func() {
		codeWhispererBaseURL = origCW
		httpClientFactory = origClient
	})
	codeWhispererBaseURL = func(string) string { return cwSrv.URL }
	httpClientFactory = func() *http.Client { return cwSrv.Client() }

	acc := &models.KiroAccount{
		AccessToken: "ok-token",
	}
	if err := FetchAccountQuota(acc); err != nil {
		t.Fatalf("FetchAccountQuota failed: %v", err)
	}
	if acc.CreditUsed != 50 || acc.CreditLimit != 500 || acc.CreditRemaining != 450 || acc.CreditPercentage != 90 {
		t.Fatalf("unexpected combined trial credits: used=%v limit=%v rem=%v pct=%d",
			acc.CreditUsed, acc.CreditLimit, acc.CreditRemaining, acc.CreditPercentage)
	}
	if acc.FreeTrialStatus != "ACTIVE" || acc.FreeTrialLimit != 450 || acc.FreeTrialUsed != 40 {
		t.Fatalf("unexpected free trial info: status=%q used=%v limit=%v",
			acc.FreeTrialStatus, acc.FreeTrialUsed, acc.FreeTrialLimit)
	}
}

func TestSyncAndDetectLocalKiro(t *testing.T) {
	tmpDir := t.TempDir()
	origCacheDir := ssoCacheDirProvider
	origCW := codeWhispererBaseURL
	origClient := httpClientFactory
	t.Cleanup(func() {
		ssoCacheDirProvider = origCacheDir
		codeWhispererBaseURL = origCW
		httpClientFactory = origClient
	})

	ssoCacheDirProvider = func() (string, error) { return tmpDir, nil }
	// Point quota call to a 500 server so DetectLocalKiroAccount still succeeds with local fields.
	cwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer cwSrv.Close()
	codeWhispererBaseURL = func(string) string { return cwSrv.URL }
	httpClientFactory = func() *http.Client { return cwSrv.Client() }

	exp := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	in := &models.KiroAccount{
		AuthMethod:   "idc",
		Provider:     "BuilderId",
		Region:       "us-east-1",
		AccessToken:  "idc-access",
		RefreshToken: "idc-refresh",
		ExpiresAt:    &exp,
		ClientID:     "cid-123",
		ClientSecret: "csec-456",
		StartURL:     "https://view.awsapps.com/start",
	}
	if err := SyncToLocalKiro(in); err != nil {
		t.Fatalf("SyncToLocalKiro failed: %v", err)
	}

	tokenPath := filepath.Join(tmpDir, "kiro-auth-token.json")
	info, err := os.Stat(tokenPath)
	if err != nil {
		t.Fatalf("expected token file at %s: %v", tokenPath, err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected 0600 perms, got %o", info.Mode().Perm())
	}

	detected, err := DetectLocalKiroAccount()
	if err != nil {
		t.Fatalf("DetectLocalKiroAccount failed: %v", err)
	}
	if detected.AuthMethod != "idc" || detected.AccessToken != "idc-access" || detected.ClientID != "cid-123" || detected.ClientSecret != "csec-456" {
		t.Fatalf("detected account mismatch: %+v", detected)
	}
}
