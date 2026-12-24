package main

import (
	"net/http"
	"time"

	"github.com/addis-eats/addis-eats-capstone/internal/auth"
	"github.com/addis-eats/addis-eats-capstone/internal/stream"
	"github.com/coder/websocket"
)

// issueStreamTicket issues a 30-second single-use ticket for WebSocket upgrade.
// @Summary      Issue WebSocket stream ticket
// @Tags         stream
// @Produce      json
// @Security     bearerAuth
// @Success      200  {object}  StreamTicketResponse
// @Failure      401  {object}  ErrorResponse
// @Router       /stream/ticket [post]
func (app *application) issueStreamTicket(w http.ResponseWriter, r *http.Request) {
	claims, ok := claimsFrom(r.Context())
	if !ok {
		app.unauthorized(w, r, "")
		return
	}
	ticket, err := app.tickets.Issue(r.Context(), claims.Sub, claims.Role, time.Now().UTC())
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	if err := app.writeJSON(w, http.StatusOK, envelope{
		"data": map[string]any{
			"ticket":     ticket,
			"expires_in": int(stream.TicketTTL.Seconds()),
		},
	}, nil); err != nil {
		app.serverError(w, r, err)
	}
}

// streamOrder upgrades to a WebSocket for live order status updates.
// @Summary      Stream order status
// @Tags         stream
// @Param        id      path   string  true  "Order ID"
// @Param        ticket  query  string  true  "Single-use stream ticket"
// @Success      101     {string}  string  "Switching Protocols"
// @Failure      401     {object}  ErrorResponse
// @Failure      404     {object}  ErrorResponse
// @Router       /orders/{id}/stream [get]
func (app *application) streamOrder(w http.ResponseWriter, r *http.Request) {
	plain := r.URL.Query().Get("ticket")
	if plain == "" {
		app.unauthorized(w, r, "missing stream ticket")
		return
	}

	rec, err := app.tickets.Consume(r.Context(), plain, time.Now().UTC())
	if err != nil {
		app.unauthorized(w, r, "invalid or expired stream ticket")
		return
	}

	o, err := app.orders.ByID(r.Context(), r.PathValue("id"))
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if !app.canViewOrder(auth.Claims{Sub: rec.UserID, Role: rec.Role}, o) {
		app.notFound(w, r, "")
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: app.cfg.AllowedOrigins,
	})
	if err != nil {
		return
	}
	if app.metrics != nil {
		app.metrics.IncOpenConnections()
		defer app.metrics.DecOpenConnections()
	}

	app.hub.ServeConn(r.Context(), o.ID, rec.UserID, conn)
}
