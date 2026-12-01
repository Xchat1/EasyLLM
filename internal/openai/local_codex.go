package openai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const codexKeychainService = "Codex Auth"

var codexReadKeychainCredential = readCodexKeychainCredential

// LocalCodexCredential is the OAuth credential currently selected by Codex.
// It intentionally omits API keys so a local EasyLLM proxy key cannot be
// imported back into EasyLLM and create a request loop.
type LocalCodexCredential struct {
	IDToken      string
	AccessToken  string
	RefreshToken string
	AccountID    string
	LastRefresh  string
}

type localCodexAuthFile struct {
	OpenAIAPIKey *string `json:"OPENAI_API_KEY"`
	Tokens       *struct {
		IDToken      string `json:"id_token"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		AccountID    string `json:"account_id"`
	} `json:"tokens"`
	LastRefresh string `json:"last_refresh"`
}

func codexCredentialStoreMode(codexDir string) string {
	payload, err := os.ReadFile(filepath.Join(codexDir, "config.toml"))
	if err != nil {
		return ""
	}
	inSection := false
	for _, line := range strings.Split(string(payload), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inSection = true
			continue
		}
		if inSection {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "cli_auth_credentials_store" {
			continue
		}
		value = strings.TrimSpace(strings.SplitN(value, "#", 2)[0])
		if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		}
		return strings.ToLower(strings.TrimSpace(value))
	}
	return ""
}

func codexKeychainAccount(codexDir string) string {
	digest := sha256.Sum256([]byte(filepath.Clean(codexDir)))
	return "cli|" + hex.EncodeToString(digest[:8])
}

func readCodexKeychainCredential(codexDir string) ([]byte, string, error) {
	if runtime.GOOS != "darwin" {
		return nil, "", fmt.Errorf("当前系统不支持 macOS 钥匙串")
	}
	account := codexKeychainAccount(codexDir)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(
		ctx,
		"/usr/bin/security",
		"find-generic-password",
		"-s", codexKeychainService,
		"-a", account,
		"-w",
	).Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", fmt.Errorf("读取 Codex 钥匙串授权超时")
		}
		return nil, "", fmt.Errorf("未检测到 Codex 钥匙串授权")
	}
	return output, fmt.Sprintf("macOS 钥匙串: %s/%s", codexKeychainService, account), nil
}

func parseLocalCodexCredential(payload []byte, source string) (*LocalCodexCredential, string, error) {
	var auth localCodexAuthFile
	if err := json.Unmarshal(payload, &auth); err != nil {
		return nil, source, fmt.Errorf("解析本机 Codex 授权失败: %w", err)
	}
	if auth.Tokens == nil {
		if auth.OpenAIAPIKey != nil && strings.TrimSpace(*auth.OpenAIAPIKey) != "" {
			return nil, source, fmt.Errorf("本机 Codex 当前使用 API Key 模式，请通过“API 账号”入口添加")
		}
		return nil, source, fmt.Errorf("本机 Codex 授权中未找到 OAuth Token")
	}
	credential := &LocalCodexCredential{
		IDToken:      strings.TrimSpace(auth.Tokens.IDToken),
		AccessToken:  strings.TrimSpace(auth.Tokens.AccessToken),
		RefreshToken: strings.TrimSpace(auth.Tokens.RefreshToken),
		AccountID:    strings.TrimSpace(auth.Tokens.AccountID),
		LastRefresh:  strings.TrimSpace(auth.LastRefresh),
	}
	if credential.IDToken == "" && credential.AccessToken == "" && credential.RefreshToken == "" {
		return nil, source, fmt.Errorf("本机 Codex 授权中未找到 OAuth Token")
	}
	return credential, source, nil
}

func readLocalCodexAuthFile(codexDir string) ([]byte, string, error) {
	path := filepath.Join(codexDir, "auth.json")
	payload, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, path, fmt.Errorf("未检测到本机 Codex 授权文件: %s", path)
		}
		return nil, path, fmt.Errorf("读取本机 Codex 授权失败: %w", err)
	}
	return payload, path, nil
}

// DetectLocalCodexCredential follows Codex's configured credential store.
// With no explicit setting, auth.json is preferred and the system keyring is
// used as a fallback. The source credential is never modified.
func DetectLocalCodexCredential() (*LocalCodexCredential, string, error) {
	codexDir, err := getCodexDir()
	if err != nil {
		return nil, "", err
	}
	mode := codexCredentialStoreMode(codexDir)
	if mode == "ephemeral" {
		return nil, "", fmt.Errorf("Codex 当前使用 ephemeral 授权，无法从进程外读取")
	}

	readFile := func() (*LocalCodexCredential, string, error) {
		payload, source, err := readLocalCodexAuthFile(codexDir)
		if err != nil {
			return nil, source, err
		}
		return parseLocalCodexCredential(payload, source)
	}
	readKeychain := func() (*LocalCodexCredential, string, error) {
		payload, source, err := codexReadKeychainCredential(codexDir)
		if err != nil {
			return nil, source, err
		}
		return parseLocalCodexCredential(payload, source)
	}

	switch mode {
	case "file":
		return readFile()
	case "keyring":
		return readKeychain()
	case "auto":
		if credential, source, err := readKeychain(); err == nil {
			return credential, source, nil
		}
		return readFile()
	default:
		payload, source, readErr := readLocalCodexAuthFile(codexDir)
		if readErr == nil {
			return parseLocalCodexCredential(payload, source)
		}
		return readKeychain()
	}
}
