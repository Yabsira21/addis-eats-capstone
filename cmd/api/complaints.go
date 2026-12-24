package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/addis-eats/addis-eats-capstone/internal/complaint"
	"github.com/addis-eats/addis-eats-capstone/internal/id"
	"github.com/addis-eats/addis-eats-capstone/internal/validator"
)

type createComplaintRequest struct {
	OrderID string `json:"order_id"`
	Text    string `json:"text"`
}

func (in *createComplaintRequest) Normalize() {
	in.OrderID = strings.TrimSpace(in.OrderID)
	in.Text = strings.TrimSpace(in.Text)
}

func (in createComplaintRequest) Validate(v *validator.Validator) {
	v.Check(in.OrderID != "", "order_id", "must be provided")
	v.Check(in.Text != "", "text", "must be provided")
	if in.Text != "" {
		v.Check(utf8.RuneCountInString(in.Text) <= 1000, "text", "must not exceed 1000 characters")
	}
}

// createComplaint files a complaint on a customer's own order and triages it via AI/stub.
// @Summary      File a complaint
// @Tags         complaints
// @Accept       json
// @Produce      json
// @Security     bearerAuth
// @Param        body  body      createComplaintRequest  true  "Complaint payload"
// @Success      201   {object}  ComplaintResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      403   {object}  ErrorResponse
// @Failure      404   {object}  ErrorResponse
// @Failure      422   {object}  ErrorResponse
// @Router       /complaints [post]
func (app *application) createComplaint(w http.ResponseWriter, r *http.Request) {
	var in createComplaintRequest
	if err := app.decodeJSON(w, r, &in); err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	in.Normalize()

	v := validator.New()
	in.Validate(v)
	if !v.Valid() {
		app.failedValidation(w, r, v.Errors)
		return
	}

	claims, ok := claimsFrom(r.Context())
	if !ok {
		app.unauthorized(w, r, "")
		return
	}

	o, err := app.orders.ByID(r.Context(), in.OrderID)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if o.UserID != claims.Sub {
		app.notFound(w, r, "")
		return
	}

	res := app.ai.ClassifyComplaint(r.Context(), in.Text)
	if res.Tokens > 0 && app.metrics != nil {
		app.metrics.AddAITokens(res.Tokens)
	}

	c := complaint.Complaint{
		ID:        id.New("c"),
		OrderID:   o.ID,
		UserID:    claims.Sub,
		Text:      in.Text,
		Category:  res.Category,
		CreatedAt: time.Now().UTC(),
	}
	if err := app.complaints.Create(r.Context(), c); err != nil {
		app.handleError(w, r, err)
		return
	}

	headers := make(http.Header)
	headers.Set("Location", fmt.Sprintf("/v1/complaints/%s", c.ID))
	if err := app.writeJSON(w, http.StatusCreated, envelope{"data": c}, headers); err != nil {
		app.serverError(w, r, err)
	}
}
