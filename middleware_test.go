package tenantable

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Post is a tenant-owned model used only in tests.
type Post struct {
	gorm.Model
	Title    string
	TenantID uint
}

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&Tenant{}, &Post{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// serve runs a request through GormInjector wrapping handler and returns the recorder.
func serve(t *testing.T, cfg *Config, req *http.Request, handler echo.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	if err := GormInjector(cfg)(handler)(c); err != nil {
		e.HTTPErrorHandler(err, c)
	}
	return rec
}

func okHandler(c echo.Context) error { return c.String(http.StatusOK, "ok") }

func TestSubdomain(t *testing.T) {
	cases := []struct {
		host, base string
		want       string
		ok         bool
	}{
		{"acme.tenant.lvh.me", ".tenant.lvh.me", "acme", true},
		{"acme.tenant.lvh.me:1323", ".tenant.lvh.me", "acme", true},
		{"x.acme.tenant.lvh.me", ".tenant.lvh.me", "acme", true},
		{"tenant.lvh.me", ".tenant.lvh.me", "", false},
		{"other.example.com", ".tenant.lvh.me", "", false},
		{"acme.example.com", "", "acme", true},
		{"acme.example.com:80", "", "acme", true},
		{"localhost", "", "", false},
		{"localhost:1323", "", "", false},
	}
	for _, tc := range cases {
		got, ok := subdomain(tc.host, tc.base)
		if got != tc.want || ok != tc.ok {
			t.Errorf("subdomain(%q,%q) = (%q,%v), want (%q,%v)", tc.host, tc.base, got, ok, tc.want, tc.ok)
		}
	}
}

func TestByDomain(t *testing.T) {
	db := openDB(t)
	db.Create(&Tenant{Name: "Acme", SubDomain: "acme"})
	cfg := &Config{Method: TenantByDomain, DomainBase: ".tenant.lvh.me", DB: db}

	// Matching subdomain -> 200.
	req := httptest.NewRequest(http.MethodGet, "http://acme.tenant.lvh.me/content", nil)
	if rec := serve(t, cfg, req, okHandler); rec.Code != http.StatusOK {
		t.Fatalf("matching subdomain: got %d, want 200", rec.Code)
	}

	// Unknown subdomain -> 401.
	req = httptest.NewRequest(http.MethodGet, "http://nope.tenant.lvh.me/content", nil)
	if rec := serve(t, cfg, req, okHandler); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown subdomain: got %d, want 401", rec.Code)
	}

	// No subdomain -> 400.
	req = httptest.NewRequest(http.MethodGet, "http://localhost/content", nil)
	if rec := serve(t, cfg, req, okHandler); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing subdomain: got %d, want 400", rec.Code)
	}
}

func TestByKey(t *testing.T) {
	db := openDB(t)
	db.Create(&Tenant{Name: "Acme", UUID: "uuid-1"})
	cfg := &Config{Method: TenantByKey, ContextKey: "tenant_id", DB: db}

	// Set the context key before the middleware runs.
	setKey := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("tenant_id", "uuid-1")
			return next(c)
		}
	}

	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/content", nil)
	c := e.NewContext(req, rec)
	if err := setKey(GormInjector(cfg)(okHandler))(c); err != nil {
		e.HTTPErrorHandler(err, c)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("valid key: got %d, want 200", rec.Code)
	}

	// Missing context key -> 400.
	req = httptest.NewRequest(http.MethodGet, "/content", nil)
	if rec := serve(t, cfg, req, okHandler); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing key: got %d, want 400", rec.Code)
	}
}

func TestInvalidMethod(t *testing.T) {
	db := openDB(t)
	cfg := &Config{Method: Method(99), DB: db}
	req := httptest.NewRequest(http.MethodGet, "http://acme.tenant.lvh.me/content", nil)
	if rec := serve(t, cfg, req, okHandler); rec.Code != http.StatusInternalServerError {
		t.Fatalf("invalid method: got %d, want 500", rec.Code)
	}
}

func TestScopedQueriesAndCreate(t *testing.T) {
	db := openDB(t)
	acme := Tenant{Name: "Acme", SubDomain: "acme"}
	globex := Tenant{Name: "Globex", SubDomain: "globex"}
	db.Create(&acme)
	db.Create(&globex)
	db.Create(&Post{Title: "acme-post", TenantID: acme.ID})
	db.Create(&Post{Title: "globex-post", TenantID: globex.ID})

	cfg := &Config{Method: TenantByDomain, DomainBase: ".tenant.lvh.me", DB: db}

	// Handler reads posts via the scoped DB and creates a new one.
	handler := func(c echo.Context) error {
		if tn := CurrentTenant(c); tn == nil || tn.Name != "Acme" {
			t.Errorf("CurrentTenant = %+v, want Acme", tn)
		}
		var posts []Post
		if err := DB(c).Find(&posts).Error; err != nil {
			return err
		}
		if len(posts) != 1 || posts[0].Title != "acme-post" {
			t.Errorf("scoped read = %+v, want only acme-post", posts)
		}
		return DB(c).Create(&Post{Title: "acme-new"}).Error // tenant_id auto-set
	}

	req := httptest.NewRequest(http.MethodGet, "http://acme.tenant.lvh.me/content", nil)
	if rec := serve(t, cfg, req, handler); rec.Code != http.StatusOK {
		t.Fatalf("scoped handler: got %d, want 200", rec.Code)
	}

	// The created post must belong to Acme, and Acme must now have 2 posts.
	var created Post
	if err := db.Where("title = ?", "acme-new").First(&created).Error; err != nil {
		t.Fatalf("find created: %v", err)
	}
	if created.TenantID != acme.ID {
		t.Fatalf("created.TenantID = %d, want %d", created.TenantID, acme.ID)
	}

	var acmeCount, globexCount int64
	db.Model(&Post{}).Where("tenant_id = ?", acme.ID).Count(&acmeCount)
	db.Model(&Post{}).Where("tenant_id = ?", globex.ID).Count(&globexCount)
	if acmeCount != 2 || globexCount != 1 {
		t.Fatalf("counts acme=%d globex=%d, want 2 and 1", acmeCount, globexCount)
	}
}

func TestUnscopedTableNotFiltered(t *testing.T) {
	// The tenants table itself has no tenant_id column, so it must never be
	// filtered even when a tenant is active.
	db := openDB(t)
	db.Create(&Tenant{Name: "Acme", SubDomain: "acme"})
	db.Create(&Tenant{Name: "Globex", SubDomain: "globex"})
	cfg := &Config{Method: TenantByDomain, DomainBase: ".tenant.lvh.me", DB: db}

	handler := func(c echo.Context) error {
		var all []Tenant
		if err := DB(c).Find(&all).Error; err != nil {
			return err
		}
		if len(all) != 2 {
			t.Errorf("tenants visible = %d, want 2 (unscoped)", len(all))
		}
		return c.String(http.StatusOK, "ok")
	}

	req := httptest.NewRequest(http.MethodGet, "http://acme.tenant.lvh.me/content", nil)
	if rec := serve(t, cfg, req, handler); rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
}
