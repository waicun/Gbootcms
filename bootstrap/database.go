package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"gbootcms/apps/admin/model"
	"gbootcms/apps/admin/model/system"
	"gbootcms/apps/admin/seed"
	"gbootcms/apps/common"
	"gbootcms/apps/common/middleware"
	"gbootcms/apps/common/parser"
	home "gbootcms/apps/home/controller"
	"gbootcms/config"
	"gbootcms/core/acodeplugin"
	"gbootcms/core/db"
)

// validAcodes 快取合法的 acode 列表（從 DB 動態載入，管理員新增區域後即時生效）
var (
	validAcodes   map[string]bool
	validAcodesMu sync.RWMutex
)

func loadValidAcodes() {
	skipCtx := acodeplugin.SkipAcode(context.Background())
	var areas []system.Area
	db.DB.WithContext(skipCtx).Find(&areas)
	m := make(map[string]bool, len(areas))
	for _, a := range areas {
		m[a.Acode] = true
	}
	validAcodesMu.Lock()
	validAcodes = m
	validAcodesMu.Unlock()
}

func isValidAcode(acode string) bool {
	validAcodesMu.RLock()
	if validAcodes == nil {
		validAcodesMu.RUnlock()
		loadValidAcodes()
		validAcodesMu.RLock()
	}
	result := validAcodes[acode]
	validAcodesMu.RUnlock()
	return result
}

// RefreshValidAcodes 刷新合法 acode 快取（管理員新增/修改/刪除區域後呼叫）
func RefreshValidAcodes() {
	loadValidAcodes()
}

// InitDatabase 初始化資料庫連線、快取失效回調、表結構遷移與初始種子資料
func InitDatabase(cfg *config.Config) error {
	if err := db.InitDB(cfg); err != nil {
		return err
	}

	// 註冊數據變更回調：基於 Cache Tag 精準失效
	//   - content:{id}  → 僅失效該文章詳情頁
	//   - content:list  → 失效所有列表頁 + 首頁
	//   - global        → 失效全部頁面（配置/站點/導航等全局數據變更）
	db.OnDataChange = func(tableName string, id int) {
		slog.Info("OnDataChange triggered", "table", tableName, "id", id)

		// === HTML 頁面快取 tag 失效 ===
		switch tableName {
		case "content":
			if id > 0 {
				middleware.InvalidateTag(fmt.Sprintf("content:%d", id))
			}
			middleware.InvalidateTag("content:list")
		case "content_ext":
			// content_ext 主鍵即為 content_id（1:1 關聯）
			if id > 0 {
				middleware.InvalidateTag(fmt.Sprintf("content:%d", id))
			}
		case "content_sort":
			if id > 0 {
				middleware.InvalidateTag(fmt.Sprintf("content_sort:%d", id))
			}
			middleware.InvalidateTag("content:list")
		default:
			slog.Warn("OnDataChange default branch → global invalidation", "table", tableName, "id", id)
			middleware.InvalidateTag("global")
		}

		// === 非 HTML 快取按表精準清除 ===
		switch tableName {
		case "config":
			db.ClearConfigCache()
		case "area":
			system.ClearAreasCache()
			RefreshValidAcodes()
		case "site":
			home.ClearDataCache()
			parser.ClearSiteDomainsCache()
		case "company":
			home.ClearDataCache()
		case "tags":
			parser.ClearTagsCache()
		}
	}

	if err := model.AutoMigrate(); err != nil {
		slog.Warn("AutoMigrate failed", "err", err)
	}

	seed.Init()
	common.LoadSessionsFromDB()
	return nil
}
