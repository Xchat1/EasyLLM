package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"easyllm/internal/kiro"
	"easyllm/internal/models"
	"easyllm/internal/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type KiroHandler struct {
	storage *storage.KiroStorage
}

func NewKiroHandler(s *storage.KiroStorage) *KiroHandler {
	return &KiroHandler{storage: s}
}

func (h *KiroHandler) RegisterRoutes(rg *gin.RouterGroup) {
	kr := rg.Group("/kiro")
	{
		kr.GET("/accounts", h.ListAccounts)
		kr.POST("/accounts", h.CreateAccount)
		kr.GET("/accounts/:id", h.GetAccount)
		kr.PUT("/accounts/:id", h.UpdateAccount)
		kr.DELETE("/accounts/:id", h.DeleteAccount)
		kr.DELETE("/accounts", h.DeleteManyAccounts)
		kr.POST("/accounts/:id/activate", h.ActivateAccount)
		kr.POST("/accounts/:id/refresh", h.RefreshAccount)
		kr.POST("/accounts/refresh-all", h.RefreshAllAccounts)
		kr.POST("/accounts/:id/wakeup", h.WakeupAccount)

		kr.POST("/detect-local", h.DetectLocalAccount)
		kr.POST("/accounts/import", h.ImportAccounts)
		kr.GET("/accounts/export", h.ExportAccounts)
	}
}

func (h *KiroHandler) ListAccounts(c *gin.Context) {
	accounts, err := h.storage.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIError{
			Error: "获取 Kiro 账号列表失败: " + err.Error(),
			Code:  "STORAGE_ERROR",
		})
		return
	}
	c.JSON(http.StatusOK, accounts)
}

func (h *KiroHandler) GetAccount(c *gin.Context) {
	id := c.Param("id")
	account, err := h.storage.Get(id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, models.APIError{Error: "账号不存在", Code: "NOT_FOUND"})
			return
		}
		c.JSON(http.StatusInternalServerError, models.APIError{Error: err.Error(), Code: "STORAGE_ERROR"})
		return
	}
	c.JSON(http.StatusOK, account)
}

type CreateKiroAccountInput struct {
	Email        string  `json:"email"`
	DisplayName  *string `json:"display_name,omitempty"`
	AuthMethod   string  `json:"auth_method,omitempty"`
	Provider     string  `json:"provider,omitempty"`
	Region       string  `json:"region,omitempty"`
	AccessToken  string  `json:"access_token,omitempty"`
	RefreshToken string  `json:"refresh_token,omitempty"`
	ProfileArn   string  `json:"profile_arn,omitempty"`
	ClientID     string  `json:"client_id,omitempty"`
	ClientSecret string  `json:"client_secret,omitempty"`
	ClientIDHash string  `json:"client_id_hash,omitempty"`
	StartURL     string  `json:"start_url,omitempty"`
	TagName      *string `json:"tag_name,omitempty"`
	TagColor     *string `json:"tag_color,omitempty"`
	Notes        *string `json:"notes,omitempty"`
}

