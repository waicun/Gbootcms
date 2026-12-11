package bootstrap

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gbootcms/apps/common"
	"gbootcms/apps/common/middleware"
	"gbootcms/config"

	"github.com/gin-gonic/gin"
)

// RegisterMiddlewares 註冊健康檢查、靜態入口、安全過濾、URL 語言前綴重寫與全域中介軟體鏈
func RegisterMiddlewares(r *gin.Engine, cfg *config.Config) {
	middleware.SetCacheRuntimeDir(cfg.App.RuntimeDir)

	// 商業級安全響應頭（OWASP Secure Headers）
	r.Use(middleware.SecurityHeaders())

	// 健康檢查端點（放在中介軟體鏈之前，避免被站點狀態或 IP 過濾攔截）
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
			"time":   time.Now().Format(time.RFC3339),
		})
	})

	// 根目錄 favicon.ico 專屬處理
	r.GET("/favicon.ico", func(c *gin.Context) {
		icoPath := filepath.Join(cfg.App.StaticDir, "admin", "images", "favicon.ico")
		if _, err := os.Stat(icoPath); err == nil {
			c.File(icoPath)
			return
		}
		c.Status(http.StatusNoContent)
	})

	// 惡意探測防護中介軟體：阻斷針對敏感檔案的自動化掃描
	r.Use(func(c *gin.Context) {
		p := strings.ToLower(c.Request.URL.Path)
		if strings.HasSuffix(p, ".env") || strings.Contains(p, "/.git") ||
			(strings.HasSuffix(p, ".md") && !strings.HasPrefix(p, "/content/") && !strings.HasPrefix(p, "/news/")) ||
			strings.HasSuffix(p, ".sql") || strings.HasSuffix(p, ".db") ||
			p == "/config.json" || p == "/config.js" || p == "/js/env.js" || p == "/api/config" ||
			p == "/claude.md" || p == "/agents.md" {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.Next()
	})

	// URL 規範化：剝離 .html 後綴 + 語言前綴解析（/sc /tc /en）
	r.Use(func(c *gin.Context) {
		path := c.Request.URL.Path

		// 跳過後台、靜態資源、API、SEO 文件路徑
		if strings.HasPrefix(path, "/admin") || strings.HasPrefix(path, "/static") ||
			strings.HasPrefix(path, "/template") || strings.HasPrefix(path, "/api") ||
			strings.HasPrefix(path, "/sitemap") || strings.HasPrefix(path, "/robots") ||
			strings.HasPrefix(path, "/llms") {
			c.Next()
			return
		}

		// SEO：301 重定向 .html URL 到無後綴的乾淨 URL
		if strings.HasSuffix(path, ".html") {
			c.Redirect(http.StatusMovedPermanently, strings.TrimSuffix(path, ".html"))
			c.Abort()
			return
		}

		// 檢測語言前綴（/sc/... /tc/... /en/...）
		trimmed := strings.TrimPrefix(path, "/")
		segments := strings.SplitN(trimmed, "/", 2)
		if len(segments) > 0 && isValidAcode(segments[0]) {
			acode := segments[0]
			if len(segments) > 1 && segments[1] != "" {
				c.Request.URL.Path = "/" + segments[1]
			} else {
				c.Request.URL.Path = "/"
			}
			ctx := middleware.SetURLAcode(c.Request.Context(), acode)
			c.Request = c.Request.WithContext(ctx)
			r.HandleContext(c)
			c.Abort()
			return
		}

		c.Next()
	})

	// 前台業務中介軟體鏈
	r.Use(middleware.SiteStatus())
	r.Use(middleware.RedirectMiddleware())
	r.Use(common.TrackingMiddleware())
	r.Use(middleware.MobileSwitch())
	r.Use(middleware.SpiderLog())
	r.Use(middleware.HTMLCache())
	r.Use(middleware.AcodeMiddleware())
}
