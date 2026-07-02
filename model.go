package tenantable

import (
	"gorm.io/gorm"
)

// Tenant is the model describing a single tenant. Tenants are resolved either
// by SubDomain (Method TenantByDomain) or by UUID (Method TenantByKey).
type Tenant struct {
	gorm.Model
	Name      string
	UUID      string `gorm:"index"`
	SubDomain string `gorm:"index"`
}