func (h *KiroHandler) CreateAccount(c *gin.Context) {
	var in CreateKiroAccountInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, models.APIError{
			Error: "参数校验失败: " + err.Error(),
			Code:  "INVALID_INPUT",
		})
		return
	}

	accessToken := strings.TrimSpace(in.AccessToken)
	refreshToken := strings.TrimSpace(in.RefreshToken)
	if accessToken == "" && refreshToken == "" {
		c.JSON(http.StatusBadRequest, models.APIError{
			Error: "请至少填写 access_token 或 refresh_token",
			Code:  "INVALID_INPUT",
		})
		return
	}

	email := strings.TrimSpace(in.Email)
	if email == "" {
		email = fmt.Sprintf("kiro-%s@kiro.local", uuid.New().String()[:6])
	}

	account := &models.KiroAccount{
		ID:                uuid.New().String(),
		Email:             email,
		DisplayName:       in.DisplayName,
		AuthMethod:        kiro.NormalizeAuthMethod(in.AuthMethod, in.Provider, in.ClientID, in.ClientSecret),
		Provider:          strings.TrimSpace(in.Provider),
		Region:            kiro.NormalizeRegion(in.Region),
		AccessToken:       accessToken,
		RefreshToken:      refreshToken,
		ProfileArn:        strings.TrimSpace(in.ProfileArn),
		ClientID:          strings.TrimSpace(in.ClientID),
		ClientSecret:      strings.TrimSpace(in.ClientSecret),
		ClientIDHash:      strings.TrimSpace(in.ClientIDHash),
		StartURL:          strings.TrimSpace(in.StartURL),
		SubscriptionTitle: "KIRO FREE",
		Status:            "active",
		TagName:           in.TagName,
		TagColor:          in.TagColor,
		Notes:             in.Notes,
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}

	// Best-effort quota fetch on creation.
	_ = kiro.FetchAccountQuota(account)

	if err := h.storage.Save(account); err != nil {
		c.JSON(http.StatusInternalServerError, models.APIError{
			Error: "保存 Kiro 账号失败: " + err.Error(),
			Code:  "STORAGE_ERROR",
		})
		return
	}

	c.JSON(http.StatusCreated, account)
}

type UpdateKiroAccountInput struct {
	Email        *string `json:"email"`
	DisplayName  *string `json:"display_name"`
	AuthMethod   *string `json:"auth_method"`
	Provider     *string `json:"provider"`
	Region       *string `json:"region"`
	AccessToken  *string `json:"access_token"`
	RefreshToken *string `json:"refresh_token"`
	ProfileArn   *string `json:"profile_arn"`
	ClientID     *string `json:"client_id"`
	ClientSecret *string `json:"client_secret"`
	ClientIDHash *string `json:"client_id_hash"`
	StartURL     *string `json:"start_url"`
	TagName      *string `json:"tag_name"`
	TagColor     *string `json:"tag_color"`
	Notes        *string `json:"notes"`
	Status       *string `json:"status"`
}

func (h *KiroHandler) UpdateAccount(c *gin.Context) {
	id := c.Param("id")
	account, err := h.storage.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, models.APIError{Error: "账号未找到", Code: "NOT_FOUND"})
		return
	}

	var in UpdateKiroAccountInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, models.APIError{Error: err.Error(), Code: "INVALID_INPUT"})
		return
	}

	if in.Email != nil && strings.TrimSpace(*in.Email) != "" {
		account.Email = strings.TrimSpace(*in.Email)
	}
	if in.DisplayName != nil {
		account.DisplayName = in.DisplayName
	}
	if in.Provider != nil {
		account.Provider = strings.TrimSpace(*in.Provider)
	}
	if in.Region != nil && strings.TrimSpace(*in.Region) != "" {
		account.Region = kiro.NormalizeRegion(*in.Region)
	}
	if in.AccessToken != nil && strings.TrimSpace(*in.AccessToken) != "" {
		account.AccessToken = strings.TrimSpace(*in.AccessToken)
	}
	if in.RefreshToken != nil {
		account.RefreshToken = strings.TrimSpace(*in.RefreshToken)
	}
	if in.ProfileArn != nil {
		account.ProfileArn = strings.TrimSpace(*in.ProfileArn)
	}
	if in.ClientID != nil {
		account.ClientID = strings.TrimSpace(*in.ClientID)
	}
	if in.ClientSecret != nil {
		account.ClientSecret = strings.TrimSpace(*in.ClientSecret)
	}
	if in.ClientIDHash != nil {
		account.ClientIDHash = strings.TrimSpace(*in.ClientIDHash)
	}
	if in.StartURL != nil {
		account.StartURL = strings.TrimSpace(*in.StartURL)
	}
	if in.AuthMethod != nil && strings.TrimSpace(*in.AuthMethod) != "" {
		account.AuthMethod = kiro.NormalizeAuthMethod(*in.AuthMethod, account.Provider, account.ClientID, account.ClientSecret)
	}
	if in.TagName != nil {
		account.TagName = in.TagName
	}
	if in.TagColor != nil {
		account.TagColor = in.TagColor
	}
	if in.Notes != nil {
		account.Notes = in.Notes
	}
	if in.Status != nil && strings.TrimSpace(*in.Status) != "" {
		account.Status = strings.TrimSpace(*in.Status)
	}

	if err := h.storage.Save(account); err != nil {
		c.JSON(http.StatusInternalServerError, models.APIError{Error: err.Error(), Code: "STORAGE_ERROR"})
		return
	}

	c.JSON(http.StatusOK, account)
}

