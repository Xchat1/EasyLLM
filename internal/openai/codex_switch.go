package openai

import (
	"easyllm/internal/codexconfig"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	codexAPIServiceProviderID      = "easyllm"
	codexAPIServiceProviderName    = "EasyLLM API Service"
	codexAPIServiceDefaultModel    = CodexDefaultModel
	codexAPIServiceDefaultWireAPI  = "responses"
	codexAPIServiceRequiresAuthKey = "requires_openai_auth"
	codexDesktopLocalAccessID      = "codex_local_access"
	codexRelayProviderID           = "relay"
	codexRelayProviderName         = "EasyLLM Relay"
)

type CodexLaunchResult struct {
	RunningBefore bool   `json:"running_before"`
	Restarted     bool   `json:"restarted"`
	Started       bool   `json:"started"`
	Command       string `json:"command"`
}

// SwitchCodexOAuthAccount writes OAuth tokens to ~/.codex/auth.json
// and cleans up API-related fields from ~/.codex/config.toml.
// proxyOrigin 为 HTTP Host 或空字符串，空时使用当前服务配置端口。
func SwitchCodexOAuthAccount(accessToken, refreshToken, idToken string, accountID *string, proxyOrigin string, contextConfig ...codexconfig.ContextConfig) error {
	codexDir, err := getCodexDir()
	if err != nil {
		return err
	}
	ctxConfig := resolveCodexContextConfig(contextConfig...)

	authFile := filepath.Join(codexDir, "auth.json")
	configFile := filepath.Join(codexDir, "config.toml")

	// Build auth.json in the format that Codex CLI v0.111+ expects.
	// NOTE: last_refresh belongs at the TOP LEVEL of auth.json, not inside tokens.
	// Putting it inside tokens causes "Token data is not available." errors.
	authData := map[string]interface{}{
		"OPENAI_API_KEY": nil,
		"tokens": map[string]interface{}{
			"id_token":      idToken,
			"access_token":  accessToken,
			"refresh_token": refreshToken,
			"account_id":    accountID,
		},
		"last_refresh": time.Now().UTC().Format(time.RFC3339),
	}

	authJSON, err := json.MarshalIndent(authData, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal auth.json: %w", err)
	}

	if err := writeCodexFileAtomic(authFile, authJSON, 0600); err != nil {
		return fmt.Errorf("failed to write auth.json: %w", err)
	}

	// Remove API-related fields from config.toml (keep project trust entries intact),
	// then inject chatgpt_base_url so the CLI routes through the local proxy for logging.
	if _, err := os.Stat(configFile); err == nil {
		if err := cleanConfigTOMLAPIFields(configFile); err != nil {
			return fmt.Errorf("failed to clean config.toml: %w", err)
		}
	}
	if err := injectChatGPTBaseURL(configFile, LocalProxyOrigin(proxyOrigin)); err != nil {
		return fmt.Errorf("failed to inject chatgpt_base_url: %w", err)
	}
	if err := applyCodexContextConfigToFile(configFile, ctxConfig); err != nil {
		return fmt.Errorf("failed to inject Codex context config: %w", err)
	}

	return nil
}

