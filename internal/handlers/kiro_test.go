package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"easyllm/internal/models"
	"easyllm/internal/storage"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTestKiroRouter(t *testing.T) (*gin.Engine, *storage.KiroStorage) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open memory db: %v", err)
	}
	if err := db.AutoMigrate(&models.KiroAccount{}); err != nil {
		t.Fatalf("failed to automigrate: %v", err)
	}

	store := storage.NewKiroStorage(db)
	h := NewKiroHandler(store)

	r := gin.New()
	rg := r.Group("/api/v1")
	h.RegisterRoutes(rg)
	return r, store
}

func TestKiroCRUDAndImport(t *testing.T) {
	r, _ := setupTestKiroRouter(t)

	// Create
	input := CreateKiroAccountInput{
		Email:        "kiro-dev@example.com",
		AuthMethod:   "social",
		Provider:     "Google",
		Region:       "us-east-1",
		AccessToken:  "access-token-123",
		RefreshToken: "refresh-token-456",
	}
	body, _ := json.Marshal(input)
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/kiro/accounts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var created models.KiroAccount
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if created.Email != "kiro-dev@example.com" {
		t.Fatalf("expected email kiro-dev@example.com, got %s", created.Email)
	}

	// List
	reqList, _ := http.NewRequest(http.MethodGet, "/api/v1/kiro/accounts", nil)
	wList := httptest.NewRecorder()
	r.ServeHTTP(wList, reqList)
	if wList.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", wList.Code)
	}

	// Import single kiro-auth-token.json object
	importPayload := `{"accessToken":"tok-single","refreshToken":"ref-single","provider":"Github","region":"us-east-1"}`
	reqImp, _ := http.NewRequest(http.MethodPost, "/api/v1/kiro/accounts/import", bytes.NewReader([]byte(importPayload)))
	reqImp.Header.Set("Content-Type", "application/json")
	wImp := httptest.NewRecorder()
	r.ServeHTTP(wImp, reqImp)
	if wImp.Code != http.StatusOK {
		t.Fatalf("expected 200 for import, got %d: %s", wImp.Code, wImp.Body.String())
	}
	var impResp struct {
		Imported int `json:"imported"`
	}
	if err := json.Unmarshal(wImp.Body.Bytes(), &impResp); err != nil || impResp.Imported != 1 {
		t.Fatalf("expected imported=1, got %+v (err=%v)", impResp, err)
	}

	// Export
	reqExp, _ := http.NewRequest(http.MethodGet, "/api/v1/kiro/accounts/export", nil)
	wExp := httptest.NewRecorder()
	r.ServeHTTP(wExp, reqExp)
	if wExp.Code != http.StatusOK {
		t.Fatalf("expected 200 for export, got %d", wExp.Code)
	}

	// Delete
	reqDel, _ := http.NewRequest(http.MethodDelete, "/api/v1/kiro/accounts/"+created.ID, nil)
	wDel := httptest.NewRecorder()
	r.ServeHTTP(wDel, reqDel)
	if wDel.Code != http.StatusOK {
		t.Fatalf("expected 200 for delete, got %d", wDel.Code)
	}
}
