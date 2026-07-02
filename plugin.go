package tenantable

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// tenantIDKey is the private context key under which the current tenant's
// primary key is stored on a scoped *gorm.DB.
type tenantIDKey struct{}

// scoper is a GORM plugin that transparently scopes every query, update,
// delete and create to the tenant carried by the statement context. Models
// that do not have the configured tenant column are left untouched, which keeps
// the plugin safe to register on a shared connection.
type scoper struct {
	column string
}

// pluginName is the unique name under which the scoper plugin is registered.
const pluginName = "tenantable:scoper"

// Name implements gorm.Plugin.
func (s *scoper) Name() string { return pluginName }

// Initialize implements gorm.Plugin by registering the scoping callbacks.
func (s *scoper) Initialize(db *gorm.DB) error {
	if err := db.Callback().Query().Before("gorm:query").Register(pluginName+":query", s.filter); err != nil {
		return err
	}
	if err := db.Callback().Row().Before("gorm:row").Register(pluginName+":row", s.filter); err != nil {
		return err
	}
	if err := db.Callback().Update().Before("gorm:update").Register(pluginName+":update", s.filter); err != nil {
		return err
	}
	if err := db.Callback().Delete().Before("gorm:delete").Register(pluginName+":delete", s.filter); err != nil {
		return err
	}
	return db.Callback().Create().Before("gorm:create").Register(pluginName+":create", s.assign)
}

// tenantID returns the tenant primary key carried by the statement context.
func (s *scoper) tenantID(db *gorm.DB) (interface{}, bool) {
	if db.Statement.Context == nil {
		return nil, false
	}
	v := db.Statement.Context.Value(tenantIDKey{})
	return v, v != nil
}

// field returns the tenant column field for the statement's model, if any.
func (s *scoper) field(db *gorm.DB) (string, bool) {
	if db.Statement.Schema == nil {
		return "", false
	}
	f := db.Statement.Schema.LookUpField(s.column)
	if f == nil {
		return "", false
	}
	return f.DBName, true
}

// filter adds a "tenant_column = ?" condition to read/update/delete statements.
func (s *scoper) filter(db *gorm.DB) {
	column, ok := s.field(db)
	if !ok {
		return
	}
	id, ok := s.tenantID(db)
	if !ok {
		return
	}
	db.Statement.AddClause(clause.Where{Exprs: []clause.Expression{
		clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: column}, Value: id},
	}})
}

// assign fills the tenant column on records being created.
func (s *scoper) assign(db *gorm.DB) {
	column, ok := s.field(db)
	if !ok {
		return
	}
	id, ok := s.tenantID(db)
	if !ok {
		return
	}
	db.Statement.SetColumn(column, id)
}
