package main

import "net/http"

// showMetrics returns operational counters for the operator persona.
// @Summary      Operational metrics
// @Description  Returns in-memory request, job, connection, and AI token counters.
// @Tags         system
// @Produce      json
// @Success      200  {object}  MetricsResponse
// @Router       /metrics [get]
func (app *application) showMetrics(w http.ResponseWriter, r *http.Request) {
	if err := app.writeJSON(w, http.StatusOK, envelope{"data": app.metrics.Snapshot()}, nil); err != nil {
		app.serverError(w, r, err)
	}
}
