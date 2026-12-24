package main

import (
	"github.com/addis-eats/addis-eats-capstone/internal/complaint"
	"github.com/addis-eats/addis-eats-capstone/internal/menu"
	"github.com/addis-eats/addis-eats-capstone/internal/metrics"
	"github.com/addis-eats/addis-eats-capstone/internal/order"
)

// Swagger response wrapper models.

type ErrorResponse struct {
	Error errorBody `json:"error"`
}

type HealthResponse struct {
	Data map[string]string `json:"data"`
}

type MetricsResponse struct {
	Data metrics.Snapshot `json:"data"`
}

type TokenResponse struct {
	Data map[string]any `json:"data"`
}

type DishResponse struct {
	Data menu.Dish `json:"data"`
}

type DishListResponse struct {
	Data []menu.Dish `json:"data"`
	Meta pageMeta    `json:"meta"`
}

type OrderResponse struct {
	Data order.Order `json:"data"`
}

type OrderListResponse struct {
	Data []order.Order `json:"data"`
	Meta pageMeta      `json:"meta"`
}

type ComplaintResponse struct {
	Data complaint.Complaint `json:"data"`
}

type StreamTicketResponse struct {
	Data map[string]any `json:"data"`
}