// SwitchCodexAPIAccount writes API key config to ~/.codex/auth.json and config.toml.
// proxyOrigin 来自 HTTP Host，与 Web 展示的本地服务地址一致。
func SwitchCodexAPIAccount(modelProvider, model, baseURL, apiKey string, wireAPI, reasoningEffort *string, proxyOrigin string, contextConfig ...codexconfig.ContextConfig) error {
	codexDir, err := getCodexDir()
	if err != nil {
		return err
	}
	ctxConfig := resolveCodexContextConfig(contextConfig...)

	modelProvider, model, baseURL, wireAPI, reasoningEffort = normalizeCodexAPIAccountConfig(modelProvider, model, baseURL, wireAPI, reasoningEffort)

	authFile := filepath.Join(codexDir, "auth.json")
	configFile := filepath.Join(codexDir, "config.toml")

	// 1. Update auth.json: set OPENAI_API_KEY and remove tokens
	authData := map[string]interface{}{}

	// Read existing auth.json if exists
	if data, err := os.ReadFile(authFile); err == nil && len(data) > 0 {
		// 损坏的旧文件必须报错而不是吞掉：否则后续重写会静默丢弃旧 OAuth tokens。
		if err := json.Unmarshal(data, &authData); err != nil {
			return fmt.Errorf("failed to parse existing auth.json: %w", err)
		}
	}

	authData["OPENAI_API_KEY"] = apiKey
	delete(authData, "tokens")

	authJSON, err := json.MarshalIndent(authData, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal auth.json: %w", err)
	}
	if err := writeCodexFileAtomic(authFile, authJSON, 0600); err != nil {
		return fmt.Errorf("failed to write auth.json: %w", err)
	}

	// 2. Update config.toml
	wireAPIVal := "responses"
	if wireAPI != nil && *wireAPI != "" {
		wireAPIVal = *wireAPI
	}

	topLines := []string{
		fmt.Sprintf("model_provider = %s", tomlString(modelProvider)),
		fmt.Sprintf("model = %s", tomlString(model)),
	}
	topLines = appendCodexContextConfigLines(topLines, ctxConfig)

	if reasoningEffort != nil && *reasoningEffort != "" {
		topLines = append(topLines, fmt.Sprintf("model_reasoning_effort = %s", tomlString(*reasoningEffort)))
	}

	// model_providers table
	providerLines := []string{
		fmt.Sprintf("[model_providers.%s]", formatTOMLKey(modelProvider)),
		fmt.Sprintf("name = %s", tomlString(modelProvider)),
		fmt.Sprintf("base_url = %s", tomlString(baseURL)),
		fmt.Sprintf("wire_api = %s", tomlString(wireAPIVal)),
		fmt.Sprintf("%s = true", codexAPIServiceRequiresAuthKey),
	}
	if isLocalCodexProxyBaseURL(baseURL) {
		providerLines = append(providerLines, `supports_websockets = false`)
	}

	existingConfig := ""
	if data, err := os.ReadFile(configFile); err == nil {
		existingConfig = stripCodexAPIServiceManagedConfig(string(data), modelProvider)
		existingConfig = stripCodexAPIServiceManagedConfig(existingConfig, codexDesktopLocalAccessID)
	}
	configContent := mergeCodexConfigTOML(topLines, providerLines, existingConfig)

	if err := writeCodexFileAtomic(configFile, []byte(configContent), 0644); err != nil {
		return fmt.Errorf("failed to write config.toml: %w", err)
	}

	return nil
}

func normalizeCodexAPIAccountConfig(modelProvider, model, baseURL string, wireAPI, reasoningEffort *string) (string, string, string, *string, *string) {
	return strings.TrimSpace(modelProvider), strings.TrimSpace(model), strings.TrimRight(strings.TrimSpace(baseURL), "/"), wireAPI, reasoningEffort
}

func isLocalCodexProxyBaseURL(baseURL string) bool {
	value := strings.ToLower(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	return strings.HasPrefix(value, "http://localhost:") || strings.HasPrefix(value, "http://127.0.0.1:")
}

// SwitchCodexAPIService writes the local EasyLLM API service into Codex CLI.
// Codex sees a custom OpenAI-compatible provider, while requests are handled
// by EasyLLM's local proxy pool.
func SwitchCodexAPIService(baseURL, apiKey string, contextConfig ...codexconfig.ContextConfig) error {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	apiKey = strings.TrimSpace(apiKey)
	if baseURL == "" {
		return fmt.Errorf("baseURL is required")
	}
	if apiKey == "" {
		return fmt.Errorf("apiKey is required")
	}

	codexDir, err := getCodexDir()
	if err != nil {
		return err
	}

	authFile := filepath.Join(codexDir, "auth.json")
	configFile := filepath.Join(codexDir, "config.toml")

	authData := map[string]interface{}{}
	if data, err := os.ReadFile(authFile); err == nil && len(data) > 0 {
		// 损坏的旧文件必须报错而不是吞掉：否则后续重写会静默丢弃旧 OAuth tokens。
		if err := json.Unmarshal(data, &authData); err != nil {
			return fmt.Errorf("failed to parse existing auth.json: %w", err)
		}
	}
	authData["OPENAI_API_KEY"] = apiKey
	delete(authData, "tokens")

	authJSON, err := json.MarshalIndent(authData, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal auth.json: %w", err)
	}
	if err := writeCodexFileAtomic(authFile, authJSON, 0600); err != nil {
		return fmt.Errorf("failed to write auth.json: %w", err)
	}

	configContent := buildCodexAPIServiceConfig(configFile, baseURL, resolveCodexContextConfig(contextConfig...))
	if err := writeCodexFileAtomic(configFile, []byte(configContent), 0644); err != nil {
		return fmt.Errorf("failed to write config.toml: %w", err)
	}
	return nil
}

// RestartCodexApp starts Codex after config injection. On macOS it restarts
// Codex.app so a running UI picks up the newly written ~/.codex config.
func RestartCodexApp() (*CodexLaunchResult, error) {
	if runtime.GOOS == "darwin" {
		return restartCodexDarwin()
	}

	path, err := exec.LookPath("codex")
	if err != nil {
		return nil, fmt.Errorf("Codex executable not found: %w", err)
	}
	cmd := exec.Command(path)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start Codex: %w", err)
	}
	go func() {
		_ = cmd.Wait()
	}()
	return &CodexLaunchResult{Started: true, Command: path}, nil
}

