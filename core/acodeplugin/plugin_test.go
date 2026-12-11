package acodeplugin

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type testArticle struct {
	ID    int    `gorm:"primaryKey;autoIncrement"`
	Acode string `gorm:"column:acode;size:20"`
	Title string `gorm:"column:title;size:100"`
}

func (testArticle) TableName() string {
	return "ay_test_article"
}

func setupAcodeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{
			TablePrefix:   "ay_",
			SingularTable: true,
		},
	})
	if err != nil {
		t.Fatalf("open in-memory sqlite failed: %v", err)
	}
	if err := db.Use(&AcodePlugin{}); err != nil {
		t.Fatalf("register AcodePlugin failed: %v", err)
	}
	if err := db.AutoMigrate(&testArticle{}); err != nil {
		t.Fatalf("automigrate failed: %v", err)
	}
	return db
}

func TestAcodePlugin_QueryAndFirstIsolation(t *testing.T) {
	db := setupAcodeTestDB(t)

	cnCtx := WithAcode(context.Background(), "cn")
	enCtx := WithAcode(context.Background(), "en")

	// Auto-fill acode on Create
	a1 := testArticle{Title: "中文文章"}
	if err := db.WithContext(cnCtx).Create(&a1).Error; err != nil {
		t.Fatalf("create cn article: %v", err)
	}
	if a1.Acode != "cn" {
		t.Fatalf("expected auto-filled acode=cn, got %q", a1.Acode)
	}

	a2 := testArticle{Title: "English Article"}
	if err := db.WithContext(enCtx).Create(&a2).Error; err != nil {
		t.Fatalf("create en article: %v", err)
	}
	if a2.Acode != "en" {
		t.Fatalf("expected auto-filled acode=en, got %q", a2.Acode)
	}

	// Explicit acode should not be overwritten on Create
	explicit := testArticle{Acode: "tc", Title: "繁體文章"}
	if err := db.WithContext(cnCtx).Create(&explicit).Error; err != nil {
		t.Fatalf("create explicit acode article: %v", err)
	}
	if explicit.Acode != "tc" {
		t.Fatalf("expected explicit acode=tc preserved, got %q", explicit.Acode)
	}

	// Find isolation
	var cnList []testArticle
	if err := db.WithContext(cnCtx).Find(&cnList).Error; err != nil {
		t.Fatalf("find cn: %v", err)
	}
	if len(cnList) != 1 || cnList[0].Title != "中文文章" {
		t.Fatalf("cn isolation broken, got %+v", cnList)
	}

	// First isolation (verifies .First() respects WHERE acode = ?)
	var enFirst testArticle
	if err := db.WithContext(enCtx).First(&enFirst).Error; err != nil {
		t.Fatalf("first en: %v", err)
	}
	if enFirst.Acode != "en" || enFirst.Title != "English Article" {
		t.Fatalf("First() leaked wrong acode: %+v", enFirst)
	}

	// First by ID of another region must return ErrRecordNotFound
	var crossFirst testArticle
	err := db.WithContext(cnCtx).Where("id = ?", a2.ID).First(&crossFirst).Error
	if err != gorm.ErrRecordNotFound {
		t.Fatalf("expected ErrRecordNotFound for cross-acode First(), got err=%v record=%+v", err, crossFirst)
	}

	// SkipAcode returns all regions
	var all []testArticle
	if err := db.WithContext(SkipAcode(cnCtx)).Find(&all).Error; err != nil {
		t.Fatalf("find with SkipAcode: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 total records with SkipAcode, got %d", len(all))
	}
}

func TestAcodePlugin_UpdateDeleteAndBatchCreate(t *testing.T) {
	db := setupAcodeTestDB(t)

	cnCtx := WithAcode(context.Background(), "cn")
	enCtx := WithAcode(context.Background(), "en")

	batch := []testArticle{
		{Title: "CN-1"},
		{Title: "CN-2", Acode: "tc"},
	}
	if err := db.WithContext(cnCtx).Create(&batch).Error; err != nil {
		t.Fatalf("batch create: %v", err)
	}
	if batch[0].Acode != "cn" || batch[1].Acode != "tc" {
		t.Fatalf("unexpected batch acode fill: %+v", batch)
	}

	// Update with enCtx targeting cn record ID must affect 0 rows
	res := db.WithContext(enCtx).Model(&testArticle{}).Where("id = ?", batch[0].ID).Update("title", "Hacked")
	if res.Error != nil {
		t.Fatalf("cross-acode update error: %v", res.Error)
	}
	if res.RowsAffected != 0 {
		t.Fatalf("cross-acode update affected %d rows, want 0", res.RowsAffected)
	}

	// Delete with enCtx targeting cn record ID must affect 0 rows
	delRes := db.WithContext(enCtx).Where("id = ?", batch[0].ID).Delete(&testArticle{})
	if delRes.Error != nil {
		t.Fatalf("cross-acode delete error: %v", delRes.Error)
	}
	if delRes.RowsAffected != 0 {
		t.Fatalf("cross-acode delete affected %d rows, want 0", delRes.RowsAffected)
	}

	// Verify record untouched
	var got testArticle
	if err := db.WithContext(cnCtx).First(&got, batch[0].ID).Error; err != nil {
		t.Fatalf("verify cn record: %v", err)
	}
	if got.Title != "CN-1" {
		t.Fatalf("record mutated across acode: %+v", got)
	}
}
