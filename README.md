# GORM Tenantable

`gorm-tenantable` is a **standard [GORM](https://gorm.io/) plugin** that adds
transparent, row-level multi-tenancy to your models, plus an optional
[Echo](https://echo.labstack.com/) middleware that resolves the current tenant
from each request.

Once installed, every query, update, delete and create against a *tenant-owned*
model is automatically scoped to the current tenant — you never write
`WHERE tenant_id = ?` by hand again, and you can't forget it.

## Contents

- [How it works](#how-it-works)
- [Installation](#installation)
- [Tutorial 1 — Use it as a standard GORM plugin](#tutorial-1--use-it-as-a-standard-gorm-plugin)
- [Tutorial 2 — Use it with Echo](#tutorial-2--use-it-with-echo)
- [Configuration reference](#configuration-reference)
- [Caveats & FAQ](#caveats--faq)
- [Testing](#testing)

## How it works

The plugin implements GORM's standard [`Plugin`](https://gorm.io/docs/write_plugins.html)
interface (`Name()` + `Initialize()`), and in `Initialize` it registers GORM
callbacks:

- **Query / Row / Update / Delete** — adds `WHERE <tenant_column> = ?` to the
  statement.
- **Create** — sets `<tenant_column>` on the new record.

The current tenant is carried on the query's `context.Context` (set via
`tenantable.WithTenant`). Crucially, the callbacks only act on models that
actually have the tenant column, so shared/global tables (like the `tenants`
table itself) are never filtered. This makes the plugin safe to register on a
single, shared `*gorm.DB`.

```
db.Use(tenantable.New())          // register once
scoped := tenantable.Scoped(db, tenantID)   // per request/tenant
scoped.Find(&posts)               // => SELECT * FROM posts WHERE tenant_id = ?
```

## Installation

```bash
go get github.com/hlxwell/gorm-tenantable
```

```go
import tenantable "github.com/hlxwell/gorm-tenantable"
```

## Tutorial 1 — Use it as a standard GORM plugin

This path has no Echo dependency; it works with plain GORM.

### 1. Define tenant-owned models

A model is "tenant-owned" simply by having a tenant foreign-key column. The
default column is `tenant_id`, which GORM derives from a `TenantID` field:

```go
type Post struct {
    gorm.Model
    Title    string
    TenantID uint // <- makes Post tenant-owned
}
```

Models without that column (lookup tables, the tenant table, etc.) are left
untouched.

### 2. Register the plugin (once)

```go
db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
if err != nil {
    log.Fatal(err)
}
db.AutoMigrate(&Post{})

// Standard GORM plugin registration.
if err := db.Use(tenantable.New()); err != nil {
    log.Fatal(err)
}
```

Use a different column with the `WithColumn` option:

```go
db.Use(tenantable.New(tenantable.WithColumn("account_id")))
```

### 3. Scope operations to a tenant

Obtain a scoped `*gorm.DB` with `tenantable.Scoped` (or, equivalently,
`db.WithContext(tenantable.WithTenant(ctx, tenantID))`), then use it like any
GORM handle:

```go
tenantID := uint(42)
tx := tenantable.Scoped(db, tenantID)

// CREATE — tenant_id is set for you.
tx.Create(&Post{Title: "Hello"})

// READ — only tenant 42's posts.
var posts []Post
tx.Find(&posts)

// UPDATE / DELETE — also constrained to tenant 42.
tx.Model(&Post{}).Where("title = ?", "Hello").Update("title", "Hi")
tx.Where("title = ?", "Hi").Delete(&Post{})

// The raw, unscoped db still sees every tenant's rows.
var all []Post
db.Find(&all)
```

Passing the tenant through a `context.Context` (e.g. one derived from an
incoming request) works too and composes with cancellation/deadlines:

```go
ctx := tenantable.WithTenant(r.Context(), tenantID)
db.WithContext(ctx).Find(&posts)
```

## Tutorial 2 — Use it with Echo

The `GormInjector` middleware resolves the tenant per request, registers the
plugin for you, and injects a ready-to-use scoped `*gorm.DB` and the resolved
`*Tenant` into the `echo.Context`.

### Resolve the tenant by subdomain

```go
e := echo.New()

e.Use(tenantable.GormInjector(&tenantable.Config{
    Method:      tenantable.TenantByDomain,
    DomainBase:  ".tenant.example.com", // acme.tenant.example.com -> "acme"
    DB:          db,
    AutoMigrate: true,                  // migrate the Tenant model on start
}))

e.GET("/posts", func(c echo.Context) error {
    var posts []Post
    if err := tenantable.DB(c).Find(&posts).Error; err != nil {
        return err
    }
    return c.JSON(http.StatusOK, echo.Map{
        "tenant": tenantable.CurrentTenant(c).Name,
        "posts":  posts,
    })
})
```

The tenant is looked up by `Tenant.SubDomain`. Requests whose host has no tenant
label return `400`; an unknown tenant returns `401`.

### Resolve the tenant by a context key

If an upstream middleware already knows the tenant (e.g. from a JWT claim), store
its UUID on the `echo.Context` and let the middleware match it against
`Tenant.UUID`:

```go
// upstream middleware:
c.Set("tenant_id", claims.TenantUUID)

// tenantable:
e.Use(tenantable.GormInjector(&tenantable.Config{
    Method:     tenantable.TenantByKey,
    ContextKey: "tenant_id",
    DB:         db,
}))
```

### Reading the injected values

```go
db := tenantable.DB(c)            // *gorm.DB, already tenant-scoped
tenant := tenantable.CurrentTenant(c) // *tenantable.Tenant
```

## Configuration reference

### Plugin (`tenantable.New`)

| Option              | Description                                | Default      |
| ------------------- | ------------------------------------------ | ------------ |
| `WithColumn(name)`  | Tenant foreign-key column to scope on      | `tenant_id`  |

Context helpers:

- `WithTenant(ctx, id) context.Context` — carry a tenant on a context.
- `TenantFromContext(ctx) (interface{}, bool)` — read it back.
- `Scoped(db, id) *gorm.DB` — shorthand for a tenant-scoped handle.

### Echo middleware (`tenantable.Config`)

| Field          | Description                                                                  | Default          |
| -------------- | ---------------------------------------------------------------------------- | ---------------- |
| `Method`       | `TenantByDomain` or `TenantByKey`                                            | `TenantByDomain` |
| `DomainBase`   | Shared base domain; the label before it is the tenant (TenantByDomain only)  | first host label |
| `ContextKey`   | `echo.Context` key holding the tenant UUID (TenantByKey only)                | —                |
| `DB`           | Root `*gorm.DB` (required)                                                    | —                |
| `TenantColumn` | Foreign-key column used to scope tenant-owned models                         | `tenant_id`      |
| `AutoMigrate`  | Migrate the `Tenant` model when the middleware is built                      | `false`          |

The built-in `Tenant` model:

```go
type Tenant struct {
    gorm.Model
    Name      string
    UUID      string `gorm:"index"`
    SubDomain string `gorm:"index"`
}
```

## Caveats & FAQ

- **You must use the scoped handle.** Queries run on the raw `db` (not
  `Scoped(...)` / `DB(c)`) are intentionally not filtered.
- **Only models with the tenant column are scoped.** This is by design so shared
  tables keep working. Make sure your tenant-owned models have the column.
- **Raw SQL is not scoped.** `db.Raw(...)` / `db.Exec(...)` bypass the callbacks;
  add the tenant condition yourself.
- **One tenant column per connection.** The column is fixed when the plugin is
  registered on a given `*gorm.DB`. Use separate connections if you need
  different columns.
- **Scope by a stable identifier.** The Echo middleware scopes by the tenant's
  primary key (`Tenant.ID`); ensure your foreign keys reference the same value.

## Testing

Unit tests use the SQLite driver and need CGO:

```bash
CGO_ENABLED=1 go test ./...
```

The `example/` app is a runnable Echo server (`go run example/example.go`,
serves `:1323`) that demonstrates end-to-end tenant isolation against MySQL —
edit the DB constants first.
