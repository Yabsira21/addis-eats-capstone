package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/addis-eats/addis-eats-capstone/internal/id"
	"github.com/addis-eats/addis-eats-capstone/internal/menu"
	"github.com/addis-eats/addis-eats-capstone/internal/validator"
)

type createDishRequest struct {
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
}

func (in *createDishRequest) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
}

func (in createDishRequest) Validate(v *validator.Validator) {
	v.Check(in.Name != "", "name", "must be provided")
	if in.Name != "" {
		v.Check(utf8.RuneCountInString(in.Name) <= 120, "name", "must not exceed 120 characters")
	}
	v.Check(in.PriceSantim > 0, "price_santim", "must be greater than zero")
	v.Check(in.PriceSantim <= validator.MaxDishPrice, "price_santim", "must not exceed 500000 santim")
	if in.PriceSantim > 0 {
		v.Check(in.PriceSantim%validator.DishPriceStep == 0, "price_santim", "must be a multiple of 25 santim")
	}
}

type updateDishRequest struct {
	Name        *string `json:"name"`
	PriceSantim *int    `json:"price_santim"`
	IsFasting   *bool   `json:"is_fasting"`
	IsAvailable *bool   `json:"is_available"`
}

func (in *updateDishRequest) Normalize() {
	if in.Name != nil {
		s := strings.TrimSpace(*in.Name)
		in.Name = &s
	}
}

func (in updateDishRequest) Validate(v *validator.Validator) {
	if in.Name != nil {
		v.Check(*in.Name != "", "name", "must not be empty")
		if *in.Name != "" {
			v.Check(utf8.RuneCountInString(*in.Name) <= 120, "name", "must not exceed 120 characters")
		}
	}
	if in.PriceSantim != nil {
		v.Check(*in.PriceSantim > 0, "price_santim", "must be greater than zero")
		v.Check(*in.PriceSantim <= validator.MaxDishPrice, "price_santim", "must not exceed 500000 santim")
		if *in.PriceSantim > 0 {
			v.Check(*in.PriceSantim%validator.DishPriceStep == 0, "price_santim", "must be a multiple of 25 santim")
		}
	}
}

// listDishes returns the public dish catalogue with filtering, sorting, and pagination.
// @Summary      List dishes
// @Tags         dishes
// @Produce      json
// @Param        q              query     string  false  "Search dish name"
// @Param        restaurant_id  query     string  false  "Filter by restaurant ID"
// @Param        fasting        query     bool    false  "Filter by fasting flag"
// @Param        sort           query     string  false  "Sort: price_asc, price_desc, name"
// @Param        page           query     int     false  "Page number (default 1)"
// @Param        limit          query     int     false  "Page size (default 20, max 100)"
// @Success      200            {object}  DishListResponse
// @Failure      400            {object}  ErrorResponse
// @Router       /dishes [get]
func (app *application) listDishes(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	fasting, err := readOptionalBool(qs, "fasting")
	if err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	page, err := readPositiveInt(qs, "page", 1)
	if err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	limit, err := readPositiveInt(qs, "limit", 20)
	if err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	limit = min(limit, 100)

	sortKey := strings.TrimSpace(qs.Get("sort"))
	if sortKey != "" && !validator.In(sortKey, "price_asc", "price_desc", "name") {
		app.badRequest(w, r, `query parameter "sort" must be one of price_asc, price_desc, name`)
		return
	}

	f := menu.Filter{
		Query:        qs.Get("q"),
		RestaurantID: strings.TrimSpace(qs.Get("restaurant_id")),
		Fasting:      fasting,
		Sort:         sortKey,
	}
	dishes, total, err := app.dishes.Page(r.Context(), f, page, limit)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if err := app.writeJSON(w, http.StatusOK, envelope{
		"data": dishes,
		"meta": newMeta(page, limit, total),
	}, nil); err != nil {
		app.serverError(w, r, err)
	}
}

// showDish returns a single dish by ID.
// @Summary      Get a dish
// @Tags         dishes
// @Produce      json
// @Param        id   path      string  true  "Dish ID"
// @Success      200  {object}  DishResponse
// @Failure      404  {object}  ErrorResponse
// @Router       /dishes/{id} [get]
func (app *application) showDish(w http.ResponseWriter, r *http.Request) {
	d, err := app.dishes.ByID(r.Context(), r.PathValue("id"))
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if err := app.writeJSON(w, http.StatusOK, envelope{"data": d}, nil); err != nil {
		app.serverError(w, r, err)
	}
}

// createDish adds a dish to the authenticated restaurant's menu.
// @Summary      Create a dish
// @Tags         dishes
// @Accept       json
// @Produce      json
// @Security     bearerAuth
// @Param        body  body      createDishRequest  true  "Dish payload"
// @Success      201   {object}  DishResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      403   {object}  ErrorResponse
// @Failure      422   {object}  ErrorResponse
// @Router       /dishes [post]
func (app *application) createDish(w http.ResponseWriter, r *http.Request) {
	var in createDishRequest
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

	d := menu.Dish{
		ID:           id.New("d"),
		RestaurantID: claims.Sub,
		Name:         in.Name,
		PriceSantim:  in.PriceSantim,
		IsFasting:    in.IsFasting,
		IsAvailable:  true,
		CreatedAt:    time.Now().UTC(),
	}
	if err := app.dishes.Create(r.Context(), d); err != nil {
		app.handleError(w, r, err)
		return
	}

	headers := make(http.Header)
	headers.Set("Location", fmt.Sprintf("/v1/dishes/%s", d.ID))
	if err := app.writeJSON(w, http.StatusCreated, envelope{"data": d}, headers); err != nil {
		app.serverError(w, r, err)
	}
}

// updateDish edits a dish owned by the authenticated restaurant.
// @Summary      Update a dish
// @Tags         dishes
// @Accept       json
// @Produce      json
// @Security     bearerAuth
// @Param        id    path      string             true  "Dish ID"
// @Param        body  body      updateDishRequest  true  "Fields to update"
// @Success      200   {object}  DishResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      403   {object}  ErrorResponse
// @Failure      404   {object}  ErrorResponse
// @Failure      422   {object}  ErrorResponse
// @Router       /dishes/{id} [patch]
func (app *application) updateDish(w http.ResponseWriter, r *http.Request) {
	var in updateDishRequest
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

	d, err := app.dishes.ByID(r.Context(), r.PathValue("id"))
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if !app.canModifyDish(claims, d) {
		app.notFound(w, r, "")
		return
	}

	if in.Name != nil {
		d.Name = *in.Name
	}
	if in.PriceSantim != nil {
		d.PriceSantim = *in.PriceSantim
	}
	if in.IsFasting != nil {
		d.IsFasting = *in.IsFasting
	}
	if in.IsAvailable != nil {
		d.IsAvailable = *in.IsAvailable
	}

	if err := app.dishes.Update(r.Context(), d); err != nil {
		app.handleError(w, r, err)
		return
	}
	if err := app.writeJSON(w, http.StatusOK, envelope{"data": d}, nil); err != nil {
		app.serverError(w, r, err)
	}
}
