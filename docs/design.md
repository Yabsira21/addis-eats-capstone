# Addis Eats Go Backend Capstone — Design Document

> **Module 4 · Backend Track (Golang) · Days 71–75**

---

## 1. Scope

Addis Eats is a food-delivery REST API for Addis Ababa serving three primary roles: customers, couriers, and restaurants (plus an operator role for observability). Customers browse dishes, place orders with server-computed integer santim totals, watch live status updates, and file complaints; restaurants manage menus and dish images; couriers deliver assigned orders through a strict lifecycle.

**In scope:**
- Dish catalogue (public list/detail with filtering, sorting, and pagination; restaurant-owned create/edit with soft delete `is_available`)
- Ordering and server-side pricing (integer santim totals, unit price snapshot on `OrderItem`, Addis Ababa area delivery fees)
- Order lifecycle state machine (`pending`, `accepted`, `rejected`, `preparing`, `on_the_way`, `delivered`, `cancelled`)
- Authentication and authorisation (HS256 JWT, rotated hashed refresh tokens, role-scoped `GET /v1/orders`, `404` object-ownership policy)
- Dish image uploads (`POST /v1/dishes/{id}/image`, `GET /v1/dishes/{id}/image`, MIME sniffing, 5 MiB cap)
- Async order notifications (bounded worker pool + idempotent outbox + `LogNotifier`/SMTP)
- Live order status stream (`POST /v1/stream/ticket` + WebSocket `GET /v1/orders/{id}/stream`)
- Complaint triage (`POST /v1/complaints` behind an AI interface with offline `StubClient` and daily spend cap)

**Out of scope (deliberately):**
- **Payment processing (TeleBirr):** Monetary math and receipt components are modelled in integer santim, but no external payment gateway is called to avoid financial/compliance risk in a capstone.
- **A real database (PostgreSQL):** In-memory stores behind clean `Store` interfaces are used now; Module 5 swaps in PostgreSQL without changing handlers, policy, or tests.
- **Multi-instance deployment:** The WebSocket hub, rate limiter, outbox, and stores are per-process; distributed state belongs to Module 5/deployment.
- **Conversational support assistant:** A hallucinated answer about an order is unsafe; AI is strictly bounded to whitelisted complaint classification that degrades to `uncategorised`.

---

## 2. Users & Order Lifecycle

### 2.1 Roles

| Role | Persona | Needs to | Architectural Implication |
| :--- | :--- | :--- | :--- |
| **Customer** | Almaz | Browse dishes, place an order, watch live status, cancel while `pending`, submit complaints | Public catalogue, customer-only writes, `user_id`-scoped order list, transition rule |
| **Courier** | Dawit | See assigned orders, advance delivery status through `delivered` | `courier_id`-scoped order list, transition rule |
| **Restaurant** | Kategna | Manage own dishes & images, see orders for own menu, accept/reject/prepare | Dish ownership checks, `restaurant_id`-scoped order list, transition rule |
| **Operator** | SRE | Check readiness, inspect metrics, trace a request by `request_id` in structured logs | `GET /v1/healthcheck`, `GET /v1/metrics`, JSON `slog` with `request_id` |

Three roles share `GET /v1/orders`, each seeing a different slice of the same collection scoped strictly by JWT `role` and `sub` claims.

### 2.2 Order Status Transition Table

Any `(from, to, role)` tuple not listed below is refused with **`422 Unprocessable Entity`** (`error.fields.status`), never `403` (because no role has permission to make an illegal state move).

| From \ To | `pending` | `accepted` | `rejected` | `preparing` | `on_the_way` | `delivered` | `cancelled` |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| **`pending`** | — (422) | `restaurant` | `restaurant` | — (422) | — (422) | — (422) | `customer` |
| **`accepted`** | — (422) | — (422) | — (422) | `restaurant` | — (422) | — (422) | — (422) |
| **`rejected`** | — (422) | — (422) | — (422) | — (422) | — (422) | — (422) | — (422) |
| **`preparing`** | — (422) | — (422) | — (422) | — (422) | `courier` | — (422) | — (422) |
| **`on_the_way`** | — (422) | — (422) | — (422) | — (422) | — (422) | `courier` | — (422) |
| **`delivered`** | — (422) | — (422) | — (422) | — (422) | — (422) | — (422) | — (422) |
| **`cancelled`** | — (422) | — (422) | — (422) | — (422) | — (422) | — (422) | — (422) |

---

## 3. Endpoint Contract & Status Matrix

### 3.1 Endpoint Table

