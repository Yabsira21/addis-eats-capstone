package main

import (
	"errors"
	"net/http"
	"time"

	"github.com/addis-eats/addis-eats-capstone/internal/auth"
	"github.com/addis-eats/addis-eats-capstone/internal/user"
	"github.com/addis-eats/addis-eats-capstone/internal/validator"
)

type loginRequest struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

func (in *loginRequest) Normalize() {
	in.Phone = validator.NormalizeEthiopianPhone(in.Phone)
}

func (in loginRequest) Validate(v *validator.Validator) {
	v.Check(in.Phone != "", "phone", "must be provided")
	if in.Phone != "" {
		v.Check(validator.ValidEthiopianPhone(in.Phone), "phone", "must be a valid Ethiopian mobile number")
	}
	v.Check(in.Password != "", "password", "must be provided")
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (in refreshRequest) Validate(v *validator.Validator) {
	v.Check(in.RefreshToken != "", "refresh_token", "must be provided")
}

// login exchanges phone and password for an access + refresh token pair.
// @Summary      Authenticate user
// @Description  Validates Ethiopian mobile number and password, returning a 15m JWT and 7d single-use refresh token.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      loginRequest  true  "Credentials"
// @Success      200   {object}  TokenResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      422   {object}  ErrorResponse
// @Failure      429   {object}  ErrorResponse
// @Router       /auth/login [post]
func (app *application) login(w http.ResponseWriter, r *http.Request) {
	var in loginRequest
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

	u, err := app.users.ByPhone(r.Context(), in.Phone)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			user.CheckPassword("", in.Password) // timing equalizer
			app.unauthorized(w, r, "invalid credentials")
			return
		}
		app.serverError(w, r, err)
		return
	}
	if !user.CheckPassword(u.PasswordHash, in.Password) {
		app.unauthorized(w, r, "invalid credentials")
		return
	}

	app.issueTokenPair(w, r, u)
}

// refresh rotates a single-use refresh token for a new token pair.
// @Summary      Refresh token pair
// @Description  Atomically consumes a refresh token and issues a new access + refresh token pair.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      refreshRequest  true  "Refresh token"
// @Success      200   {object}  TokenResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      422   {object}  ErrorResponse
// @Router       /auth/refresh [post]
func (app *application) refresh(w http.ResponseWriter, r *http.Request) {
	var in refreshRequest
	if err := app.decodeJSON(w, r, &in); err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	v := validator.New()
	in.Validate(v)
	if !v.Valid() {
		app.failedValidation(w, r, v.Errors)
		return
	}

	rt, err := app.refreshTokens.Consume(r.Context(), auth.HashToken(in.RefreshToken), time.Now().UTC())
	if err != nil {
		app.unauthorized(w, r, "invalid or expired refresh token")
		return
	}
	u, err := app.users.ByID(r.Context(), rt.UserID)
	if err != nil {
		app.unauthorized(w, r, "invalid or expired refresh token")
		return
	}
	app.issueTokenPair(w, r, u)
}

func (app *application) issueTokenPair(w http.ResponseWriter, r *http.Request, u user.User) {
	now := time.Now().UTC()
	access, err := auth.SignAccessToken(app.cfg.JWTSecret, u.ID, u.Role, now)
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	plainRT, rec, err := auth.NewRefreshToken(u.ID, now)
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	if err := app.refreshTokens.Save(r.Context(), rec); err != nil {
		app.serverError(w, r, err)
		return
	}

	headers := make(http.Header)
	headers.Set("Cache-Control", "no-store")
	payload := envelope{
		"data": map[string]any{
			"access_token":  access,
			"token_type":    "Bearer",
			"expires_in":    int(auth.AccessTokenTTL.Seconds()),
			"refresh_token": plainRT,
			"user": map[string]any{
				"id":   u.ID,
				"role": u.Role,
			},
		},
	}
	if err := app.writeJSON(w, http.StatusOK, payload, headers); err != nil {
		app.serverError(w, r, err)
	}
}
