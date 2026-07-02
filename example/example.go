package main

import (
	"fmt"
	"net/http"

	tenantable "github.com/hlxwell/gorm-tenantable"
	"github.com/labstack/echo"
	"github.com/labstack/echo/middleware"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const (
	DBUser     = "root"
	DBPassword = ""
	DBAddress  = "localhost"
	DBPort     = "3306"
	DBName     = "gorm_by_example"
)

// Post is a tenant-owned model: because it has a TenantID column it is
// automatically scoped to the current tenant by the middleware.
type Post struct {
	gorm.Model
	Title    string
	TenantID uint
}

var Conn *gorm.DB

func init() {
	setupConn()
}

func main() {
	e := echo.New()
	e.Use(middleware.Logger())

	e.Use(tenantable.GormInjector(&tenantable.Config{
		Method:      tenantable.TenantByDomain,
		DomainBase:  ".tenant.lvh.me",
		DB:          Conn,
		AutoMigrate: true,
	}))

	// Uses the tenant-scoped DB: only the current tenant's posts are returned.
	e.GET("/content", func(c echo.Context) error {
		var posts []Post
		if err := tenantable.DB(c).Find(&posts).Error; err != nil {
			return c.String(http.StatusInternalServerError, err.Error())
		}
		return c.JSON(http.StatusOK, echo.Map{
			"tenant": tenantable.CurrentTenant(c).Name,
			"posts":  posts,
		})
	})

	e.Logger.Fatal(e.Start(":1323"))
}

// Helper Methods ============================

func setupConn() {
	dsn := fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?charset=utf8&parseTime=true&loc=Local",
		DBUser, DBPassword, DBAddress, DBPort, DBName,
	)

	var err error
	if Conn, err = gorm.Open(mysql.Open(dsn), &gorm.Config{}); err != nil {
		panic(err)
	}

	if err = Conn.AutoMigrate(&Post{}); err != nil {
		panic(err)
	}
}
