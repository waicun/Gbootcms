package content

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gbootcms/config"
	"gbootcms/core/basic"
	"gbootcms/core/db"
	"github.com/gin-gonic/gin"
)

func findProjectRoot() string {
	dir, _ := os.Getwd()
	for i := 0; i < 5; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return "."
}

func TestMediaIndexReal(t *testing.T) {
	gin.SetMode(gin.TestMode)

	root := findProjectRoot()
	os.Chdir(root)

	cfg := config.Load(filepath.Join(root, "config/config.json"))
	if cfg == nil {
		cfg = config.Get()
	}
	cfg.App.AdminTemplateDir = filepath.Join(root, "apps/admin/view")
	cfg.App.TemplateDir = filepath.Join(root, "template/default")
	cfg.Database.DBName = filepath.Join(root, "data/0f13e78cfb83ebff93064bc3b9b7157d.db")
	db.InitDB(cfg)

	basic.InitViewEngine(cfg.App.TemplateDir, cfg.App.AdminTemplateDir)

	r := gin.New()
	mc := &MediaController{}
	r.GET("/admin/content/media/index", mc.Index)
	r.GET("/admin/content/media/list", mc.List)

	req := httptest.NewRequest("GET", "/admin/content/media/index", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Response Code: %d", w.Code)
	t.Logf("Response Body length: %d", w.Body.Len())
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200, got %d, body: %s", w.Code, w.Body.String())
	}

	// Test list API
	reqList := httptest.NewRequest("GET", "/admin/content/media/list?page=1&pagesize=40&filter=all", nil)
	wList := httptest.NewRecorder()
	r.ServeHTTP(wList, reqList)
	t.Logf("List API Code: %d", wList.Code)
	bodyStr := wList.Body.String()
	l := len(bodyStr)
	if l > 300 {
		l = 300
	}
	t.Logf("List API Body: %s", bodyStr[:l])

	// Test Detail API with empty/non-existent or existing path
	r.GET("/admin/content/media/detail", mc.Detail)
	r.POST("/admin/content/media/mark", mc.Mark)
	r.GET("/admin/content/media/backup", mc.BackupList)

	// Detail test
	reqDetail := httptest.NewRequest("GET", "/admin/content/media/detail?path=static/upload/202607/20260714095522_7601.png", nil)
	wDetail := httptest.NewRecorder()
	r.ServeHTTP(wDetail, reqDetail)
	if wDetail.Code != http.StatusOK {
		t.Fatalf("Detail expected 200, got %d", wDetail.Code)
	}

	// BackupList test (check files is not null)
	reqBackup := httptest.NewRequest("GET", "/admin/content/media/backup", nil)
	wBackup := httptest.NewRecorder()
	r.ServeHTTP(wBackup, reqBackup)
	if wBackup.Code != http.StatusOK {
		t.Fatalf("BackupList expected 200, got %d", wBackup.Code)
	}
	if !strings.Contains(wBackup.Body.String(), `"files":`) {
		t.Fatalf("BackupList response should contain files field: %s", wBackup.Body.String())
	}

	// findUsages test directly
	usages := findUsages("static/upload/non_existent_file_xyz.png")
	if usages == nil {
		t.Fatalf("findUsages should return empty slice, not nil")
	}
}
