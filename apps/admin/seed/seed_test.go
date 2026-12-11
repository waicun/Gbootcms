package seed

import (
	"testing"

	"gbootcms/apps/admin/model/system"
	"gbootcms/core/db"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestEnsureUpgradeMenu(t *testing.T) {
	testDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to open in-memory sqlite: %v", err)
	}

	origDB := db.DB
	defer func() { db.DB = origDB }()
	db.DB = testDB

	if err := db.DB.AutoMigrate(&system.Menu{}); err != nil {
		t.Fatalf("Failed to auto migrate Menu: %v", err)
	}

	// 1. First execution - menu M107 should be created
	ensureUpgradeMenu()

	var m system.Menu
	if err := db.DB.Where("mcode = ?", "M107").First(&m).Error; err != nil {
		t.Fatalf("Expected M107 to exist, got error: %v", err)
	}
	if m.Name != "系統更新" || m.URL != "/admin/Upgrade/index" || m.Pcode != "M101" {
		t.Errorf("Unexpected menu content: %+v", m)
	}

	// 2. Second execution - must be idempotent (no duplicate created)
	ensureUpgradeMenu()
	var count int64
	db.DB.Model(&system.Menu{}).Where("mcode = ?", "M107").Count(&count)
	if count != 1 {
		t.Errorf("Expected count 1, got %d", count)
	}
}