func restartCodexDarwin() (*CodexLaunchResult, error) {
	result := &CodexLaunchResult{Command: "open -a Codex"}
	running := codexDarwinIsRunning()
	result.RunningBefore = running
	result.Restarted = running

	if running {
		_ = exec.Command("/usr/bin/osascript", "-e", `tell application "Codex" to quit`).Run()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) && codexDarwinIsRunning() {
			time.Sleep(250 * time.Millisecond)
		}
		if codexDarwinIsRunning() {
			_ = exec.Command("/usr/bin/pkill", "-x", "Codex").Run()
			time.Sleep(500 * time.Millisecond)
		}
	}

	if err := exec.Command("/usr/bin/open", "-a", "Codex").Run(); err != nil {
		return nil, fmt.Errorf("failed to start Codex.app: %w", err)
	}
	result.Started = true
	return result, nil
}

func codexDarwinIsRunning() bool {
	out, err := exec.Command("/usr/bin/osascript", "-e", `application "Codex" is running`).Output()
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(string(out)), "true")
}

// RemoveCodexAPIService removes the EasyLLM managed provider from Codex CLI config.
func RemoveCodexAPIService(apiKey string) error {
	codexDir, err := getCodexDir()
	if err != nil {
		return err
	}

	authFile := filepath.Join(codexDir, "auth.json")
	configFile := filepath.Join(codexDir, "config.toml")

	authData := map[string]interface{}{}
	if data, err := os.ReadFile(authFile); err == nil && len(data) > 0 {
		// 损坏的旧文件必须报错而不是吞掉：否则后续重写会静默丢弃旧 OAuth tokens。
		if err := json.Unmarshal(data, &authData); err != nil {
			return fmt.Errorf("failed to parse existing auth.json: %w", err)
		}
		currentKey, _ := authData["OPENAI_API_KEY"].(string)
		if currentKey == "" || currentKey == strings.TrimSpace(apiKey) || strings.HasPrefix(currentKey, "easyllm_codex_") {
			delete(authData, "OPENAI_API_KEY")
			authJSON, err := json.MarshalIndent(authData, "", "  ")
			if err != nil {
				return fmt.Errorf("failed to marshal auth.json: %w", err)
			}
			if err := writeCodexFileAtomic(authFile, authJSON, 0600); err != nil {
				return fmt.Errorf("failed to write auth.json: %w", err)
			}
		}
	}

	if data, err := os.ReadFile(configFile); err == nil {
		configContent := stripCodexAPIServiceManagedConfig(string(data), codexAPIServiceProviderID)
		if err := writeCodexFileAtomic(configFile, []byte(strings.TrimLeft(configContent, "\n")), 0644); err != nil {
			return fmt.Errorf("failed to write config.toml: %w", err)
		}
	}
	return nil
}

// GetCodexAuthInfo reads ~/.codex/auth.json and returns it
func GetCodexAuthInfo() (map[string]interface{}, error) {
	codexDir, err := getCodexDir()
	if err != nil {
		return nil, err
	}

	authFile := filepath.Join(codexDir, "auth.json")
	data, err := os.ReadFile(authFile)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]interface{}{}, nil
		}
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// CodexRelayState describes whether Codex is configured for EasyLLM relay.
type CodexRelayState struct {
	Injected      bool   `json:"codex_injected"`
	ModelProvider string `json:"model_provider"`
	Model         string `json:"model"`
	BaseURL       string `json:"base_url"`
}

