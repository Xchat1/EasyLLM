package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupEnvFiles(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	workingDir := filepath.Join(root, "app-resources")
	if err := os.MkdirAll(workingDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(workingDir)
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, ".config"))
	t.Setenv("AppData", filepath.Join(root, "AppData"))
	userDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	userEnv := filepath.Join(userDir, "EasyLLM", ".env")
	if err := os.MkdirAll(filepath.Dir(userEnv), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ANTIGRAVITY_OAUTH_CLIENT_ID", "ANTIGRAVITY_OAUTH_CLIENT_SECRET"} {
		// Register cleanup for both pre-existing values and values loaded by LoadEnv.
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(workingDir, ".env"), userEnv
}

func writeEnvFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadEnvFromUserDirectoryWithoutWorkingEnv(t *testing.T) {
	_, userEnv := setupEnvFiles(t)
	writeEnvFile(t, userEnv, "ANTIGRAVITY_OAUTH_CLIENT_SECRET=local-test-secret\n")
	if err := LoadEnv(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("ANTIGRAVITY_OAUTH_CLIENT_SECRET") != "local-test-secret" {
		t.Fatal("desktop app must load OAuth credentials from the per-user .env")
	}
}

func TestLoadEnvPrecedence(t *testing.T) {
	workingEnv, userEnv := setupEnvFiles(t)
	writeEnvFile(t, userEnv, "ANTIGRAVITY_OAUTH_CLIENT_ID=user-client\nANTIGRAVITY_OAUTH_CLIENT_SECRET=user-secret\n")
	writeEnvFile(t, workingEnv, "ANTIGRAVITY_OAUTH_CLIENT_SECRET=working-secret\n")
	t.Setenv("ANTIGRAVITY_OAUTH_CLIENT_ID", "process-client")
	if err := LoadEnv(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("ANTIGRAVITY_OAUTH_CLIENT_ID") != "process-client" {
		t.Fatal("process environment must take precedence over .env files")
	}
	if os.Getenv("ANTIGRAVITY_OAUTH_CLIENT_SECRET") != "working-secret" {
		t.Fatal("working directory .env must take precedence over the per-user .env")
	}
}

func TestLoadEnvFillsMissingWorkingValues(t *testing.T) {
	workingEnv, userEnv := setupEnvFiles(t)
	writeEnvFile(t, workingEnv, "ANTIGRAVITY_OAUTH_CLIENT_ID=working-client\n")
	writeEnvFile(t, userEnv, "ANTIGRAVITY_OAUTH_CLIENT_ID=user-client\nANTIGRAVITY_OAUTH_CLIENT_SECRET=user-secret\n")
	if err := LoadEnv(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("ANTIGRAVITY_OAUTH_CLIENT_ID") != "working-client" || os.Getenv("ANTIGRAVITY_OAUTH_CLIENT_SECRET") != "user-secret" {
		t.Fatal("per-user .env must fill missing values without overriding working configuration")
	}
}

func TestLoadEnvMissingFilesAreOptional(t *testing.T) {
	setupEnvFiles(t)
	if err := LoadEnv(); err != nil {
		t.Fatalf("missing optional .env files must not prevent startup: %v", err)
	}
}

func TestLoadEnvInvalidFileDoesNotExposeSecrets(t *testing.T) {
	_, userEnv := setupEnvFiles(t)
	writeEnvFile(t, userEnv, "INVALID!KEY=private-test-secret\n")
	err := LoadEnv()
	if err == nil {
		t.Fatal("invalid .env must produce a configuration error")
	}
	if strings.Contains(err.Error(), "private-test-secret") {
		t.Fatal("configuration errors must not expose file contents")
	}
}
