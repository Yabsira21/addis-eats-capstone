package main

import (
	"testing"

	"github.com/addis-eats/addis-eats-capstone/internal/auth"
	"github.com/addis-eats/addis-eats-capstone/internal/menu"
	"github.com/addis-eats/addis-eats-capstone/internal/order"
	"github.com/addis-eats/addis-eats-capstone/internal/user"
)

func TestPolicyOrderPermissions(t *testing.T) {
	courierID := "u-dawit"
	sample := order.Order{
		ID:           "o-1",
		UserID:       "u-almaz",
		CourierID:    &courierID,
		RestaurantID: "u-kategna",
	}
	unassigned := order.Order{
		ID:           "o-2",
		UserID:       "u-almaz",
		CourierID:    nil,
		RestaurantID: "u-kategna",
	}

	cases := []struct {
		name   string
		claims auth.Claims
		order  order.Order
		want   bool
	}{
		{"customer_owner", auth.Claims{Sub: "u-almaz", Role: user.RoleCustomer}, sample, true},
		{"customer_other", auth.Claims{Sub: "u-abebe", Role: user.RoleCustomer}, sample, false},
		{"courier_assigned", auth.Claims{Sub: "u-dawit", Role: user.RoleCourier}, sample, true},
		{"courier_other", auth.Claims{Sub: "u-other-c", Role: user.RoleCourier}, sample, false},
		{"courier_unassigned", auth.Claims{Sub: "u-dawit", Role: user.RoleCourier}, unassigned, false},
		{"restaurant_owner", auth.Claims{Sub: "u-kategna", Role: user.RoleRestaurant}, sample, true},
		{"restaurant_other", auth.Claims{Sub: "u-yod", Role: user.RoleRestaurant}, sample, false},
		{"operator_denied", auth.Claims{Sub: "u-operator", Role: user.RoleOperator}, sample, false},
		{"unknown_role_denied", auth.Claims{Sub: "u-almaz", Role: user.Role("admin")}, sample, false},
	}

	app := &application{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := app.canViewOrder(tc.claims, tc.order); got != tc.want {
				t.Errorf("canViewOrder = %v, want %v", got, tc.want)
			}
			if got := app.canModifyOrder(tc.claims, tc.order); got != tc.want {
				t.Errorf("canModifyOrder = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPolicyDishPermissions(t *testing.T) {
	d := menu.Dish{ID: "d-1", RestaurantID: "u-kategna"}
	app := &application{}

	cases := []struct {
		name   string
		claims auth.Claims
		want   bool
	}{
		{"owning_restaurant", auth.Claims{Sub: "u-kategna", Role: user.RoleRestaurant}, true},
		{"other_restaurant", auth.Claims{Sub: "u-yod", Role: user.RoleRestaurant}, false},
		{"customer_denied", auth.Claims{Sub: "u-almaz", Role: user.RoleCustomer}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := app.canModifyDish(tc.claims, d); got != tc.want {
				t.Errorf("canModifyDish = %v, want %v", got, tc.want)
			}
		})
	}
}
