package bootstrap

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	admincontent "gbootcms/apps/admin/controller/content"
	"gbootcms/apps/api"
	"gbootcms/apps/common"
	"gbootcms/apps/common/middleware"
	"gbootcms/apps/common/parser"
	"gbootcms/apps/common/storage"
	home "gbootcms/apps/home/controller"
	"gbootcms/apps/route"
	"gbootcms/config"
	"gbootcms/core/basic"
	"gbootcms/core/db"

	"github.com/gin-gonic/gin"
)

// App 封裝已初始化完成的 Web 引擎、模板存儲與背景清理生命週期
type App struct {
	Engine *gin.Engine
	Store  *parser.TemplateStore
	Addr   string
}

// Boot 依序初始化資料庫、模板引擎、中介軟體、路由與背景工作者
func Boot(cfg *config.Config) (*App, error) {
	if err := InitDatabase(cfg); err != nil {
		return nil, fmt.Errorf("database init failed: %w", err)
	}

	// 啟動時清理舊頁面檔案快取
	_ = os.RemoveAll(filepath.Join(cfg.App.RuntimeDir, "cache"))

	basic.InitViewEngine(cfg.App.TemplateDir, cfg.App.AdminTemplateDir)
	basic.SetDebug(cfg.App.Debug, cfg.App.RuntimeDir)

	tagParser := parser.New()
	store, err := parser.NewTemplateStore(cfg.App.TemplateDir, tagParser)
	if err != nil {
		db.CloseDB()
		return nil, fmt.Errorf("template engine init failed: %w", err)
	}

	parser.OnTemplateChange = func() {
		middleware.ClearHTMLCache()
		slog.Info("模板變更，已清除全部 HTML 快取")
	}

	if !cfg.App.Debug {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.Default()
	RegisterMiddlewares(r, cfg)
	registerRoutes(r, cfg, store)

	addr := fmt.Sprintf(":%d", cfg.App.Port)
	slog.Info("Gbootcms 已啟動", "url", "http://localhost"+addr)
	slog.Info("後台管理", "url", "http://localhost"+addr+"/admin")

	// 啟動背景服務與快取預熱
	startCacheWarmup(addr)
	middleware.StartSpiderLogWorkers()
	admincontent.InitMediaScanContext()

	return &App{
		Engine: r,
		Store:  store,
		Addr:   addr,
	}, nil
}

// Close 釋放背景工作者、模板監聽與資料庫連線（於伺服器優雅關閉後呼叫）
func (a *App) Close() {
	middleware.StopSpiderLogWorkers()
	admincontent.StopMediaScanContext()
	if a.Store != nil {
		a.Store.Close()
	}
	db.CloseDB()
}

func registerRoutes(r *gin.Engine, cfg *config.Config, store *parser.TemplateStore) {
	r.Static("/static", cfg.App.StaticDir)
	// PbootCMS 相容：前台模板靜態資源（CSS/JS/圖片）
	r.Static("/template/default/static", filepath.Join(cfg.App.TemplateDir, "static"))
	r.Static("/template/en/static", filepath.Join(cfg.App.TemplateDir, "static"))
	r.Static("/template/sc/static", filepath.Join(cfg.App.TemplateDir, "static"))

	route.SetupAdminRoutes(r)
	route.SetupAPIRoutes(r)

	if !api.IsJWTConfigured() {
		slog.Warn("API JWT 密鑰未配置（api_jwt_secret），API 登入將不可用，請在後台系統配置中設定")
	}

	common.LoadSensitiveWords()
	storage.InitStorage()

	fc := home.NewFrontController(store)

	r.GET("/", fc.Index)
	r.GET("/search", fc.Search)
	r.GET("/tags", fc.Tags)
	r.GET("/message", fc.Message)
	r.POST("/message", fc.Message)
	r.GET("/api/visits", fc.Visits)
	r.GET("/api/checkcode", fc.CheckCode)

	// SEO: sitemap 索引與基礎檔案
	r.GET("/sitemap.xml", fc.Sitemap)
	r.GET("/robots.txt", fc.Robots)
	r.GET("/llms.txt", fc.LLMS)

	// 會員系統路由
	r.GET("/login", fc.Login)
	r.POST("/login", fc.Login)
	r.GET("/register", fc.Register)
	r.POST("/register", fc.Register)
	r.GET("/logout", fc.Logout)
	r.GET("/ucenter", fc.Ucenter)
	r.GET("/umodify", fc.Umodify)
	r.POST("/umodify", fc.Umodify)

	// 會員找回密碼
	r.GET("/retrieve", fc.Retrieve)
	r.POST("/retrieve", fc.Retrieve)
	r.POST("/member/sendemail", fc.SendMemberEmail)

	// 前台評論系統路由
	cc := &home.CommentController{FrontController: fc}
	r.POST("/comment/add", cc.Add)
	r.GET("/comment/my", cc.My)
	r.POST("/comment/del", cc.Del)

	// 動態內容路由
	r.GET("/sort/:scode", fc.SortByScode)
	r.GET("/content/:id", fc.ContentByID)

	r.NoRoute(func(c *gin.Context) {
		middleware.InjectAcode(c)

		original := c.Request.URL.Path

		// SEO: 每語言獨立 sitemap（/sitemap-{acode}.xml）
		if strings.HasPrefix(original, "/sitemap-") && strings.HasSuffix(original, ".xml") {
			acode := strings.TrimSuffix(strings.TrimPrefix(original, "/sitemap-"), ".xml")
			fc.SitemapLang(c, acode)
			return
		}

		// IndexNow 密鑰驗證文件（/{key}.txt）
		if strings.HasSuffix(original, ".txt") {
			keyfile := strings.TrimPrefix(original, "/")
			keyfile = strings.TrimSuffix(keyfile, ".txt")
			if key := db.GetConfigValue("bing_indexnow_key", ""); key != "" && keyfile == key {
				c.String(http.StatusOK, key)
				return
			}
		}

		// 後台大小寫與舊版前綴相容重寫
		newPath := middleware.RewriteAdminPath(original)
		if newPath != original {
			c.Request.Header.Set("X-Original-Path", original)
			c.Request.URL.Path = newPath
			r.HandleContext(c)
			return
		}

		fc.ContentPage(c)
	})
}

func startCacheWarmup(addr string) {
	go func() {
		warmURL := fmt.Sprintf("http://localhost%s/", addr)
		for i := 0; i < 3; i++ {
			time.Sleep(time.Duration(500+i*500) * time.Millisecond)
			resp, err := http.Get(warmURL)
			if err != nil {
				slog.Warn("快取預熱失敗", "attempt", i+1, "error", err)
				continue
			}
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				slog.Info("快取預熱完成", "url", warmURL, "status", resp.StatusCode)
				return
			}
			slog.Warn("快取預熱狀態碼異常", "attempt", i+1, "status", resp.StatusCode)
		}
		slog.Warn("快取預熱未成功，第一個訪客將遇到冷緩存")
	}()
}
