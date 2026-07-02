# GORM Tenantable

`gorm-tenantable` solves the multi-tenancy requirement for [Echo](https://echo.labstack.com/)
based projects backed by [GORM](https://gorm.io/).

## Features

- Injects a **tenant-scoped** `*gorm.DB` into the `echo.Context`. Any model that
  has a tenant foreign-key column (default `tenant_id`) is automatically filtered
  by, and populated with, the current tenant.
- Resolves the current tenant either from the request **subdomain** or from a
  value stored in the `echo.Context`.

## How it works

The `GormInjector` middleware:

1. Resolves the `Tenant` for the request (`TenantByDomain` or `TenantByKey`).
2. Registers a GORM plugin (once per connection) that transparently adds
   `WHERE tenant_id = ?` to reads/updates/deletes and sets `tenant_id` on
   creates — but only for models that actually have that column, so shared
   tables (like `tenants`) are never filtered.
3. Stores the scoped `*gorm.DB` and the resolved `*Tenant` on the context.

## How to use

### Add the middleware

```go
e.Use(tenantable.GormInjector(&tenantable.Config{
  Method:      tenantable.TenantByDomain, // or tenantable.TenantByKey
  DomainBase:  ".tenant.example.com",     // used with TenantByDomain
  DB:          Conn,
  AutoMigrate: true,                      // migrate the Tenant model on start
}))
```

Resolve by a context value instead of the subdomain:

```go
e.Use(tenantable.GormInjector(&tenantable.Config{
  Method:     tenantable.TenantByKey,
  ContextKey: "tenant_id", // echo.Context key holding the tenant's UUID
  DB:         Conn,
}))
```

### Use the scoped DB in handlers

```go
e.GET("/posts", func(c echo.Context) error {
  var posts []Post            // Post has a TenantID column
  tenantable.DB(c).Find(&posts) // only the current tenant's posts
  return c.JSON(http.StatusOK, echo.Map{
    "tenant": tenantable.CurrentTenant(c).Name,
    "posts":  posts,
  })
})
```

## Config

| Field          | Description                                                                 | Default        |
| -------------- | --------------------------------------------------------------------------- | -------------- |
| `Method`       | `TenantByDomain` or `TenantByKey`                                            | `TenantByDomain` |
| `DomainBase`   | Shared base domain; the label before it is the tenant (TenantByDomain only) | first host label |
| `ContextKey`   | `echo.Context` key holding the tenant UUID (TenantByKey only)               | —              |
| `DB`           | Root `*gorm.DB` (required)                                                   | —              |
| `TenantColumn` | Foreign-key column used to scope tenant-owned models                        | `tenant_id`    |
| `AutoMigrate`  | Migrate the `Tenant` model when the middleware is built                     | `false`        |

## Example

Run `go run example/example.go` to try it (edit the database config first). It
serves `GET /content` on `:1323`, returning the current tenant's posts.