func (h *KiroHandler) DeleteAccount(c *gin.Context) {
	id := c.Param("id")
	if err := h.storage.Delete(id); err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, models.APIError{Error: "账号不存在", Code: "NOT_FOUND"})
			return
		}
		c.JSON(http.StatusInternalServerError, models.APIError{Error: err.Error(), Code: "STORAGE_ERROR"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "账号已删除"})
}

func (h *KiroHandler) DeleteManyAccounts(c *gin.Context) {
	var body struct {
		IDs []string `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, models.APIError{Error: err.Error(), Code: "INVALID_INPUT"})
		return
	}
	if len(body.IDs) == 0 {
		c.JSON(http.StatusOK, gin.H{"success": true, "deleted": 0})
		return
	}
	if err := h.storage.DeleteMany(body.IDs); err != nil {
		c.JSON(http.StatusInternalServerError, models.APIError{Error: err.Error(), Code: "STORAGE_ERROR"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "deleted": len(body.IDs)})
}

func (h *KiroHandler) ActivateAccount(c *gin.Context) {
	id := c.Param("id")
	account, err := h.storage.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, models.APIError{Error: "账号不存在", Code: "NOT_FOUND"})
		return
	}

	if err := h.storage.SetActive(id); err != nil {
		c.JSON(http.StatusInternalServerError, models.APIError{Error: "设置生效账号失败: " + err.Error(), Code: "STORAGE_ERROR"})
		return
	}

	syncedLocal := false
	if err := kiro.SyncToLocalKiro(account); err == nil {
		syncedLocal = true
	}

	c.JSON(http.StatusOK, gin.H{
		"success":      true,
		"message":      "账号已设为当前激活",
		"synced_local": syncedLocal,
	})
}

func (h *KiroHandler) RefreshAccount(c *gin.Context) {
	id := c.Param("id")
	account, err := h.storage.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, models.APIError{Error: "账号未找到", Code: "NOT_FOUND"})
		return
	}

	if err := kiro.FetchAccountQuota(account); err != nil {
		_ = h.storage.Save(account)
		c.JSON(http.StatusBadRequest, models.APIError{
			Error: "刷新 Kiro 配额失败: " + err.Error(),
			Code:  "REFRESH_FAILED",
		})
		return
	}

	if err := h.storage.Save(account); err != nil {
		c.JSON(http.StatusInternalServerError, models.APIError{Error: err.Error(), Code: "STORAGE_ERROR"})
		return
	}

	c.JSON(http.StatusOK, account)
}

func (h *KiroHandler) RefreshAllAccounts(c *gin.Context) {
	accounts, err := h.storage.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIError{Error: err.Error(), Code: "STORAGE_ERROR"})
		return
	}

	settings := readQuotaFetchSettings()
	concurrency := settings.Concurrency
	if concurrency <= 0 {
		concurrency = defaultQuotaFetchConcurrency
	}
	sem := make(chan struct{}, concurrency)

	var wg sync.WaitGroup
	var mu sync.Mutex
	updated := 0
	failed := 0

	for i := range accounts {
		wg.Add(1)
		go func(acc *models.KiroAccount) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			if err := kiro.FetchAccountQuota(acc); err != nil {
				mu.Lock()
				failed++
				mu.Unlock()
			} else {
				mu.Lock()
				updated++
				mu.Unlock()
			}
			_ = h.storage.Save(acc)
		}(&accounts[i])
	}
	wg.Wait()

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"total":   len(accounts),
		"updated": updated,
		"failed":  failed,
	})
}

func (h *KiroHandler) DetectLocalAccount(c *gin.Context) {
	detected, err := kiro.DetectLocalKiroAccount()
	if err != nil {
		c.JSON(http.StatusBadRequest, models.APIError{
			Error: err.Error(),
			Code:  "DETECT_FAILED",
		})
		return
	}

	existing, _ := h.storage.GetByEmail(detected.Email)
	if existing != nil {
		existing.UserID = detected.UserID
		existing.AuthMethod = detected.AuthMethod
		existing.Provider = detected.Provider
		existing.Region = detected.Region
		existing.AccessToken = detected.AccessToken
		if detected.RefreshToken != "" {
			existing.RefreshToken = detected.RefreshToken
		}
		existing.ExpiresAt = detected.ExpiresAt
		existing.ProfileArn = detected.ProfileArn
		if detected.ClientID != "" {
			existing.ClientID = detected.ClientID
		}
		if detected.ClientSecret != "" {
			existing.ClientSecret = detected.ClientSecret
		}
		if detected.ClientIDHash != "" {
			existing.ClientIDHash = detected.ClientIDHash
		}
		if detected.StartURL != "" {
			existing.StartURL = detected.StartURL
		}
		existing.SubscriptionTitle = detected.SubscriptionTitle
		existing.SubscriptionType = detected.SubscriptionType
		existing.CreditUsed = detected.CreditUsed
		existing.CreditLimit = detected.CreditLimit
		existing.CreditRemaining = detected.CreditRemaining
		existing.CreditPercentage = detected.CreditPercentage
		existing.FreeTrialUsed = detected.FreeTrialUsed
		existing.FreeTrialLimit = detected.FreeTrialLimit
		existing.FreeTrialStatus = detected.FreeTrialStatus
		existing.FreeTrialExpiry = detected.FreeTrialExpiry
		existing.OverageEnabled = detected.OverageEnabled
		existing.OverageUsed = detected.OverageUsed
		existing.OverageCap = detected.OverageCap
		existing.OverageCharges = detected.OverageCharges
		existing.NextResetAt = detected.NextResetAt
		existing.RawUsageJSON = detected.RawUsageJSON
		existing.Status = detected.Status
		existing.StatusMessage = detected.StatusMessage
		now := time.Now()
		existing.LastRefreshAt = &now

		if err := h.storage.Save(existing); err != nil {
			c.JSON(http.StatusInternalServerError, models.APIError{Error: err.Error(), Code: "STORAGE_ERROR"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"action":  "updated",
			"account": existing,
			"message": fmt.Sprintf("已成功同步本地 Kiro 账号: %s", existing.Email),
		})
		return
	}

	detected.Active = true
	if err := h.storage.Save(detected); err != nil {
		c.JSON(http.StatusInternalServerError, models.APIError{Error: err.Error(), Code: "STORAGE_ERROR"})
		return
	}
	_ = h.storage.SetActive(detected.ID)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"action":  "created",
		"account": detected,
		"message": fmt.Sprintf("已成功导入本地 Kiro 账号: %s", detected.Email),
	})
}

func (h *KiroHandler) WakeupAccount(c *gin.Context) {
	id := c.Param("id")
	account, err := h.storage.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, models.APIError{Error: "账号未找到", Code: "NOT_FOUND"})
		return
	}

	res, err := kiro.Wakeup(account)
	_ = h.storage.Save(account)
	if err != nil {
		c.JSON(http.StatusBadRequest, res)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *KiroHandler) ImportAccounts(c *gin.Context) {
	var rawBody json.RawMessage
	if err := c.ShouldBindJSON(&rawBody); err != nil {
		c.JSON(http.StatusBadRequest, models.APIError{Error: "无效的 JSON 格式", Code: "INVALID_INPUT"})
		return
	}

	var rawList []json.RawMessage
	if err := json.Unmarshal(rawBody, &rawList); err != nil {
		// Also accept a single JSON object (e.g. a pasted kiro-auth-token.json).
		var single map[string]interface{}
		if err2 := json.Unmarshal(rawBody, &single); err2 != nil {
			c.JSON(http.StatusBadRequest, models.APIError{Error: "JSON 格式必须为数组或对象", Code: "INVALID_INPUT"})
			return
		}
		rawList = []json.RawMessage{rawBody}
	}

	imported := 0
	for _, raw := range rawList {
		var item map[string]interface{}
		if err := json.Unmarshal(raw, &item); err != nil {
			continue
		}

		accessToken := firstNonEmptyString(item, "access_token", "accessToken", "token")
		refreshToken := firstNonEmptyString(item, "refresh_token", "refreshToken")
		if accessToken == "" && refreshToken == "" {
			continue
		}

		email := firstNonEmptyString(item, "email")
		if email == "" {
			email = fmt.Sprintf("kiro-%s@kiro.local", uuid.New().String()[:6])
		}
		clientID := firstNonEmptyString(item, "client_id", "clientId")
		clientSecret := firstNonEmptyString(item, "client_secret", "clientSecret")
		provider := firstNonEmptyString(item, "provider")
		authMethod := kiro.NormalizeAuthMethod(firstNonEmptyString(item, "auth_method", "authMethod"), provider, clientID, clientSecret)
		region := kiro.NormalizeRegion(firstNonEmptyString(item, "region"))

		acc := &models.KiroAccount{
			ID:                firstNonEmptyString(item, "id"),
			Email:             email,
			AuthMethod:        authMethod,
			Provider:          provider,
			Region:            region,
			AccessToken:       accessToken,
			RefreshToken:      refreshToken,
			ProfileArn:        firstNonEmptyString(item, "profile_arn", "profileArn"),
			ClientID:          clientID,
			ClientSecret:      clientSecret,
			ClientIDHash:      firstNonEmptyString(item, "client_id_hash", "clientIdHash"),
			StartURL:          firstNonEmptyString(item, "start_url", "startUrl"),
			SubscriptionTitle: firstNonEmptyString(item, "subscription_title", "subscriptionTitle"),
			Status:            "active",
		}
		if acc.ID == "" {
			acc.ID = uuid.New().String()
		}
		if acc.SubscriptionTitle == "" {
			acc.SubscriptionTitle = "KIRO FREE"
		}
		if expStr := firstNonEmptyString(item, "expires_at", "expiresAt"); expStr != "" {
			if t, err := time.Parse(time.RFC3339, expStr); err == nil {
				acc.ExpiresAt = &t
			}
		}
		if notes := firstNonEmptyString(item, "notes"); notes != "" {
			acc.Notes = &notes
		}
		if dn := firstNonEmptyString(item, "display_name", "displayName"); dn != "" {
			acc.DisplayName = &dn
		}

		_ = kiro.FetchAccountQuota(acc)
		if err := h.storage.Save(acc); err == nil {
			imported++
		}
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "imported": imported})
}

func firstNonEmptyString(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok {
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func (h *KiroHandler) ExportAccounts(c *gin.Context) {
	accounts, err := h.storage.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIError{Error: err.Error(), Code: "STORAGE_ERROR"})
		return
	}
	c.Header("Content-Disposition", "attachment; filename=kiro-accounts.json")
	c.JSON(http.StatusOK, accounts)
}
