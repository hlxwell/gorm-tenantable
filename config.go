// Package tenantable provides multi-tenancy middleware for the Echo web
// framework backed by GORM.
//
// The GormInjector middleware resolves the tenant for the current request
// (either from the request subdomain or from a value stored in the
// echo.Context) and injects a tenant-scoped *gorm.DB into the context. Any
// model that has a tenant foreign-key column (default "tenant_id") is then
// automatically filtered by, and populated with, the current tenant.
package tenantable

import (
	"gorm.io/gorm"
)

// DefaultTenantColumn is the column used to scope tenant-owned models when
// Config.TenantColumn is left empty.
const DefaultTenantColumn = "tenant_id"

// Method selects how the tenant is resolved from an incoming request.
type Method uint

const (
	// TenantByDomain resolves the tenant from the request subdomain. It is the
	// zero value and therefore the default.
	TenantByDomain Method = iota
	// TenantByKey resolves the tenant from a value stored in the echo.Context
	// under Config.ContextKey, matched against Tenant.UUID.
	TenantByKey
)

// Config configures the GormInjector middleware.
type Config struct {
	// Method selects how the tenant is resolved. Defaults to TenantByDomain.
	Method Method

	// DomainBase is the shared base domain (for example ".tenant.example.com").
	// When set, the tenant label is the host label immediately preceding it.
	// When empty, the first label of the request host is used. Only relevant
	// when Method is TenantByDomain.
	DomainBase string

	// ContextKey is the echo.Context key that holds the tenant identifier,
	// matched against Tenant.UUID. Required when Method is TenantByKey.
	ContextKey string

	// DB is the root *gorm.DB used to look up tenants and to derive the
	// per-request tenant-scoped DB. Required.
	DB *gorm.DB

	// TenantColumn is the foreign-key column used to scope tenant-owned models.
	// Defaults to DefaultTenantColumn ("tenant_id").
	TenantColumn string

	// AutoMigrate, when true, migrates the Tenant model when the middleware is
	// constructed.
	AutoMigrate bool
}

// tenantColumn returns the configured tenant column, or the default.
func (c *Config) tenantColumn() string {
	if c.TenantColumn == "" {
		return DefaultTenantColumn
	}
	return c.TenantColumn
}