| Method & Path | Who | Purpose |
| :--- | :--- | :--- |
| `GET /v1/healthcheck` | public | Readiness, for the pipeline and the platform. |
| `GET /v1/metrics` | public | Operational counters (`requests_total`, `jobs_queued`, `jobs_failed`, `open_connections`, `ai_tokens_total`). |
| `POST /v1/auth/login` | public | Exchange phone & password for a token pair. |
| `POST /v1/auth/refresh` | public | Rotate a single-use refresh token for a new pair. |
| `GET /v1/dishes` | public | The catalogue, filtered, sorted, and paged. |
| `GET /v1/dishes/{id}` | public | One dish. |
| `GET /v1/dishes/{id}/image` | public | Serve uploaded dish image bytes with `nosniff`. |
| `POST /v1/dishes` | restaurant | Add a dish to its own menu. |
| `PATCH /v1/dishes/{id}` | restaurant | Edit its own dish (including `is_available` soft delete). |
| `POST /v1/dishes/{id}/image` | restaurant | Upload an image for its own dish. |
| `POST /v1/orders` | customer | Place an order. |
| `GET /v1/orders` | authed | Own orders, scoped by role. |
| `GET /v1/orders/{id}` | authed | One order, if it is yours (`404` otherwise). |
| `PATCH /v1/orders/{id}` | authed | A status transition, if permitted. |
| `POST /v1/complaints` | customer | A complaint on own order, classified in the background/AI stub. |
| `POST /v1/stream/ticket` | authed | Issue a 30s single-use WebSocket stream ticket. |
| `GET /v1/orders/{id}/stream` | authed (ticket) | Live order status over a WebSocket. |

### 3.2 Write Endpoint Specifications

#### `POST /v1/orders`
- **Auth:** `customer`
- **Request:** `{ "area": "Bole", "items": [{ "dish_id": "d-kategna-1", "quantity": 2 }] }`
- **Notes:** `user_id` comes from JWT `claims.Sub`, never the body. `unit_santim`, `subtotal_santim`, `delivery_santim`, `service_santim`, and `total_santim` are computed server-side.
- **Success:** `201 Created` `{ "data": { order } }` + `Location: /v1/orders/{id}`
- **Failures:** `400` malformed JSON / unknown field; `401` no/bad token; `403` courier or restaurant tried; `422` bad area, empty/duplicate items, quantity out of range, unknown/unavailable `dish_id`, multi-restaurant items (`fields` object); `429` rate limit (`Retry-After`); `500` store failure (no detail).

#### `PATCH /v1/orders/{id}`
- **Auth:** `authed` (`customer`, `courier`, `restaurant`)
- **Request:** `{ "status": "cancelled" }` (rejects all other fields)
- **Success:** `200 OK` `{ "data": { order } }`
- **Failures:** `400` malformed JSON / unknown field; `401` no/bad token; `404` missing or not yours (indistinguishable); `422` invalid status or illegal transition (`fields.status`); `429` rate limit; `500` store failure.

#### `POST /v1/dishes` & `PATCH /v1/dishes/{id}`
- **Auth:** `restaurant` (and `canModifyDish` on `PATCH`, returning `404` if owned by another restaurant)
- **Request (`POST`):** `{ "name": "Doro Wat", "price_santim": 24000, "is_fasting": false }`
- **Success:** `201 Created` + `Location` (`POST`), `200 OK` (`PATCH`)
- **Failures:** `400`, `401`, `403` (non-restaurant), `404` (`PATCH` missing/not owned), `422` (`price_santim <= 0`, `> 500000`, `% 25 != 0`, empty/long `name`), `429`, `500`.

#### `POST /v1/dishes/{id}/image`
- **Auth:** `restaurant` (owner, else `404`)
- **Request:** `multipart/form-data` (`image` file field, max `MAX_UPLOAD_BYTES` = 5 MiB, JPEG/PNG/WebP sniffed)
- **Success:** `200 OK` `{ "data": { dish } }`
- **Failures:** `400`, `401`, `403`, `404`, `422`, `429`, `500`.

#### `POST /v1/complaints`
- **Auth:** `customer` (must own `order_id`, else `404`)
- **Request:** `{ "order_id": "o-...", "text": "Food arrived cold" }`
- **Success:** `201 Created` `{ "data": { complaint } }` + `Location: /v1/complaints/{id}`
- **Failures:** `400`, `401`, `403`, `404`, `422`, `429`, `500`.

### 3.3 Status Matrix

| Code | Means | Decided by |
| :--- | :--- | :--- |
| `200` / `201` | It worked. `201` only when something was created (with `Location`). | Handler via `writeJSON` |
| `400` | Malformed request — bad JSON, unknown field, oversized body, bad query syntax. | Decoder / query helper |
| `401` | No identity. Missing, malformed, or expired token/credentials. | `requireAuth` / auth handlers |
| `403` | Wrong kind of user for this route. | `requireRole` |
| `404` | Not found, or not yours — indistinguishable. | Handler after policy check |
| `422` | Well-formed, and wrong. Includes validation errors and illegal transitions (`fields`). | Validator and domain |
| `429` | Too many requests (`Retry-After`). | `rateLimit` / `loginRateLimit` |
| `500` | Unexpected failure; opaque message with no stack trace. | `errors.go` / `recoverPanic` |

---

## 4. Data Model, Invariants & Store

### 4.1 Entities & Relationships

