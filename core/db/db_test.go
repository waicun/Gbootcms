package db

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type testContent struct {
	ID     int    `gorm:"primaryKey;autoIncrement"`
	Title  string `gorm:"column:title;size:100"`
	Visits int    `gorm:"column:visits"`
}

func (testContent) TableName() string {
	return "ay_content"
}

type testSyslog struct {
	ID    int    `gorm:"primaryKey;autoIncrement"`
	Event string `gorm:"column:event;size:100"`
}

func (testSyslog) TableName() string {
	return "ay_syslog"
}

type changeEvent struct {
	table string
	id    int
}

func setupCallbackTestDB(t *testing.T) (*gorm.DB, *[]changeEvent) {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{
			TablePrefix:   "ay_",
			SingularTable: true,
		},
	})
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
	if err := gdb.AutoMigrate(&testContent{}, &testSyslog{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	if err := RegisterHTMLCacheCallback(gdb); err != nil {
		t.Fatalf("RegisterHTMLCacheCallback: %v", err)
	}

	var events []changeEvent
	orig := OnDataChange
	t.Cleanup(func() {
		OnDataChange = orig
	})
	OnDataChange = func(tableName string, id int) {
		events = append(events, changeEvent{table: tableName, id: id})
	}
	return gdb, &events
}

func TestOnDataChange_PreciseInvalidationAndSkipVisits(t *testing.T) {
	gdb, events := setupCallbackTestDB(t)

	// 1. Create content -> triggers OnDataChange("content", id)
	art := testContent{Title: "初始標題", Visits: 0}
	if err := gdb.Create(&art).Error; err != nil {
		t.Fatalf("create content: %v", err)
	}
	if len(*events) != 1 || (*events)[0] != (changeEvent{table: "content", id: art.ID}) {
		t.Fatalf("expected content create event with id=%d, got %+v", art.ID, *events)
	}

	// 2. Normal update via Where("id = ?", id).Updates(...) -> triggers OnDataChange("content", id)
	*events = nil
	if err := gdb.Model(&testContent{}).Where("id = ?", art.ID).Updates(map[string]interface{}{"title": "新標題"}).Error; err != nil {
		t.Fatalf("update title: %v", err)
	}
	if len(*events) != 1 || (*events)[0] != (changeEvent{table: "content", id: art.ID}) {
		t.Fatalf("expected content update event with id=%d, got %+v", art.ID, *events)
	}

	// 3. Visits update via Select("visits").Update(...) -> MUST NOT trigger OnDataChange
	*events = nil
	if err := gdb.Model(&testContent{}).Where("id = ?", art.ID).Select("visits").Update("visits", 10).Error; err != nil {
		t.Fatalf("select visits update: %v", err)
	}
	if len(*events) != 0 {
		t.Fatalf("Select(visits).Update must not trigger OnDataChange, got %+v", *events)
	}

	// 4. Visits update via UpdateColumn("visits", ...) -> MUST NOT trigger OnDataChange
	*events = nil
	if err := gdb.Model(&testContent{}).Where("id = ?", art.ID).UpdateColumn("visits", 20).Error; err != nil {
		t.Fatalf("UpdateColumn visits: %v", err)
	}
	if len(*events) != 0 {
		t.Fatalf("UpdateColumn(visits) must not trigger OnDataChange, got %+v", *events)
	}

	// 5. Visits update via Updates(map{"visits": ...}) -> MUST NOT trigger OnDataChange
	*events = nil
	if err := gdb.Model(&testContent{}).Where("id = ?", art.ID).Updates(map[string]interface{}{"visits": 30}).Error; err != nil {
		t.Fatalf("Updates map visits: %v", err)
	}
	if len(*events) != 0 {
		t.Fatalf("Updates(map{visits}) must not trigger OnDataChange, got %+v", *events)
	}

	// 6. SkipTables (syslog) -> MUST NOT trigger OnDataChange
	*events = nil
	if err := gdb.Create(&testSyslog{Event: "spider crawl"}).Error; err != nil {
		t.Fatalf("create syslog: %v", err)
	}
	if len(*events) != 0 {
		t.Fatalf("syslog insert must not trigger OnDataChange, got %+v", *events)
	}

	// 7. Delete(&testContent{}, id) -> triggers OnDataChange("content", id)
	*events = nil
	if err := gdb.Delete(&testContent{}, art.ID).Error; err != nil {
		t.Fatalf("delete content: %v", err)
	}
	if len(*events) != 1 || (*events)[0] != (changeEvent{table: "content", id: art.ID}) {
		t.Fatalf("expected content delete event with id=%d, got %+v", art.ID, *events)
	}
}