// GetCodexRelayState reads ~/.codex/config.toml and reports relay injection status.
func GetCodexRelayState() CodexRelayState {
	state := CodexRelayState{}
	codexDir, err := getCodexDir()
	if err != nil {
		return state
	}
	data, err := os.ReadFile(filepath.Join(codexDir, "config.toml"))
	if err != nil {
		return state
	}

	inRelaySection := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section := strings.Trim(trimmed, "[]")
			inRelaySection = section == "model_providers."+codexRelayProviderID
			continue
		}
		if key, val, ok := parseTomlAssignment(trimmed); ok {
			switch key {
			case "model_provider":
				state.ModelProvider = val
			case "model":
				if !inRelaySection {
					state.Model = val
				}
			case "base_url":
				if inRelaySection {
					state.BaseURL = val
				}
			}
		}
	}

	state.Injected = state.ModelProvider == codexRelayProviderID
	return state
}

func parseTomlAssignment(line string) (key, value string, ok bool) {
	idx := strings.Index(line, "=")
	if idx < 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:idx])
	value = strings.Trim(strings.TrimSpace(line[idx+1:]), `"`)
	return key, value, true
}

// SwitchCodexRelayProvider injects Codex CLI config to route through EasyLLM relay.
// Upstream credentials live on EasyLLM; Codex talks to the local relay without auth.
func SwitchCodexRelayProvider(relayBaseURL, model, proxyOrigin string, contextConfig ...codexconfig.ContextConfig) error {
	relayBaseURL = strings.TrimRight(strings.TrimSpace(relayBaseURL), "/")
	if relayBaseURL == "" {
		relayBaseURL = LocalRelayServiceURL(proxyOrigin)
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = codexAPIServiceDefaultModel
	}

	codexDir, err := getCodexDir()
	if err != nil {
		return err
	}

	authFile := filepath.Join(codexDir, "auth.json")
	authData := map[string]interface{}{}
	if data, err := os.ReadFile(authFile); err == nil && len(data) > 0 {
		// 损坏的旧文件必须报错而不是吞掉：否则后续重写会静默丢弃旧 OAuth tokens。
		if err := json.Unmarshal(data, &authData); err != nil {
			return fmt.Errorf("failed to parse existing auth.json: %w", err)
		}
	}
	delete(authData, "OPENAI_API_KEY")
	authJSON, err := json.MarshalIndent(authData, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal auth.json: %w", err)
	}
	if err := writeCodexFileAtomic(authFile, authJSON, 0600); err != nil {
		return fmt.Errorf("failed to write auth.json: %w", err)
	}

	configFile := filepath.Join(codexDir, "config.toml")
	data, _ := os.ReadFile(configFile)
	existing := stripCodexAPIServiceManagedConfig(string(data), codexRelayProviderID)
	topLines := []string{
		fmt.Sprintf("model_provider = %s", tomlString(codexRelayProviderID)),
		fmt.Sprintf("model = %s", tomlString(model)),
	}
	topLines = appendCodexContextConfigLines(topLines, resolveCodexContextConfig(contextConfig...))
	providerLines := []string{
		fmt.Sprintf("[model_providers.%s]", codexRelayProviderID),
		fmt.Sprintf("name = %s", tomlString(codexRelayProviderName)),
		fmt.Sprintf("base_url = %s", tomlString(relayBaseURL)),
		fmt.Sprintf("wire_api = %s", tomlString(codexAPIServiceDefaultWireAPI)),
		"requires_openai_auth = false",
		"supports_websockets = false",
	}
	configContent := mergeCodexConfigTOML(topLines, providerLines, existing)
	if err := writeCodexFileAtomic(configFile, []byte(configContent), 0644); err != nil {
		return fmt.Errorf("failed to write config.toml: %w", err)
	}
	return nil
}

// writeCodexFileAtomic 原子写入 Codex 配置文件：先写入同目录临时文件并 fsync 落盘，
// 再 rename 原子替换。避免进程在 os.WriteFile 截断写入中途崩溃时留下半截文件，
// 导致 auth.json / config.toml 损坏、凭证丢失。
func writeCodexFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	if err := tmp.Chmod(perm); err != nil {
		return fmt.Errorf("failed to chmod temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("failed to sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("failed to replace config file: %w", err)
	}
	if err := os.Chmod(path, perm); err != nil {
		return fmt.Errorf("failed to chmod config file: %w", err)
	}
	return nil
}