- `User`: `id, phone, role, password_hash`
- `Dish`: `id, restaurant_id, name, price_santim, is_fasting, is_available, image_key, image_type`
- `Order`: `id, user_id, courier_id?, restaurant_id, area, status, subtotal_santim, delivery_santim, service_santim, total_santim, items, created_at`
- `OrderItem`: `order_id, dish_id, quantity, unit_santim` (owned by `Order`; no `/v1/order-items` endpoint)
- `Complaint`: `id, order_id, user_id, text, category, created_at`
- `RefreshToken` & `StreamTicket`: `hash, user_id, expires_at` (auth/stream storage types)

### 4.2 Invariants

| Must always be true | Enforced by | Violation is |
| :--- | :--- | :--- |
| An order has at least one item. | Validator + `order.NewOrder` | `422` with `fields.items` |
| `total = subtotal + delivery + service`. | Domain (`order.NewOrder`) | Impossible — computed on construction |
| Money is a non-negative integer. | Go `int` type + validator | `422`, or compile error |
| A status change follows the transition table. | Domain (`order.CanTransition`) | `422` with `fields.status` |
| Only the owner may read or modify an order. | Policy (`cmd/api/policy.go`) | `404`, indistinguishable |
| A phone is a valid Ethiopian mobile. | Validator after normalising | `422` with `fields.phone` |
| An image key belongs to exactly one dish. | Upload handler | Old key deleted on replace |

### 4.3 Store Interface (Module 5 Ready)

All stores accept `context.Context`, take a `Filter` struct on `Page`, return `(items, total, error)`, and return domain errors (`ErrNotFound`), never database errors.

---

## 5. Architecture, Request Trace & NFRs

### 5.1 Layers

| Layer | Lives in | Knows about |
| :--- | :--- | :--- |
| **Transport** | `cmd/api` — routes, middleware, handlers | HTTP, JSON, status codes. Nothing about business rules. |
| **Policy** | `cmd/api/policy.go` | Claims and domain objects. Answers may-this-person. |
| **Domain** | `internal/order`, `internal/menu`, `internal/user`, `internal/delivery`, `internal/complaint`, `internal/validator` | Business rules. Knows nothing about HTTP. |
| **Store** | `Store` interfaces & `MemoryStore` | Persistence. Returns domain types and domain errors. |
| **Services** | `storage`, `upload`, `notify`, `ai`, `jobs`, `stream`, `metrics` | Outside world, each behind an interface. |

### 5.2 One Request, Traced: `PATCH /v1/orders/{id} { "status": "cancelled" }`

1. `recoverPanic`, `requestID`, `logRequest`, `secureHeaders`, `enableCORS`
2. `rateLimit` → `429` if exhausted
3. `requireAuth` → `401` if no valid token
4. Handler: `decodeJSON` + `Validate` → `400` or `422`
5. `orders.ByID` → `404` if missing
6. `policy.canModifyOrder(claims, order)` → `404` if not yours
7. `order.CanTransition(from, to, role)` → `422` if illegal
8. `orders.SetStatus` → `500` if it fails
9. `hub.BroadcastOrderStatus` (best effort, never blocks)
10. `pool.Submit(notify)` (best effort, may be refused if full)
11. `writeJSON` `200` `{ "data": order }`
12. `logRequest` emits one structured JSON line with `request_id`, `status`, and `duration_ms`

### 5.3 Non-Functional Requirements

| Property | Target | How it is checked |
| :--- | :--- | :--- |
| **Latency** | Reads under 50ms locally | Postman response-time assertion |
| **Throughput** | 200 requests, 20 concurrent, no 500s | Load sanity check |
| **Recovery** | A panic never kills the process | `recoverPanic` test + pool recovery test |
| **Shutdown** | Clean exit within 20 seconds | `scripts/shutdown_probe.sh` |
| **Security** | All 9 audit checks passing | `scripts/audit.sh` |
| **Observability** | One structured JSON line per request with `request_id` | Log inspection + `GET /v1/metrics` |

---

## 6. Three-Day Build Plan & MoSCoW

| Day | Build | Done when |
| :--- | :--- | :--- |
| **72** | Core resources: every Must endpoint, the transition table, the scoped list | `go test ./...` green; endpoint table implemented |
| **73** | Auth, security, and advanced features end to end | `audit.sh` passes; collection covers status matrix |
| **74** | Swagger, README, Postman, scripts, and final polish | Fresh clone runs from README; `make verify` green |
| **75** | Nothing. Review, walkthrough, and assessment | Reading, not typing |

- **Must:** Core REST API, order lifecycle & santim math, validation/error envelope, middleware/logging/metrics, JWT + refresh rotation, policy `404` BOLA defence, 9-check audit, image upload, async notifications, WebSocket stream, AI complaint triage stub, tests + Swagger + Postman + README.
- **Should:** Additional courier claim endpoints, background image resizing, second notification channel (SMS stub).
- **Will not:** TeleBirr payment calls, PostgreSQL database, multi-instance Redis pub/sub, conversational AI chatbot.
