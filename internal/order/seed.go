package order

import (
	"context"
	"time"
)

// Seed populates initial demo orders across customer, restaurant, and courier roles.
func Seed(ctx context.Context, s Store) error {
	now := time.Now().UTC()
	courierID := "u-dawit"

	orders := []Order{
		{
			ID:             "o-demo-1",
			UserID:         "u-almaz",
			RestaurantID:   "u-kategna",
			Area:           "Bole",
			Status:         Pending,
			SubtotalSantim: 32000,
			DeliverySantim: 4500,
			ServiceSantim:  1600,
			TotalSantim:    38100,
			Items: []OrderItem{
				{OrderID: "o-demo-1", DishID: "d-kategna-1", Quantity: 1, UnitSantim: 32000},
			},
			CreatedAt: now.Add(-15 * time.Minute),
		},
		{
			ID:             "o-demo-2",
			UserID:         "u-abebe",
			CourierID:      &courierID,
			RestaurantID:   "u-kategna",
			Area:           "Kirkos",
			Status:         Preparing,
			SubtotalSantim: 44000,
			DeliverySantim: 4000,
			ServiceSantim:  2200,
			TotalSantim:    50200,
			Items: []OrderItem{
				{OrderID: "o-demo-2", DishID: "d-kategna-2", Quantity: 2, UnitSantim: 22000},
			},
			CreatedAt: now.Add(-30 * time.Minute),
		},
	}

	for _, o := range orders {
		if err := s.Create(ctx, o); err != nil {
			return err
		}
	}
	return nil
}
