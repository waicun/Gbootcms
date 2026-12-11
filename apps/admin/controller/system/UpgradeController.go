package system

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"gbootcms/apps/admin/service/upgrade"
	"gbootcms/apps/common"
	"gbootcms/core/version"

	"github.com/gin-gonic/gin"
)

type UpgradeController struct {
	common.BaseController
}

// Index 渲染系統在線更新管理頁面
func (ctrl *UpgradeController) Index(c *gin.Context) {
	common.Render(c, "system/upgrade.html", gin.H{
		"AppVersion":  version.Full(),
		"ReleaseTime": version.BuildTime,
		"GitCommit":   version.GitCommit,
		"Repo":        upgrade.DefaultRepo,
		"GoVersion":   runtime.Version(),
		"OS":          runtime.GOOS,
		"Arch":        runtime.GOARCH,
	})
}

// Check 檢查線上最新發行版本
func (ctrl *UpgradeController) Check(c *gin.Context) {
	res, err := upgrade.CheckForUpdate(upgrade.DefaultRepo, version.Clean())
	if err != nil {
		slog.Error("檢查線上更新失敗", "error", err)
		ctrl.JSONFail(c, fmt.Sprintf("檢查更新失敗: %v", err))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 1,
		"msg":  "獲取更新資訊成功",
		"data": res,
	})
}

// Apply 執行在線自更新
func (ctrl *UpgradeController) Apply(c *gin.Context) {
	if common.IsDemoMode() {
		ctrl.JSONFail(c, "演示環境已開啟保護模式，禁止在線升級！")
		return
	}

	// 1. 取得當前二進制路徑並執行寫入權限預檢（Pre-flight Check），防止下載中途或解壓替換時因目錄唯讀崩潰
	execPath, err := os.Executable()
	if err != nil {
		slog.Error("獲取當前執行檔路徑失敗", "error", err)
		ctrl.JSONFail(c, fmt.Sprintf("獲取應用程式執行路徑失敗: %v", err))
		return
	}
	if realPath, err := filepath.EvalSymlinks(execPath); err == nil {
		execPath = realPath
	}

	if err := upgrade.CheckWritePermission(execPath); err != nil {
		slog.Error("核心目錄缺乏寫入權限，拒絕在線升級", "error", err, "execPath", execPath)
		ctrl.JSONFail(c, err.Error())
		return
	}

	// 2. 查詢最新發行版本
	checkRes, err := upgrade.CheckForUpdate(upgrade.DefaultRepo, version.Clean())
	if err != nil {
		ctrl.JSONFail(c, fmt.Sprintf("獲取版本資訊失敗: %v", err))
		return
	}

	if !checkRes.HasUpdate {
		ctrl.JSONFail(c, "當前已是最新版本，無需升級")
		return
	}

	// 3. 精確匹配當前系統平臺 (OS/Arch) 的發行資產
	targetAsset := checkRes.TargetAsset
	if targetAsset == nil && len(checkRes.Assets) > 0 {
		targetAsset = upgrade.MatchTargetAsset(checkRes.Assets, runtime.GOOS, runtime.GOARCH)
	}
	if targetAsset == nil {
		ctrl.JSONFail(c, fmt.Sprintf("未找到適配當前平臺 (%s/%s) 的發行資產", runtime.GOOS, runtime.GOARCH))
		return
	}

	slog.Info("開始下載新版本二進制資產", "url", targetAsset.BrowserDownloadURL, "size", targetAsset.Size)

	assetData, err := upgrade.DownloadAsset(targetAsset.BrowserDownloadURL)
	if err != nil {
		slog.Error("下載升級資產失敗", "error", err)
		ctrl.JSONFail(c, fmt.Sprintf("下載資產失敗: %v", err))
		return
	}

	var binaryBytes []byte
	if runtime.GOOS == "windows" {
		binaryBytes, err = upgrade.ExtractBinaryFromZip(assetData)
	} else {
		binaryBytes, err = upgrade.ExtractBinaryFromTarGz(assetData)
	}

	if err != nil {
		slog.Error("解壓二進制檔案失敗", "error", err)
		ctrl.JSONFail(c, fmt.Sprintf("解壓二進制失敗: %v", err))
		return
	}

	// 4. 原子替換前建立當前二進制備份 (.bak)
	bakPath, err := upgrade.BackupCurrentBinary(execPath)
	if err != nil {
		slog.Error("備份當前二進制檔案失敗", "error", err, "execPath", execPath)
		ctrl.JSONFail(c, fmt.Sprintf("建立當前程式備份失敗: %v", err))
		return
	}

	// 5. 執行自更新原地替換；若失敗則自動回滾備份
	if err := upgrade.ApplySelfUpdate(binaryBytes); err != nil {
		slog.Error("執行二進制原地替換失敗，嘗試回滾備份", "error", err)
		if rerr := upgrade.RestoreBackupBinary(bakPath, execPath); rerr != nil {
			slog.Error("回滾備份二進制檔案失敗", "restoreError", rerr, "originalError", err)
		} else {
			slog.Warn("已成功自備份還原二進制檔案", "bakPath", bakPath)
		}
		ctrl.JSONFail(c, fmt.Sprintf("應用更新失敗: %v", err))
		return
	}

	ctrl.LogAction(c, fmt.Sprintf("在線升級系統至 %s 成功", checkRes.LatestVersion))

	c.JSON(http.StatusOK, gin.H{
		"code": 1,
		"msg":  "二進制原地替換成功！服務將在 2 秒後重啟生效，請稍候刷新頁面。",
		"data": gin.H{
			"latest_version": checkRes.LatestVersion,
		},
	})

	// 排程優雅重啟：延時給予 HTTP 響應足夠時間發送至前端，隨後進程退出由 Docker/1Panel/systemd 自動重拉
	go func() {
		time.Sleep(1500 * time.Millisecond)
		slog.Info("升級完成，觸發進程重啟...")
		os.Exit(0)
	}()
}
