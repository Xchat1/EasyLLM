package antigravity

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"easyllm/internal/models"
)

const (
	agyCredentialFileName  = "jetski-standalone-oauth-token"
	agyAppDataDirEnv       = "JETSKI_APP_DATA_DIR"
	agyKeychainService     = "gemini"
	agyKeychainAccount     = "antigravity"
	agyKeyringBase64Prefix = "go-keyring-base64:"
)

var (
	agyUserHomeDir             = os.UserHomeDir
	agyGetenv                  = os.Getenv
	agyFetchUserInfo           = FetchUserInfo
	agyReadKeychainCredential  = readAgyKeychainCredential
	agyWriteKeychainCredential = writeAgyKeychainCredential
)

type agyOAuthToken struct {
	AccessToken  string    `json:"access_token"`
	TokenType    string    `json:"token_type,omitempty"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	Expiry       time.Time `json:"expiry,omitempty"`
}

type agyStoredToken struct {
	Token      agyOAuthToken `json:"token"`
	AuthMethod string        `json:"auth_method"`
	IDToken    string        `json:"id_token,omitempty"`
}

type agyIDTokenClaims struct {
	Email      string `json:"email"`
	Name       string `json:"name"`
	GivenName  string `json:"given_name"`
	FamilyName string `json:"family_name"`
	Picture    string `json:"picture"`
}

func agyCredentialPath(home, appDataDir string) string {
	appDataDir = strings.TrimSpace(appDataDir)
	if appDataDir == "" {
		appDataDir = filepath.Join(home, ".gemini")
	} else if !filepath.IsAbs(appDataDir) {
		appDataDir = filepath.Join(home, appDataDir)
	}
	return filepath.Join(appDataDir, agyCredentialFileName)
}

func parseAgyIDTokenClaims(raw string) (*agyIDTokenClaims, error) {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("id_token 格式无效")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("解码 id_token 失败: %w", err)
	}
	var claims agyIDTokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, fmt.Errorf("解析 id_token 失败: %w", err)
	}
	return &claims, nil
}

func agyFallbackEmail(accessToken, refreshToken string) string {
	seed := strings.TrimSpace(refreshToken)
	if seed == "" {
		seed = strings.TrimSpace(accessToken)
	}
	digest := sha256.Sum256([]byte(seed))
	return fmt.Sprintf("agy-local-%x@local", digest[:6])
}

func readAgyKeychainCredential() ([]byte, error) {
	if runtime.GOOS != "darwin" {
		return nil, fmt.Errorf("当前系统不支持 macOS 钥匙串")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(
		ctx,
		"/usr/bin/security",
		"find-generic-password",
		"-s", agyKeychainService,
		"-a", agyKeychainAccount,
		"-w",
	).Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("读取 agy 钥匙串授权超时")
		}
		return nil, fmt.Errorf("未检测到 agy 钥匙串授权")
	}

	return decodeAgyKeychainValue(strings.TrimSpace(string(output)))
}

func decodeAgyKeychainValue(encoded string) ([]byte, error) {
	if !strings.HasPrefix(encoded, agyKeyringBase64Prefix) {
		return nil, fmt.Errorf("agy 钥匙串授权格式不受支持")
	}
	value := strings.TrimPrefix(encoded, agyKeyringBase64Prefix)
	payload, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		payload, err = base64.RawStdEncoding.DecodeString(value)
	}
	if err != nil {
		return nil, fmt.Errorf("解码 agy 钥匙串授权失败: %w", err)
	}
	return payload, nil
}

func agyKeychainWriteCommand(ctx context.Context, payload []byte) (*exec.Cmd, error) {
	encoded := agyKeyringBase64Prefix + base64.StdEncoding.EncodeToString(payload)
	input := fmt.Sprintf("add-generic-password -U -s %s -a %s -w %s\n", agyKeychainService, agyKeychainAccount, encoded)
	// security's interactive input has a 4096-byte command limit. Keep tokens
	// on stdin so they never appear in process arguments or command errors.
	if len(input) > 4096 {
		return nil, fmt.Errorf("agy 钥匙串授权数据超过系统命令长度限制")
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/security", "-i")
	cmd.Stdin = strings.NewReader(input)
	return cmd, nil
}

func writeAgyKeychainCredential(payload []byte) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd, err := agyKeychainWriteCommand(ctx, payload)
	if err != nil {
		return err
	}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("写入 agy 钥匙串授权超时")
		}
		return fmt.Errorf("写入 agy 钥匙串授权失败: %w", err)
	}
	// Interactive security can exit successfully even if the inner operation
	// fails. Read back the credential before reporting a successful switch.
	stored, err := agyReadKeychainCredential()
	if err != nil {
		return fmt.Errorf("校验 agy 钥匙串授权失败: %w", err)
	}
	if !bytes.Equal(stored, payload) {
		return fmt.Errorf("agy 钥匙串授权与待切换账号不一致")
	}
	return nil
}

func detectAgyAccountFromPayload(payload []byte, source string) (*models.AntigravityAccount, string, string, error) {
	var stored agyStoredToken
	if err := json.Unmarshal(payload, &stored); err != nil {
		return nil, source, "", fmt.Errorf("解析本机 agy 授权失败: %w", err)
	}
	accessToken := strings.TrimSpace(stored.Token.AccessToken)
	refreshToken := strings.TrimSpace(stored.Token.RefreshToken)
	idToken := strings.TrimSpace(stored.IDToken)
	if accessToken == "" && refreshToken == "" {
		return nil, source, "", fmt.Errorf("本机 agy 授权中未找到 OAuth Token")
	}

	email := ""
	displayName := ""
	picture := ""
	var warnings []string
	if idToken != "" {
		claims, parseErr := parseAgyIDTokenClaims(idToken)
		if parseErr != nil {
			warnings = append(warnings, parseErr.Error())
		} else {
			email = strings.TrimSpace(claims.Email)
			displayName = strings.TrimSpace(claims.Name)
			if displayName == "" {
				displayName = strings.TrimSpace(strings.TrimSpace(claims.GivenName) + " " + strings.TrimSpace(claims.FamilyName))
			}
			picture = strings.TrimSpace(claims.Picture)
		}
	}
	if email == "" && accessToken != "" {
		userInfo, infoErr := agyFetchUserInfo(accessToken)
		if infoErr != nil {
			warnings = append(warnings, "无法读取 Google 账号信息: "+infoErr.Error())
		} else if userInfo != nil {
			email = strings.TrimSpace(userInfo.Email)
			displayName = userInfo.DisplayName()
			if userInfo.Picture != nil {
				picture = strings.TrimSpace(*userInfo.Picture)
			}
		}
	}
	if email == "" {
		email = agyFallbackEmail(accessToken, refreshToken)
		warnings = append(warnings, "授权中未包含邮箱，已使用本机授权标识")
	}
	if displayName == "" {
		displayName = "本机 agy 授权"
	}

	now := time.Now()
	expiryTimestamp := int64(0)
	expiresIn := int64(0)
	if !stored.Token.Expiry.IsZero() {
		expiryTimestamp = stored.Token.Expiry.Unix()
		if remaining := int64(stored.Token.Expiry.Sub(now).Seconds()); remaining > 0 {
			expiresIn = remaining
		}
	}
	account := &models.AntigravityAccount{
		Email:           email,
		DisplayName:     &displayName,
		AccessToken:     accessToken,
		RefreshToken:    refreshToken,
		ExpiresIn:       expiresIn,
		ExpiryTimestamp: expiryTimestamp,
		Active:          true,
		Status:          "active",
	}
	if idToken != "" {
		account.IDToken = &idToken
	}
	if picture != "" {
		account.Picture = &picture
	}
	warning := strings.Join(warnings, "；")
	if warning != "" {
		account.StatusMessage = &warning
	}
	return account, source, warning, nil
}

// DetectLocalAgyAccount reads the credential currently used by the local agy
// CLI. agy 1.3.x stores the live credential in the macOS keychain, while older
// versions use a JSON file. Neither source is modified.
func DetectLocalAgyAccount() (*models.AntigravityAccount, string, string, error) {
	if payload, err := agyReadKeychainCredential(); err == nil {
		return detectAgyAccountFromPayload(
			payload,
			fmt.Sprintf("macOS 钥匙串: %s/%s", agyKeychainService, agyKeychainAccount),
		)
	}

	home, err := agyUserHomeDir()
	if err != nil {
		return nil, "", "", fmt.Errorf("定位 agy CLI 用户目录失败: %w", err)
	}
	path := agyCredentialPath(home, agyGetenv(agyAppDataDirEnv))
	payload, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, path, "", fmt.Errorf("未检测到本机 agy 授权（钥匙串或文件）: %s", path)
		}
		return nil, path, "", fmt.Errorf("读取本机 agy 授权失败: %w", err)
	}
	return detectAgyAccountFromPayload(payload, path)
}

func writeAgyCredential(path string, payload []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建 agy CLI 凭据目录失败: %w", err)
	}

	// Keep the credential private and replace it atomically so a concurrently
	// starting CLI process cannot observe a partially written JSON document.
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("创建 agy CLI 临时凭据失败: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	if err := tmp.Chmod(0o600); err != nil {
		return fmt.Errorf("设置 agy CLI 凭据权限失败: %w", err)
	}
	if _, err := tmp.Write(payload); err != nil {
		return fmt.Errorf("写入 agy CLI 临时凭据失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("同步 agy CLI 临时凭据失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭 agy CLI 临时凭据失败: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("替换 agy CLI 凭据失败: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("设置 agy CLI 凭据权限失败: %w", err)
	}
	return nil
}

// SyncAccountToLocalCLI updates both the legacy OAuth file and, on macOS,
// the system-keyring credential used by current agy releases. These stores
// are separate from the desktop application's SQLite state.
func SyncAccountToLocalCLI(account *models.AntigravityAccount) error {
	if account == nil {
		return fmt.Errorf("账号不能为空")
	}
	if strings.TrimSpace(account.AccessToken) == "" {
		return fmt.Errorf("账号缺少 access token")
	}

	expiry := time.Unix(account.ExpiryTimestamp, 0).UTC()
	if account.ExpiryTimestamp <= 0 {
		expiresIn := account.ExpiresIn
		if expiresIn <= 0 {
			expiresIn = 3600
		}
		expiry = time.Now().Add(time.Duration(expiresIn) * time.Second).UTC()
	}

	payload, err := json.Marshal(agyStoredToken{
		Token: agyOAuthToken{
			AccessToken:  strings.TrimSpace(account.AccessToken),
			TokenType:    "Bearer",
			RefreshToken: strings.TrimSpace(account.RefreshToken),
			Expiry:       expiry,
		},
		AuthMethod: "consumer",
	})
	if err != nil {
		return fmt.Errorf("生成 agy CLI 凭据失败: %w", err)
	}

	home, err := agyUserHomeDir()
	if err != nil {
		return fmt.Errorf("定位 agy CLI 用户目录失败: %w", err)
	}
	path := agyCredentialPath(home, agyGetenv(agyAppDataDirEnv))
	if err := writeAgyCredential(path, payload); err != nil {
		return err
	}
	if err := agyWriteKeychainCredential(payload); err != nil {
		return fmt.Errorf("已写入旧版凭据文件，但同步 agy CLI 钥匙串失败: %w", err)
	}
	return nil
}
