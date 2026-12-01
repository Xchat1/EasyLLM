package openai

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func localCodexTestPayload(t *testing.T, accessToken string) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"OPENAI_API_KEY": nil,
		"tokens": map[string]any{
			"id_token":      "id-token",
			"access_token":  accessToken,
			"refresh_token": "refresh-token",
			"account_id":    "account-id",
		},
		"last_refresh": "2026-10-15T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("marshal auth payload: %v", err)
	}
	return payload
}

func mockCodexHome(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "codex-home")
	t.Setenv("CODEX_HOME", dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir CODEX_HOME: %v", err)
	}
	originalReadKeychain := codexReadKeychainCredential
	t.Cleanup(func() { codexReadKeychainCredential = originalReadKeychain })
	codexReadKeychainCredential = func(string) ([]byte, string, error) {
		return nil, "", errors.New("keychain unavailable")
	}
	return dir
}

func TestDetectLocalCodexCredentialReadsAuthFile(t *testing.T) {
	dir := mockCodexHome(t)
	path := filepath.Join(dir, "auth.json")
	if err := os.WriteFile(path, localCodexTestPayload(t, "file-access"), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	credential, source, err := DetectLocalCodexCredential()
	if err != nil {
		t.Fatalf("DetectLocalCodexCredential() error = %v", err)
	}
	if source != path {
		t.Fatalf("source = %q, want %q", source, path)
	}
	if credential.AccessToken != "file-access" || credential.RefreshToken != "refresh-token" || credential.AccountID != "account-id" {
		t.Fatalf("unexpected credential: %+v", credential)
	}
}

func TestDetectLocalCodexCredentialHonorsKeyringMode(t *testing.T) {
	dir := mockCodexHome(t)
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("cli_auth_credentials_store = \"keyring\"\n"), 0o600); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), localCodexTestPayload(t, "file-access"), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}
	codexReadKeychainCredential = func(gotDir string) ([]byte, string, error) {
		if gotDir != dir {
			t.Fatalf("keychain dir = %q, want %q", gotDir, dir)
		}
		return localCodexTestPayload(t, "keychain-access"), "keychain-source", nil
	}

	credential, source, err := DetectLocalCodexCredential()
	if err != nil {
		t.Fatalf("DetectLocalCodexCredential() error = %v", err)
	}
	if source != "keychain-source" || credential.AccessToken != "keychain-access" {
		t.Fatalf("unexpected keychain result: source=%q credential=%+v", source, credential)
	}
}

func TestDetectLocalCodexCredentialAutoFallsBackToFile(t *testing.T) {
	dir := mockCodexHome(t)
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("cli_auth_credentials_store = \"auto\"\n"), 0o600); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), localCodexTestPayload(t, "fallback-access"), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	credential, source, err := DetectLocalCodexCredential()
	if err != nil {
		t.Fatalf("DetectLocalCodexCredential() error = %v", err)
	}
	if source != filepath.Join(dir, "auth.json") || credential.AccessToken != "fallback-access" {
		t.Fatalf("unexpected fallback result: source=%q credential=%+v", source, credential)
	}
}

func TestDetectLocalCodexCredentialRejectsAPIKeyAndEphemeral(t *testing.T) {
	dir := mockCodexHome(t)
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(`{"OPENAI_API_KEY":"local-key"}`), 0o600); err != nil {
		t.Fatalf("write API auth.json: %v", err)
	}
	if _, _, err := DetectLocalCodexCredential(); err == nil || !strings.Contains(err.Error(), "API Key 模式") {
		t.Fatalf("expected API Key mode error, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("cli_auth_credentials_store = \"ephemeral\"\n"), 0o600); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}
	if _, _, err := DetectLocalCodexCredential(); err == nil || !strings.Contains(err.Error(), "ephemeral") {
		t.Fatalf("expected ephemeral error, got %v", err)
	}
}

func TestCodexKeychainAccountUsesCodexHomeHash(t *testing.T) {
	got := codexKeychainAccount("/Users/admin/.codex")
	if got != "cli|7b80b031a89d17a2" {
		t.Fatalf("codexKeychainAccount() = %q", got)
	}
}
