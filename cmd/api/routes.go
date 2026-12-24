package main

import (
	"bufio"
	"fmt"
	"net"
	"net/http"

	_ "github.com/addis-eats/addis-eats-capstone/docs"
	"github.com/addis-eats/addis-eats-capstone/internal/user"
	httpSwagger "github.com/swaggo/http-swagger"
)

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	authed := func(h http.HandlerFunc) http.Handler {
		return app.requireAuth(http.HandlerFunc(h))
	}
	role := func(h http.HandlerFunc, rs ...user.Role) http.Handler {
		return app.requireAuth(app.requireRole(rs...)(http.HandlerFunc(h)))
	}

	// Public routes
	mux.HandleFunc("GET /v1/healthcheck", app.healthcheck)
	mux.HandleFunc("GET /v1/metrics", app.showMetrics)
	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)
	mux.Handle("POST /v1/auth/login", app.loginRateLimit(http.HandlerFunc(app.login)))
	mux.HandleFunc("POST /v1/auth/refresh", app.refresh)
	mux.HandleFunc("GET /v1/dishes", app.listDishes)
	mux.HandleFunc("GET /v1/dishes/{id}", app.showDish)
	mux.HandleFunc("GET /v1/dishes/{id}/image", app.showDishImage)

	// Ticket-authenticated WebSocket stream
	mux.HandleFunc("GET /v1/orders/{id}/stream", app.streamOrder)

	// Authenticated (any role; policy & transition rules enforced per handler)
	mux.Handle("GET /v1/orders", authed(app.listOrders))
	mux.Handle("GET /v1/orders/{id}", authed(app.showOrder))
	mux.Handle("PATCH /v1/orders/{id}", authed(app.updateOrder))
	mux.Handle("POST /v1/stream/ticket", authed(app.issueStreamTicket))

	// Role-restricted routes
	mux.Handle("POST /v1/dishes", role(app.createDish, user.RoleRestaurant))
	mux.Handle("PATCH /v1/dishes/{id}", role(app.updateDish, user.RoleRestaurant))
	mux.Handle("POST /v1/dishes/{id}/image", role(app.uploadDishImage, user.RoleRestaurant))
	mux.Handle("POST /v1/orders", role(app.createOrder, user.RoleCustomer))
	mux.Handle("POST /v1/complaints", role(app.createComplaint, user.RoleCustomer))

	handler := app.jsonMuxErrors(mux)

	return chain(handler,
		app.recoverPanic,
		app.requestID,
		app.logRequest,
		app.secureHeaders,
		app.enableCORS,
		app.rateLimit,
	)
}

func (app *application) jsonMuxErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mw := &muxErrorWriter{ResponseWriter: w}
		next.ServeHTTP(mw, r)
		if mw.intercepted == http.StatusNotFound {
			app.notFound(w, r, "the requested resource could not be found")
		} else if mw.intercepted == http.StatusMethodNotAllowed {
			app.methodNotAllowed(w, r)
		}
	})
}

type muxErrorWriter struct {
	http.ResponseWriter
	wroteHeader bool
	intercepted int
}

func (w *muxErrorWriter) WriteHeader(code int) {
	if !w.wroteHeader && (code == http.StatusNotFound || code == http.StatusMethodNotAllowed) {
		if w.Header().Get("Content-Type") == "" || w.Header().Get("Content-Type") == "text/plain; charset=utf-8" {
			w.intercepted = code
			w.wroteHeader = true
			return
		}
	}
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *muxErrorWriter) Write(p []byte) (int, error) {
	if w.intercepted != 0 {
		return len(p), nil
	}
	if !w.wroteHeader {
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(p)
}

func (w *muxErrorWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("underlying ResponseWriter does not implement http.Hijacker")
	}
	w.wroteHeader = true
	return h.Hijack()
}

func (w *muxErrorWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
