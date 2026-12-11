package version

import (
	"fmt"
	"strings"
	"time"
)

var (
	// Version 應用程式純語義版本號 (Single Source of Truth, 編譯期由 -ldflags 覆蓋)
	Version = "1.0.2"
	// GitCommit 編譯時由 -ldflags 注入的 Git Commit 雜湊
	GitCommit = "HEAD"
	// BuildTime 編譯時由 -ldflags 注入的構建時間
	BuildTime = "2026-12-11"
	// AppTitle 應用程式標題
	AppTitle = "GbootCMS 高性能企業級內容管理系統"
	// StartTime 進程啟動時間，用於計算 Uptime
	StartTime = time.Now()
)

// Clean 返回去除了 'v'/'V' 前綴與首尾空白的純數字語義版本號 (如 1.0.1)
func Clean() string {
	s := strings.TrimSpace(Version)
	for strings.HasPrefix(s, "v") || strings.HasPrefix(s, "V") {
		s = s[1:]
	}
	return s
}

// Full 返回帶標準小寫 'v' 前綴的版本號 (如 v1.0.1)
func Full() string {
	return "v" + Clean()
}

// Format 帶自定義前綴格式化，防禦重複拼接 (傳入 "V" 返回 "V1.0.1"，傳入 "v" 返回 "v1.0.1")
func Format(prefix string) string {
	p := strings.TrimSpace(prefix)
	if p == "" {
		return Full()
	}
	// 防禦重複 v/V (例如傳入 "Vv" -> "V", "vV" -> "v")
	for len(p) > 1 && (strings.HasSuffix(p, "v") || strings.HasSuffix(p, "V")) {
		prev := p[len(p)-2]
		if prev == 'v' || prev == 'V' {
			p = p[:len(p)-1]
		} else {
			break
		}
	}
	if strings.HasSuffix(p, "v") || strings.HasSuffix(p, "V") {
		return p + Clean()
	}
	return p + Full()
}

// Uptime 返回進程運行時間的友好格式
func Uptime() string {
	d := time.Since(StartTime)
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60
	if hours >= 24 {
		days := hours / 24
		hours = hours % 24
		return fmt.Sprintf("%d天 %d小時 %d分", days, hours, minutes)
	}
	if hours > 0 {
		return fmt.Sprintf("%d小時 %d分 %d秒", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d分 %d秒", minutes, seconds)
}
