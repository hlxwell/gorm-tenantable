package tenantable

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/labstack/echo"
	"gorm.io/gorm"
)

const (
	// GormDBKey is the echo.Context key under which the tenant-scoped *gorm.DB
	// is stored. Retrieve it with DB(c).
	GormDBKey = "GORM_DB"
	// TenantContextKey is the echo.Context key under which the resolved
	// *Tenant is stored. Retrieve it with CurrentTenant(c).
	TenantContextKey = "TENANT"

	// Response messages.
	WrongSubdomain  = "Missing Tenant Subdomain."
	MissingTenantID = "TenantID is missing."
	TenantNotExists = "The tenant you are trying to access does not exist."
)

// Sentinel errors returned by resolveTenant and mapped to HTTP responses.
var (
	errMissingSubdomain = errors.New(WrongSubdomain)
	errMissingTenantID  = errors.New(MissingTenantID)
	errTenantNotFound   = errors.New(TenantNotExists)
	errInvalidMethod    = errors.New("tenantable: invalid Config.Method")
)

// GormInjector returns an Echo middleware that resolves the tenant for the
// current request and injects a tenant-scoped *gorm.DB (and the resolved
// *Tenant) into the echo.Context.
//
// It panics if Config or Config.DB is nil, as these are programmer errors that
// should surface at start-up rather than per request.
func GormInjector(config *Config) echo.MiddlewareFunc {
	if config == nil || config.DB == nil {
		panic("tenantable: Config.DB is required")
	}

	if config.AutoMigrate {
		if err := config.DB.AutoMigrate(&Tenant{}); err != nil {
			panic(fmt.Errorf("tenantable: auto migrate tenant: %w", err))
		}
	}

	// Register the scoping plugin once per connection using the standard
	// GORM plugin mechanism.
	if _, ok := config.DB.Config.Plugins[pluginName]; !ok {
		if err := config.DB.Use(New(WithColumn(config.tenantColumn()))); err != nil {
			panic(fmt.Errorf("tenantable: register plugin: %w", err))
		}
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			tenant, err := resolveTenant(c, config)
			if err != nil {
				return respondError(c, err)
			}

			ctx := WithTenant(c.Request().Context(), tenant.ID)
			c.Set(GormDBKey, config.DB.WithContext(ctx))
			c.Set(TenantContextKey, &tenant)
			return next(c)
		}
	}
}

// DB returns the tenant-scoped *gorm.DB previously injected by GormInjector, or
// nil if the middleware has not run.
func DB(c echo.Context) *gorm.DB {
	db, _ := c.Get(GormDBKey).(*gorm.DB)
	return db
}

// CurrentTenant returns the tenant resolved for the current request, or nil if
// the middleware has not run.
func CurrentTenant(c echo.Context) *Tenant {
	t, _ := c.Get(TenantContextKey).(*Tenant)
	return t
}

// resolveTenant looks up the tenant for the request according to cfg.Method.
func resolveTenant(c echo.Context, cfg *Config) (Tenant, error) {
	var tenant Tenant

	switch cfg.Method {
	case TenantByDomain:
		sub, ok := subdomain(c.Request().Host, cfg.DomainBase)
		if !ok {
			return tenant, errMissingSubdomain
		}
		return tenant, lookup(cfg.DB.Where("sub_domain = ?", sub).First(&tenant))
	case TenantByKey:
		id := c.Get(cfg.ContextKey)
		if id == nil {
			return tenant, errMissingTenantID
		}
		return tenant, lookup(cfg.DB.Where("uuid = ?", id).First(&tenant))
	default:
		return tenant, errInvalidMethod
	}
}

// lookup normalises a tenant lookup result into a sentinel error.
func lookup(tx *gorm.DB) error {
	if errors.Is(tx.Error, gorm.ErrRecordNotFound) {
		return errTenantNotFound
	}
	return tx.Error
}

// respondError maps a resolveTenant error to an HTTP response.
func respondError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, errMissingSubdomain):
		return c.String(http.StatusBadRequest, WrongSubdomain)
	case errors.Is(err, errMissingTenantID):
		return c.String(http.StatusBadRequest, MissingTenantID)
	case errors.Is(err, errTenantNotFound):
		return c.String(http.StatusUnauthorized, TenantNotExists)
	default:
		c.Logger().Error(err)
		return c.String(http.StatusInternalServerError, "Some error happened during tenant checking.")
	}
}

// subdomain extracts the tenant label from host. When base is set, the label
// immediately preceding base is returned; otherwise the first label of host is
// used. The boolean is false when no tenant label can be determined.
func subdomain(host, base string) (string, bool) {
	if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}

	if base != "" {
		if !strings.HasSuffix(host, base) {
			return "", false
		}
		sub := strings.Trim(strings.TrimSuffix(host, base), ".")
		if sub == "" {
			return "", false
		}
		if i := strings.LastIndexByte(sub, '.'); i >= 0 {
			sub = sub[i+1:]
		}
		return sub, true
	}

	i := strings.IndexByte(host, '.')
	if i <= 0 {
		return "", false
	}
	return host[:i], true
}
