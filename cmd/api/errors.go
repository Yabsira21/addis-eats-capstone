package main

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/addis-eats/addis-eats-capstone/internal/delivery"
	"github.com/addis-eats/addis-eats-capstone/internal/menu"
	"github.com/addis-eats/addis-eats-capstone/internal/order"
	"github.com/addis-eats/addis-eats-capstone/internal/storage"
)

type errorBody struct {
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (app *application) errorResponse(w http.ResponseWriter, r *http.Request, status int, message string, fields map[string]string, headers http.Header) {
	env := envelope{"error": errorBody{Message: message, Fields: fields}}
	if err := app.writeJSON(w, status, env, headers); err != nil {
		app.logger.Error("failed writing error response",
			"request_id", getRequestID(r.Context()),
			"error", err,
		)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

func (app *application) badRequest(w http.ResponseWriter, r *http.Request, message string) {
	app.errorResponse(w, r, http.StatusBadRequest, message, nil, nil)
}

func (app *application) unauthorized(w http.ResponseWriter, r *http.Request, message string) {
	if message == "" {
		message = "invalid or missing authentication credentials"
	}
	app.errorResponse(w, r, http.StatusUnauthorized, message, nil, nil)
}

func (app *application) forbidden(w http.ResponseWriter, r *http.Request) {
	app.errorResponse(w, r, http.StatusForbidden, "your account does not have permission to access this resource", nil, nil)
}

func (app *application) notFound(w http.ResponseWriter, r *http.Request, message string) {
	if message == "" {
		message = "the requested resource could not be found"
	}
	app.errorResponse(w, r, http.StatusNotFound, message, nil, nil)
}

func (app *application) methodNotAllowed(w http.ResponseWriter, r *http.Request) {
	msg := fmt.Sprintf("the %s method is not supported for this resource", r.Method)
	app.errorResponse(w, r, http.StatusMethodNotAllowed, msg, nil, nil)
}

func (app *application) failedValidation(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	app.errorResponse(w, r, http.StatusUnprocessableEntity, "validation failed", fields, nil)
}

func (app *application) rateLimitExceeded(w http.ResponseWriter, r *http.Request, retryAfterSec int) {
	h := make(http.Header)
	h.Set("Retry-After", fmt.Sprintf("%d", retryAfterSec))
	app.errorResponse(w, r, http.StatusTooManyRequests, "rate limit exceeded", nil, h)
}

func (app *application) serverError(w http.ResponseWriter, r *http.Request, err error) {
	app.logger.Error("internal server error",
		"request_id", getRequestID(r.Context()),
		"method", r.Method,
		"path", r.URL.Path,
		"error", err,
	)
	app.errorResponse(w, r, http.StatusInternalServerError, "the server encountered a problem and could not process your request", nil, nil)
}

func (app *application) handleError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, order.ErrNotFound), errors.Is(err, menu.ErrNotFound), errors.Is(err, storage.ErrNotFound):
		app.notFound(w, r, "")
	case errors.Is(err, delivery.ErrUnservedArea):
		app.failedValidation(w, r, map[string]string{"area": "must be a served delivery area"})
	case errors.Is(err, order.ErrEmptyItems), errors.Is(err, order.ErrInvalidItem):
		app.failedValidation(w, r, map[string]string{"items": err.Error()})
	default:
		app.serverError(w, r, err)
	}
}
