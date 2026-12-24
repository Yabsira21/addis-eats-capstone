package main

import "net/http"

// healthcheck returns service readiness metadata.
// @Summary      Healthcheck
// @Description  Returns API readiness status, environment, and version.
// @Tags         system
// @Produce      json
// @Success      200  {object}  HealthResponse
// @Router       /healthcheck [get]
func (app *application) healthcheck(w http.ResponseWriter, r *http.Request) {
	data := envelope{
		"data": map[string]string{
			"status":  "available",
			"env":     app.cfg.Env,
			"version": app.cfg.Version,
		},
	}
	if err := app.writeJSON(w, http.StatusOK, data, nil); err != nil {
		app.serverError(w, r, err)
	}
}
