package order

import (
	"errors"
	"fmt"
	"time"

	"github.com/addis-eats/addis-eats-capstone/internal/delivery"
	"github.com/addis-eats/addis-eats-capstone/internal/id"
)

var (
	ErrEmptyItems    = errors.New("order: must contain at least one item")
	ErrInvalidItem   = errors.New("order: invalid item")
	ErrNegativeTotal = errors.New("order: negative monetary amount")
)

// OrderItem stores an immutable snapshot of the dish unit price at order time.
type OrderItem struct {
	OrderID    string `json:"order_id"`
	DishID     string `json:"dish_id"`
	Quantity   int    `json:"quantity"`
	UnitSantim int    `json:"unit_santim"`
}

// Order represents a food delivery order with server-computed integer santim totals.
type Order struct {
	ID             string      `json:"id"`
	UserID         string      `json:"user_id"`
	CourierID      *string     `json:"courier_id,omitempty"`
	RestaurantID   string      `json:"restaurant_id"`
	Area           string      `json:"area"`
	Status         Status      `json:"status"`
	SubtotalSantim int         `json:"subtotal_santim"`
	DeliverySantim int         `json:"delivery_santim"`
	ServiceSantim  int         `json:"service_santim"`
	TotalSantim    int         `json:"total_santim"`
	Items          []OrderItem `json:"items"`
	CreatedAt      time.Time   `json:"created_at"`
}

// ServiceFeeSantim returns 5% of subtotalSantim using pure integer arithmetic.
func ServiceFeeSantim(subtotalSantim int) int {
	return (subtotalSantim * 5) / 100
}

// NewOrder constructs a validated Order with server-computed totals in santim.
func NewOrder(userID, restaurantID, area string, items []OrderItem) (Order, error) {
	if len(items) == 0 {
		return Order{}, ErrEmptyItems
	}

	oid := id.New("o")
	copied := make([]OrderItem, len(items))
	subtotal := 0

	for i, it := range items {
		if it.DishID == "" || it.Quantity <= 0 || it.UnitSantim <= 0 {
			return Order{}, fmt.Errorf("%w: index %d", ErrInvalidItem, i)
		}
		it.OrderID = oid
		copied[i] = it
		subtotal += it.UnitSantim * it.Quantity
	}

	deliveryFee, err := delivery.FeeSantim(area, subtotal)
	if err != nil {
		return Order{}, err
	}
	serviceFee := ServiceFeeSantim(subtotal)
	total := subtotal + deliveryFee + serviceFee

	if subtotal < 0 || deliveryFee < 0 || serviceFee < 0 || total < 0 {
		return Order{}, ErrNegativeTotal
	}

	return Order{
		ID:             oid,
		UserID:         userID,
		RestaurantID:   restaurantID,
		Area:           area,
		Status:         Pending,
		SubtotalSantim: subtotal,
		DeliverySantim: deliveryFee,
		ServiceSantim:  serviceFee,
		TotalSantim:    total,
		Items:          copied,
		CreatedAt:      time.Now().UTC(),
	}, nil
}
