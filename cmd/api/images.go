package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"

	"github.com/addis-eats/addis-eats-capstone/internal/id"
	"github.com/addis-eats/addis-eats-capstone/internal/upload"
)

// uploadDishImage uploads or replaces the photo for a restaurant's own dish.
// @Summary      Upload dish image
// @Tags         dishes
// @Accept       multipart/form-data
// @Produce      json
// @Security     bearerAuth
// @Param        id     path      string  true  "Dish ID"
// @Param        image  formData  file    true  "Dish image (JPEG, PNG, or WebP, max 5 MiB)"
// @Success      200    {object}  DishResponse
// @Failure      400    {object}  ErrorResponse
// @Failure      401    {object}  ErrorResponse
// @Failure      403    {object}  ErrorResponse
// @Failure      404    {object}  ErrorResponse
// @Failure      422    {object}  ErrorResponse
// @Router       /dishes/{id}/image [post]
func (app *application) uploadDishImage(w http.ResponseWriter, r *http.Request) {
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

	r.Body = http.MaxBytesReader(w, r.Body, app.cfg.MaxUploadBytes+4096)
	if err := r.ParseMultipartForm(app.cfg.MaxUploadBytes); err != nil {
		app.badRequest(w, r, "invalid or oversized multipart form")
		return
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		app.failedValidation(w, r, map[string]string{"image": "must be provided"})
		return
	}
	defer file.Close()

	validated, err := upload.ValidateImage(file, app.cfg.MaxUploadBytes)
	if err != nil {
		switch {
		case errors.Is(err, upload.ErrTooLarge), errors.Is(err, upload.ErrUnsupported), errors.Is(err, upload.ErrBadDimensions):
			app.failedValidation(w, r, map[string]string{"image": err.Error()})
		default:
			app.serverError(w, r, err)
		}
		return
	}

	newKey := fmt.Sprintf("dishes/%s-%s%s", d.ID, id.New("img"), validated.Ext)
	if err := app.storage.Put(r.Context(), newKey, bytes.NewReader(validated.Data)); err != nil {
		app.serverError(w, r, err)
		return
	}

	oldKey := d.ImageKey
	d.ImageKey = newKey
	d.ImageType = validated.ContentType
	d.ImageURL = fmt.Sprintf("/v1/dishes/%s/image", d.ID)

	if err := app.dishes.Update(r.Context(), d); err != nil {
		_ = app.storage.Delete(r.Context(), newKey)
		app.handleError(w, r, err)
		return
	}
	if oldKey != "" && oldKey != newKey {
		_ = app.storage.Delete(r.Context(), oldKey)
	}

	if err := app.writeJSON(w, http.StatusOK, envelope{"data": d}, nil); err != nil {
		app.serverError(w, r, err)
	}
}

// showDishImage serves stored dish image bytes with nosniff and immutable caching.
// @Summary      Get dish image
// @Tags         dishes
// @Produce      image/jpeg,image/png,image/webp
// @Param        id   path      string  true  "Dish ID"
// @Success      200  {file}    binary
// @Failure      404  {object}  ErrorResponse
// @Router       /dishes/{id}/image [get]
func (app *application) showDishImage(w http.ResponseWriter, r *http.Request) {
	d, err := app.dishes.ByID(r.Context(), r.PathValue("id"))
	if err != nil || d.ImageKey == "" {
		app.notFound(w, r, "")
		return
	}
	data, err := app.storage.Get(r.Context(), d.ImageKey)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", d.ImageType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
