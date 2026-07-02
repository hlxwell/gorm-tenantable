package tenantable

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// pluginName is the unique name under which the Plugin is registered with GORM.
const pluginName = "tenantable"

// tenantIDKey is the private context key under which the current tenant
// identifier is carried on a scoped *gorm.DB.
type tenantIDKey struct{}

// WithTenant returns a copy of ctx carrying tenantID. Combine it with
// (*gorm.DB).WithContext to obtain a tenant-scoped DB:
//
//	scoped := db.WithContext(tenantable.WithTenant(ctx, tenantID))
//
// tenantID is compared against, and written to, the tenant column of every
// tenant-owned model (typically the tenant's primary key).
func WithTenant(ctx context.Context, tenantID interface{}) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, tenantIDKey{}, tenantID)
}

// TenantFromContext returns the tenant identifier carried by ctx, if any.
func TenantFromContext(ctx context.Context) (interface{}, bool) {
	if ctx == nil {
		return nil, false
	}
	v := ctx.Value(tenantIDKey{})
	return v, v != nil
}

// Scoped is a convenience wrapper that returns db scoped to tenantID. It is
// shorthand for db.WithContext(WithTenant(db's context, tenantID)).
func Scoped(db *gorm.DB, tenantID interface{}) *gorm.DB {
	ctx := context.Background()
	if db.Statement != nil && db.Statement.Context != nil {
		ctx = db.Statement.Context
	}
	return db.WithContext(WithTenant(ctx, tenantID))
}

// Option configures a Plugin.
type Option func(*Plugin)

// WithColumn overrides the tenant foreign-key column used to scope tenant-owned
// models. The default is DefaultTenantColumn ("tenant_id").
func WithColumn(column string) Option {
	return func(p *Plugin) {
		if column != "" {
			p.column = column
		}
	}
}

// Plugin is a standard GORM plugin (it implements gorm.Plugin) that
// transparently scopes every query, update, delete and create to the tenant
// carried by the statement context (see WithTenant). Models that do not have
// the configured tenant column are left untouched, which keeps the plugin safe
// to register on a shared connection alongside global/shared tables.
//
// Register it with the standard GORM mechanism:
//
//	db.Use(tenantable.New())
type Plugin struct {
	column string
}

// New creates a Plugin. Without options it scopes on DefaultTenantColumn.
func New(opts ...Option) *Plugin {
	p := &Plugin{column: DefaultTenantColumn}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name implements gorm.Plugin.
func (p *Plugin) Name() string { return pluginName }

// Initialize implements gorm.Plugin by registering the scoping callbacks.
func (p *Plugin) Initialize(db *gorm.DB) error {
	if err := db.Callback().Query().Before("gorm:query").Register(pluginName+":query", p.filter); err != nil {
		return err
	}
	if err := db.Callback().Row().Before("gorm:row").Register(pluginName+":row", p.filter); err != nil {
		return err
	}
	if err := db.Callback().Update().Before("gorm:update").Register(pluginName+":update", p.filter); err != nil {
		return err
	}
	if err := db.Callback().Delete().Before("gorm:delete").Register(pluginName+":delete", p.filter); err != nil {
		return err
	}
	return db.Callback().Create().Before("gorm:create").Register(pluginName+":create", p.assign)
}

// field returns the tenant column DB name for the statement's model, if present.
func (p *Plugin) field(db *gorm.DB) (string, bool) {
	if db.Statement.Schema == nil {
		return "", false
	}
	f := db.Statement.Schema.LookUpField(p.column)
	if f == nil {
		return "", false
	}
	return f.DBName, true
}

// filter adds a "tenant_column = ?" condition to read/update/delete statements.
func (p *Plugin) filter(db *gorm.DB) {
	column, ok := p.field(db)
	if !ok {
		return
	}
	id, ok := TenantFromContext(db.Statement.Context)
	if !ok {
		return
	}
	db.Statement.AddClause(clause.Where{Exprs: []clause.Expression{
		clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: column}, Value: id},
	}})
}

// assign fills the tenant column on records being created.
func (p *Plugin) assign(db *gorm.DB) {
	column, ok := p.field(db)
	if !ok {
		return
	}
	id, ok := TenantFromContext(db.Statement.Context)
	if !ok {
		return
	}
	db.Statement.SetColumn(column, id)
}