func getCodexDir() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("CODEX_HOME")); configured != "" {
		codexDir, err := filepath.Abs(configured)
		if err != nil {
			return "", fmt.Errorf("failed to resolve CODEX_HOME: %w", err)
		}
		if err := os.MkdirAll(codexDir, 0755); err != nil {
			return "", fmt.Errorf("failed to create CODEX_HOME directory: %w", err)
		}
		return codexDir, nil
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}
	codexDir := filepath.Join(homeDir, ".codex")
	if err := os.MkdirAll(codexDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create .codex directory: %w", err)
	}
	return codexDir, nil
}

func buildCodexAPIServiceConfig(configFile, baseURL string, contextConfig codexconfig.ContextConfig) string {
	data, _ := os.ReadFile(configFile)
	existing := stripCodexAPIServiceManagedConfig(string(data), codexAPIServiceProviderID)
	topLines := []string{
		fmt.Sprintf("model_provider = %s", tomlString(codexAPIServiceProviderID)),
		fmt.Sprintf("model = %s", tomlString(codexAPIServiceDefaultModel)),
	}
	topLines = appendCodexContextConfigLines(topLines, contextConfig)
	providerLines := []string{
		fmt.Sprintf("[model_providers.%s]", codexAPIServiceProviderID),
		fmt.Sprintf("name = %s", tomlString(codexAPIServiceProviderName)),
		fmt.Sprintf("base_url = %s", tomlString(baseURL)),
		fmt.Sprintf("wire_api = %s", tomlString(codexAPIServiceDefaultWireAPI)),
		fmt.Sprintf("%s = true", codexAPIServiceRequiresAuthKey),
	}
	return mergeCodexConfigTOML(topLines, providerLines, existing)
}

func mergeCodexConfigTOML(topLines, providerLines []string, existing string) string {
	var existingTop []string
	var existingSections []string
	inSection := false
	for _, line := range strings.Split(existing, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inSection = true
		}
		if inSection {
			existingSections = append(existingSections, line)
		} else {
			existingTop = append(existingTop, line)
		}
	}

	topBlock := append([]string{}, topLines...)
	if extraTop := strings.TrimSpace(strings.Join(existingTop, "\n")); extraTop != "" {
		topBlock = append(topBlock, strings.Trim(strings.Join(existingTop, "\n"), "\n"))
	}

	var parts []string
	parts = append(parts, strings.Join(topBlock, "\n"))
	if len(providerLines) > 0 {
		parts = append(parts, strings.Join(providerLines, "\n"))
	}
	if extraSections := strings.TrimSpace(strings.Join(existingSections, "\n")); extraSections != "" {
		parts = append(parts, strings.Trim(strings.Join(existingSections, "\n"), "\n"))
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func formatTOMLKey(key string) string {
	if key == "" {
		return `""`
	}
	for _, r := range key {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return tomlString(key)
		}
	}
	return key
}

func stripCodexAPIServiceManagedConfig(content, providerID string) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}
	lines := strings.Split(content, "\n")
	filtered := make([]string, 0, len(lines))
	inSection := false
	skipProviderSection := false
	targetSection := "model_providers." + providerID
	quotedTargetSection := "model_providers." + formatTOMLKey(providerID)
	topLevelKeys := map[string]bool{
		"model_provider":                 true,
		"model":                          true,
		"model_reasoning_effort":         true,
		"model_context_window":           true,
		"model_auto_compact_token_limit": true,
		"openai_base_url":                true,
		"chatgpt_base_url":               true,
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			sectionName := strings.Trim(trimmed, "[]")
			inSection = true
			skipProviderSection = sectionName == targetSection || sectionName == quotedTargetSection
			if skipProviderSection {
				continue
			}
		}
		if skipProviderSection {
			continue
		}
		if !inSection {
			key := topLevelKey(trimmed)
			if topLevelKeys[key] {
				continue
			}
		}
		filtered = append(filtered, line)
	}

	return strings.TrimRight(strings.Join(filtered, "\n"), "\n") + "\n"
}

func topLevelKey(line string) string {
	if line == "" || strings.HasPrefix(line, "#") {
		return ""
	}
	idx := strings.Index(line, "=")
	if idx < 0 {
		return ""
	}
	return strings.TrimSpace(line[:idx])
}

func tomlString(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(encoded)
}

func resolveCodexContextConfig(configs ...codexconfig.ContextConfig) codexconfig.ContextConfig {
	if len(configs) == 0 {
		return codexconfig.Default()
	}
	return codexconfig.Normalize(configs[0])
}

