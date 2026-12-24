# Addis Eats API — Go Backend Capstone

Addis Eats is a food-delivery REST API for Addis Ababa built in Go (Module 4 Capstone, Days 71–75). It serves customers, couriers, restaurants, and operators with clean layered architecture, integer santim pricing, strict order lifecycle transitions, JWT + single-use refresh token rotation, object-level BOLA protection (`404`), dish image uploads, async notifications, WebSocket live order streams, and AI-backed complaint triage.

## 1. Quick Start

```powershell
$env:JWT_SECRET = -join ((1..32) | ForEach-Object { "{0:x2}" -f (Get-Random -Maximum 256) })
$env:ALLOWED_ORIGINS = "http://localhost:3000"
$env:SEED_USER_PASSWORD = "addis-eats-demo-pass"
go run ./cmd/api
```

Check readiness at `http://localhost:8080/v1/healthcheck` and Swagger UI at `http://localhost:8080/swagger/index.html`.

Seeded development accounts (password = `SEED_USER_PASSWORD`):
- Customer: `0911223344` (`u-almaz`), `0922334455` (`u-abebe`)
- Courier: `0933445566` (`u-dawit`)
- Restaurant: `0944556677` (`u-kategna`), `0955667788` (`u-yod`)
- Operator: `0966778899` (`u-operator`)

## 2. Configuration

See [.env.example](.env.example). `JWT_SECRET` (minimum 16 chars) and `ALLOWED_ORIGINS` (comma-separated, `*` rejected) are required at startup.

## 3. Documentation & Contract

- Design Document: [docs/design.md](docs/design.md)
- OpenAPI / Swagger: [docs/swagger.json](docs/swagger.json), [docs/swagger.yaml](docs/swagger.yaml)
- Postman Collection: [postman/addis-eats.json](postman/addis-eats.json) & [postman/local.json](postman/local.json)

## 4. Verification

```bash
go test -v -race ./...
bash ./scripts/audit.sh
```
