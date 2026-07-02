package tenantable

import (
	"context"
	"testing"

	"gorm.io/gorm"
)

// TestPluginStandalone exercises the plugin directly through GORM, without the
// Echo middleware, which is the "standard GORM plugin" usage.
func TestPluginStandalone(t *testing.T) {
	db := openDB(t)
	if err := db.Use(New()); err != nil {
		t.Fatalf("use plugin: %v", err)
	}

	a := Tenant{Name: "A"}
	b := Tenant{Name: "B"}
	db.Create(&a)
	db.Create(&b)

	// Create through a scoped DB: tenant_id is filled automatically.
	if err := Scoped(db, a.ID).Create(&Post{Title: "a1"}).Error; err != nil {
		t.Fatalf("create a1: %v", err)
	}
	if err := Scoped(db, b.ID).Create(&Post{Title: "b1"}).Error; err != nil {
		t.Fatalf("create b1: %v", err)
	}

	// Reads are scoped.
	var aPosts []Post
	if err := Scoped(db, a.ID).Find(&aPosts).Error; err != nil {
		t.Fatalf("find a: %v", err)
	}
	if len(aPosts) != 1 || aPosts[0].Title != "a1" || aPosts[0].TenantID != a.ID {
		t.Fatalf("scoped read = %+v, want only a1 for tenant %d", aPosts, a.ID)
	}

	// The unscoped root DB still sees everything.
	var all []Post
	db.Find(&all)
	if len(all) != 2 {
		t.Fatalf("root sees %d posts, want 2", len(all))
	}
}

// Doc is a tenant-owned model that uses a non-default tenant column.
type Doc struct {
	gorm.Model
	Name      string
	AccountID uint
}

func TestPluginWithColumnOption(t *testing.T) {
	db := openDB(t)
	if err := db.AutoMigrate(&Doc{}); err != nil {
		t.Fatalf("migrate doc: %v", err)
	}
	if err := db.Use(New(WithColumn("account_id"))); err != nil {
		t.Fatalf("use plugin: %v", err)
	}

	Scoped(db, uint(10)).Create(&Doc{Name: "x"})
	Scoped(db, uint(20)).Create(&Doc{Name: "y"})

	var docs []Doc
	if err := Scoped(db, uint(10)).Find(&docs).Error; err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(docs) != 1 || docs[0].Name != "x" || docs[0].AccountID != 10 {
		t.Fatalf("scoped read = %+v, want only x for account 10", docs)
	}
}

func TestContextHelpers(t *testing.T) {
	ctx := WithTenant(context.Background(), uint(7))
	if v, ok := TenantFromContext(ctx); !ok || v != uint(7) {
		t.Fatalf("TenantFromContext = (%v,%v), want (7,true)", v, ok)
	}
	if _, ok := TenantFromContext(context.Background()); ok {
		t.Fatalf("empty context should carry no tenant")
	}
}