func appendCodexContextConfigLines(lines []string, config codexconfig.ContextConfig) []string {
	config = codexconfig.Normalize(config)
	if !config.Enabled() {
		return lines
	}
	return append(lines,
		fmt.Sprintf("%s = %d", codexconfig.ModelContextWindowKey, config.ModelContextWindow),
		fmt.Sprintf("%s = %d", codexconfig.ModelAutoCompactTokenLimitKey, config.ModelAutoCompactTokenLimit),
	)
}

func applyCodexContextConfigToFile(configFile string, config codexconfig.ContextConfig) error {
	data, err := os.ReadFile(configFile)
	if err != nil {
		if os.IsNotExist(err) {
			lines := appendCodexContextConfigLines(nil, config)
			if len(lines) == 0 {
				return nil
			}
			return writeCodexFileAtomic(configFile, []byte(strings.Join(lines, "\n")+"\n"), 0644)
		}
		return err
	}
	return writeCodexFileAtomic(configFile, []byte(applyCodexContextConfig(string(data), config)), 0644)
}

func applyCodexContextConfig(content string, config codexconfig.ContextConfig) string {
	lines := stripCodexContextConfigLines(strings.Split(content, "\n"))
	contextLines := appendCodexContextConfigLines(nil, config)
	if len(contextLines) == 0 {
		return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
	}

	insertAt := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			break
		}
		if key := topLevelKey(trimmed); key == "model" || key == "chatgpt_base_url" {
			insertAt = i + 1
		}
	}

	next := make([]string, 0, len(lines)+len(contextLines))
	next = append(next, lines[:insertAt]...)
	next = append(next, contextLines...)
	next = append(next, lines[insertAt:]...)
	return strings.TrimRight(strings.Join(next, "\n"), "\n") + "\n"
}

func stripCodexContextConfigLines(lines []string) []string {
	filtered := make([]string, 0, len(lines))
	inSection := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inSection = true
		}
		if !inSection {
			key := topLevelKey(trimmed)
			if key == codexconfig.ModelContextWindowKey || key == codexconfig.ModelAutoCompactTokenLimitKey {
				continue
			}
		}
		filtered = append(filtered, line)
	}
	return filtered
}

// injectChatGPTBaseURL ensures chatgpt_base_url is set in config.toml so the
// Codex client routes requests through the local proxy (enabling request logging).
func injectChatGPTBaseURL(configFile, baseURL string) error {
	data, err := os.ReadFile(configFile)
	if err != nil {
		if os.IsNotExist(err) {
			line := fmt.Sprintf("chatgpt_base_url = %s", tomlString(baseURL))
			return writeCodexFileAtomic(configFile, []byte(line+"\n"), 0644)
		}
		return err
	}
	content := string(data)

	key := "chatgpt_base_url"
	line := fmt.Sprintf("%s = %s", key, tomlString(baseURL))

	// Already present?
	for _, l := range strings.Split(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), key+" ") || strings.HasPrefix(strings.TrimSpace(l), key+"=") {
			return nil
		}
	}

	// Prepend before any [section]
	if content == "" {
		content = line + "\n"
	} else {
		content = line + "\n" + content
	}
	return writeCodexFileAtomic(configFile, []byte(content), 0644)
}

// cleanConfigTOMLAPIFields removes API-related keys from config.toml
func cleanConfigTOMLAPIFields(configFile string) error {
	data, err := os.ReadFile(configFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	lines := strings.Split(string(data), "\n")
	apiKeys := map[string]bool{
		"model_provider":                 true,
		"model":                          true,
		"model_reasoning_effort":         true,
		"model_context_window":           true,
		"model_auto_compact_token_limit": true,
		"model_providers":                true,
		"chatgpt_base_url":               true,
	}

	var filtered []string
	inSection := false
	skipSection := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inSection = true
			if strings.HasPrefix(trimmed, "[model_providers") {
				skipSection = true
				continue
			}
			skipSection = false
		}

		if skipSection {
			continue
		}

		// Skip API-related top-level keys only when outside any [section]
		if !inSection {
			if key := topLevelKey(trimmed); apiKeys[key] {
				continue
			}
		}
		filtered = append(filtered, line)
	}

	return writeCodexFileAtomic(configFile, []byte(strings.Join(filtered, "\n")), 0644)
}
