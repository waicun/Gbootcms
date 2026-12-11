package route

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gbootcms/core/version"

	"github.com/gin-gonic/gin"
)

func TestAPIVersionProbe(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupAPIRoutes(r)

	req := httptest.NewRequest("GET", "/api/version", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", w.Code)
	}

	var resp struct {
		Code int `json:"code"`
		Data struct {
			Version string `json:"version"`
			Full    string `json:"full"`
			Uptime  string `json:"uptime"`
		} `json:"data"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response JSON: %v, body: %s", err, w.Body.String())
	}

	if resp.Code != 1 {
		t.Errorf("Expected code 1, got %d", resp.Code)
	}

	if resp.Data.Version != version.Clean() {
		t.Errorf("Expected version %s, got %s", version.Clean(), resp.Data.Version)
	}

	if resp.Data.Full != version.Full() {
		t.Errorf("Expected full %s, got %s", version.Full(), resp.Data.Full)
	}

	if resp.Data.Uptime == "" {
		t.Errorf("Expected non-empty uptime")
	}
}
