# AGENTS.md

## Project overview

`gorm-tenantable` is a small Go library (module `github.com/hlxwell/gorm-tenantable`)
providing multi-tenancy middleware for the [Echo](https://echo.labstack.com/) web
framework. It injects a tenant-scoped [GORM](https://gorm.io/) DB object into the
`echo.Context` and resolves the current tenant either by request subdomain
(`TenantByDomain`) or by a context key (`TenantByKey`).

Core files: `config.go`, `middleware.go`, `model.go`. A runnable demo lives in
`example/example.go`.

## Common commands

- Fetch deps: `go mod download`
- Build everything: `go build ./...`
- Lint / static check: `go vet ./...`
- Tests: none currently exist in the repo (`go test ./...` is a no-op pass).
- Run the example server: `go run example/example.go` (serves on `:1323`).

## Cursor Cloud specific instructions

- Toolchain: Go is preinstalled (the update script runs `go mod download`). No Node/Python toolchains are used.
- The example app (`example/example.go`) requires a **MySQL-compatible database**. MariaDB is used in this environment. It is **not auto-started** — start it before running the example:
  - `sudo mariadbd --user=mysql --datadir=/var/lib/mysql > /tmp/mariadb.log 2>&1 &`
  - If `/var/lib/mysql` is empty, initialize first: `sudo mariadb-install-db --user=mysql --datadir=/var/lib/mysql`
- The example hardcodes DB connection `root` / empty password over TCP at `localhost:3306`, database `gorm_by_example`. This environment is already configured so `root` can connect over TCP (`127.0.0.1`) with an empty password (via `mysql_native_password`), and the `gorm_by_example` database exists. If starting from a fresh DB, recreate with:
  - `sudo mariadb -e "CREATE DATABASE IF NOT EXISTS gorm_by_example CHARACTER SET utf8; ALTER USER 'root'@'localhost' IDENTIFIED VIA mysql_native_password USING ''; CREATE USER IF NOT EXISTS 'root'@'127.0.0.1' IDENTIFIED VIA mysql_native_password USING ''; GRANT ALL PRIVILEGES ON *.* TO 'root'@'127.0.0.1' WITH GRANT OPTION; FLUSH PRIVILEGES;"`
- The example runs `AutoMigrate(&Tenant{})` on startup, creating the `tenants` table automatically.
- The example uses `TenantByDomain` with `DomainBase = ".tenant.lvh.me"`, so `/content` resolves the tenant from the label preceding that base domain in the `Host` header, and returns the current tenant's `posts` as JSON via the tenant-scoped DB. To get a `200`, seed a matching tenant (and optionally a post) and send the subdomain via `Host`:
  - Seed tenant: `mysql -h 127.0.0.1 -u root gorm_by_example -e "INSERT INTO tenants (created_at, updated_at, name, uuid, sub_domain) VALUES (NOW(), NOW(), 'Acme Inc', 'E638D8DC-4C92-4B43-A9FD-FB32EF6369F6', 'acme');"`
  - Request: `curl -H "Host: acme.tenant.lvh.me" http://127.0.0.1:1323/content` → `200` with JSON `{"tenant":"Acme Inc","posts":[...]}`.
  - Unknown subdomain → `401`; host with no subdomain label → `400`.
- Running unit tests: `CGO_ENABLED=1 go test ./...`. Tests use the SQLite driver (`gorm.io/driver/sqlite`), which needs CGO/gcc (both preinstalled); no external database is required for tests.
