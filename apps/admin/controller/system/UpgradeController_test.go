package system

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUpgradeControllerApplyDemoMode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("DEMO_MODE", "true")

	ctrl := &UpgradeController{}
	r := gin.New()
	r.POST("/admin/upgrade/apply", ctrl.Apply)

	req := httptest.NewRequest("POST", "/admin/upgrade/apply", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", w.Code)
	}

	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response JSON: %v", err)
	}

	if resp.Code != 0 {
		t.Errorf("Expected code 0 in demo mode, got %d", resp.Code)
	}
	if resp.Msg != "演示環境已開啟保護模式，禁止在線升級！" {
		t.Errorf("Unexpected msg: %s", resp.Msg)
	}
}
