package antigravity

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"easyllm/internal/models"
)

func makeAgyIDToken(t *testing.T, claims map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": "none", "typ": "JWT"})
	if err != nil {
		t.Fatalf("marshal JWT header: %v", err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal JWT claims: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

func mockAgyPaths(t *testing.T, home, appDataDir string) {
	t.Helper()
	originalHomeDir := agyUserHomeDir
	originalGetenv := agyGetenv
	originalReadKeychainCredential := agyReadKeychainCredential
	originalWriteKeychainCredential := agyWriteKeychainCredential
	t.Cleanup(func() {
		agyUserHomeDir = originalHomeDir
		agyGetenv = originalGetenv
		agyReadKeychainCredential = originalReadKeychainCredential
		agyWriteKeychainCredential = originalWriteKeychainCredential
	})
	agyUserHomeDir = func() (string, error) { return home, nil }
	agyGetenv = func(key string) string {
		if key == agyAppDataDirEnv {
			return appDataDir
		}
		return ""
	}
	agyReadKeychainCredential = func() ([]byte, error) {
		return nil, errors.New("keychain unavailable")
	}
	agyWriteKeychainCredential = func([]byte) error { return nil }
}

func TestSyncAccountToLocalCLISynchronizesKeychainAndFile(t *testing.T) {
	home := t.TempDir()
	mockAgyPaths(t, home, "")
	var keychainPayload []byte
	agyWriteKeychainCredential = func(payload []byte) error {
		keychainPayload = append([]byte(nil), payload...)
		return nil
	}
	if err := SyncAccountToLocalCLI(&models.AntigravityAccount{
		AccessToken: "access-token", RefreshToken: "refresh-token", ExpiresIn: 3600,
	}); err != nil {
		t.Fatalf("SyncAccountToLocalCLI() error = %v", err)
	}
	filePayload, err := os.ReadFile(filepath.Join(home, ".gemini", agyCredentialFileName))
	if err != nil {
		t.Fatal(err)
	}
	if len(keychainPayload) == 0 || string(keychainPayload) != string(filePayload) {
		t.Fatal("current CLI keychain and legacy file must receive identical credentials")
	}
}

func TestSyncAccountToLocalCLIReportsKeychainFailure(t *testing.T) {
	mockAgyPaths(t, t.TempDir(), "")
	agyWriteKeychainCredential = func([]byte) error { return errors.New("keychain locked") }
	err := SyncAccountToLocalCLI(&models.AntigravityAccount{AccessToken: "token"})
	if err == nil || !strings.Contains(err.Error(), "同步 agy CLI 钥匙串失败") || !strings.Contains(err.Error(), "keychain locked") {
		t.Fatalf("expected actionable keychain failure, got %v", err)
	}
}

func TestAgyKeychainWriteCommandKeepsCredentialsOffProcessArguments(t *testing.T) {
	payload := []byte(`{"auth_method":"consumer","token":{"access_token":"dummy-access-token"}}`)
	cmd, err := agyKeychainWriteCommand(context.Background(), payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(cmd.Args) != 2 || cmd.Args[0] != "/usr/bin/security" || cmd.Args[1] != "-i" {
		t.Fatal("keychain command must only receive the interactive flag as an argument")
	}
	input, err := io.ReadAll(cmd.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "add-generic-password -U -s gemini -a antigravity -w "
	if !strings.HasPrefix(string(input), prefix) || !strings.HasSuffix(string(input), "\n") {
		t.Fatal("expected a single interactive keychain write command")
	}
	decoded, err := decodeAgyKeychainValue(strings.TrimSpace(strings.TrimPrefix(string(input), prefix)))
	if err != nil || string(decoded) != string(payload) {
		t.Fatal("keychain payload must match the encoding used by agy")
	}
	if _, err := agyKeychainWriteCommand(context.Background(), []byte(strings.Repeat("x", 4096))); err == nil {
		t.Fatal("expected rejection before security truncates an oversized credential")
	}
}

func TestSyncAccountToLocalCLI(t *testing.T) {
	home := t.TempDir()
	mockAgyPaths(t, home, "")

	idToken := "id-token"
	expiry := time.Date(2026, time.September, 23, 8, 30, 0, 0, time.UTC)
	account := &models.AntigravityAccount{
		AccessToken:     " access-token ",
		RefreshToken:    " refresh-token ",
		IDToken:         &idToken,
		ExpiryTimestamp: expiry.Unix(),
	}
	if err := SyncAccountToLocalCLI(account); err != nil {
		t.Fatalf("SyncAccountToLocalCLI() error = %v", err)
	}

	credentialPath := filepath.Join(home, ".gemini", agyCredentialFileName)
	payload, err := os.ReadFile(credentialPath)
	if err != nil {
		t.Fatalf("read CLI credential: %v", err)
	}
	var stored agyStoredToken
	if err := json.Unmarshal(payload, &stored); err != nil {
		t.Fatalf("unmarshal stored token: %v", err)
	}
	if stored.AuthMethod != "consumer" {
		t.Fatalf("unexpected auth method: %q", stored.AuthMethod)
	}
	if stored.Token.AccessToken != "access-token" || stored.Token.RefreshToken != "refresh-token" {
		t.Fatalf("unexpected stored OAuth token: %+v", stored.Token)
	}
	if stored.Token.TokenType != "Bearer" || !stored.Token.Expiry.Equal(expiry) {
		t.Fatalf("unexpected token type or expiry: %+v", stored.Token)
	}
	if strings.Contains(string(payload), "id_token") {
		t.Fatalf("agy credential must match the CLI schema and omit id_token: %s", payload)
	}
	if info, err := os.Stat(credentialPath); err != nil {
		t.Fatalf("stat CLI credential: %v", err)
	} else if info.Mode().Perm() != 0o600 {
		t.Fatalf("credential mode = %o, want 600", info.Mode().Perm())
	}
}

func TestSyncAccountToLocalCLIUsesConfiguredAppDataDir(t *testing.T) {
	home := t.TempDir()
	mockAgyPaths(t, home, "custom-gemini")

	if err := SyncAccountToLocalCLI(&models.AntigravityAccount{AccessToken: "token", ExpiresIn: 60}); err != nil {
		t.Fatalf("SyncAccountToLocalCLI() error = %v", err)
	}
	path := filepath.Join(home, "custom-gemini", agyCredentialFileName)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("configured credential path was not written: %v", err)
	}
}

func TestAgyCredentialPathAbsoluteAppDataDir(t *testing.T) {
	customDir := filepath.Join(t.TempDir(), "agy-data")
	got := agyCredentialPath("/ignored", customDir)
	want := filepath.Join(customDir, agyCredentialFileName)
	if got != want {
		t.Fatalf("agyCredentialPath() = %q, want %q", got, want)
	}
}

func TestDecodeAgyKeychainValue(t *testing.T) {
	payload := []byte(`{"auth_method":"consumer","token":{"access_token":"token"}}`)
	encoded := agyKeyringBase64Prefix + base64.StdEncoding.EncodeToString(payload)
	got, err := decodeAgyKeychainValue(encoded)
	if err != nil {
		t.Fatalf("decodeAgyKeychainValue() error = %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("decoded payload = %q, want %q", got, payload)
	}
	if _, err := decodeAgyKeychainValue("unsupported"); err == nil {
		t.Fatal("expected unsupported keychain format error")
	}
}

func TestSyncAccountToLocalCLIValidationAndWriteError(t *testing.T) {
	if err := SyncAccountToLocalCLI(nil); err == nil {
		t.Fatal("expected nil account error")
	}
	if err := SyncAccountToLocalCLI(&models.AntigravityAccount{}); err == nil {
		t.Fatal("expected missing access token error")
	}

	blockedHome := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blockedHome, []byte("blocked"), 0o600); err != nil {
		t.Fatalf("create blocking file: %v", err)
	}
	mockAgyPaths(t, blockedHome, "")
	err := SyncAccountToLocalCLI(&models.AntigravityAccount{AccessToken: "token", ExpiresIn: 60})
	if err == nil || !strings.Contains(err.Error(), "创建 agy CLI 凭据目录失败") {
		t.Fatalf("expected wrapped credential write error, got %v", err)
	}
}

func TestSyncAccountToLocalCLIHomeDirError(t *testing.T) {
	originalHomeDir := agyUserHomeDir
	t.Cleanup(func() { agyUserHomeDir = originalHomeDir })
	agyUserHomeDir = func() (string, error) { return "", errors.New("home unavailable") }

	err := SyncAccountToLocalCLI(&models.AntigravityAccount{AccessToken: "token", ExpiresIn: 60})
	if err == nil || !strings.Contains(err.Error(), "home unavailable") {
		t.Fatalf("expected wrapped home directory error, got %v", err)
	}
}

func TestDetectLocalAgyAccountReadsOAuthCredential(t *testing.T) {
	home := t.TempDir()
	mockAgyPaths(t, home, "")
	expiry := time.Now().Add(45 * time.Minute).Round(time.Second)
	idToken := makeAgyIDToken(t, map[string]any{
		"email": "agy@example.com",
		"name":  "Agy User",
	})
	payload, err := json.Marshal(agyStoredToken{
		Token: agyOAuthToken{
			AccessToken:  "local-access-token",
			RefreshToken: "local-refresh-token",
			TokenType:    "Bearer",
			Expiry:       expiry,
		},
		AuthMethod: "consumer",
		IDToken:    idToken,
	})
	if err != nil {
		t.Fatalf("marshal credential: %v", err)
	}
	credentialPath := filepath.Join(home, ".gemini", agyCredentialFileName)
	if err := os.MkdirAll(filepath.Dir(credentialPath), 0o700); err != nil {
		t.Fatalf("mkdir credential dir: %v", err)
	}
	if err := os.WriteFile(credentialPath, payload, 0o600); err != nil {
		t.Fatalf("write credential: %v", err)
	}

	account, path, warning, err := DetectLocalAgyAccount()
	if err != nil {
		t.Fatalf("DetectLocalAgyAccount() error = %v", err)
	}
	if path != credentialPath {
		t.Fatalf("credential path = %q, want %q", path, credentialPath)
	}
	if warning != "" {
		t.Fatalf("unexpected warning: %s", warning)
	}
	if account.Email != "agy@example.com" || account.DisplayName == nil || *account.DisplayName != "Agy User" {
		t.Fatalf("unexpected account identity: %+v", account)
	}
	if account.AccessToken != "local-access-token" || account.RefreshToken != "local-refresh-token" {
		t.Fatalf("unexpected OAuth tokens")
	}
	if account.IDToken == nil || *account.IDToken != idToken {
		t.Fatalf("expected id token to be imported")
	}
	if account.ExpiryTimestamp != expiry.Unix() || !account.Active {
		t.Fatalf("unexpected expiry or active state: %+v", account)
	}
}

func TestDetectLocalAgyAccountPrefersMacOSKeychain(t *testing.T) {
	home := t.TempDir()
	mockAgyPaths(t, home, "")
	expiry := time.Now().Add(55 * time.Minute).Round(time.Second)
	idToken := makeAgyIDToken(t, map[string]any{
		"email": "keychain@example.com",
		"name":  "Keychain User",
	})
	payload, err := json.Marshal(agyStoredToken{
		Token: agyOAuthToken{
			AccessToken:  "keychain-access-token",
			RefreshToken: "keychain-refresh-token",
			TokenType:    "Bearer",
			Expiry:       expiry,
		},
		AuthMethod: "consumer",
		IDToken:    idToken,
	})
	if err != nil {
		t.Fatalf("marshal keychain credential: %v", err)
	}
	agyReadKeychainCredential = func() ([]byte, error) { return payload, nil }

	account, source, warning, err := DetectLocalAgyAccount()
	if err != nil {
		t.Fatalf("DetectLocalAgyAccount() error = %v", err)
	}
	if source != "macOS 钥匙串: gemini/antigravity" {
		t.Fatalf("source = %q", source)
	}
	if warning != "" {
		t.Fatalf("unexpected warning: %s", warning)
	}
	if account.Email != "keychain@example.com" || account.AccessToken != "keychain-access-token" {
		t.Fatalf("unexpected keychain account: %+v", account)
	}
	if account.ExpiryTimestamp != expiry.Unix() {
		t.Fatalf("expiry = %d, want %d", account.ExpiryTimestamp, expiry.Unix())
	}
}

func TestDetectLocalAgyAccountFallsBackToGoogleUserInfo(t *testing.T) {
	home := t.TempDir()
	mockAgyPaths(t, home, "custom-agy")
	originalFetchUserInfo := agyFetchUserInfo
	t.Cleanup(func() { agyFetchUserInfo = originalFetchUserInfo })
	displayName := "Detected User"
	picture := "https://example.com/avatar.png"
	agyFetchUserInfo = func(accessToken string) (*UserInfo, error) {
		if accessToken != "access-only" {
			t.Fatalf("unexpected access token: %q", accessToken)
		}
		return &UserInfo{Email: "detected@example.com", Name: &displayName, Picture: &picture}, nil
	}
	payload, err := json.Marshal(agyStoredToken{
		Token:      agyOAuthToken{AccessToken: "access-only"},
		AuthMethod: "consumer",
	})
	if err != nil {
		t.Fatalf("marshal credential: %v", err)
	}
	credentialPath := filepath.Join(home, "custom-agy", agyCredentialFileName)
	if err := os.MkdirAll(filepath.Dir(credentialPath), 0o700); err != nil {
		t.Fatalf("mkdir credential dir: %v", err)
	}
	if err := os.WriteFile(credentialPath, payload, 0o600); err != nil {
		t.Fatalf("write credential: %v", err)
	}

	account, path, warning, err := DetectLocalAgyAccount()
	if err != nil {
		t.Fatalf("DetectLocalAgyAccount() error = %v", err)
	}
	if path != credentialPath || warning != "" || account.Email != "detected@example.com" {
		t.Fatalf("unexpected detection result: account=%+v path=%q warning=%q", account, path, warning)
	}
	if account.Picture == nil || *account.Picture != picture {
		t.Fatalf("expected picture to be imported")
	}
}

func TestDetectLocalAgyAccountReportsMissingCredential(t *testing.T) {
	home := t.TempDir()
	mockAgyPaths(t, home, "")

	_, path, _, err := DetectLocalAgyAccount()
	if err == nil || !strings.Contains(err.Error(), "未检测到本机 agy 授权（钥匙串或文件）") {
		t.Fatalf("expected missing credential error, got %v", err)
	}
	if path != filepath.Join(home, ".gemini", agyCredentialFileName) {
		t.Fatalf("unexpected missing credential path: %q", path)
	}
}
