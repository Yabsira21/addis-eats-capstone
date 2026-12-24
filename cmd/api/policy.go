package main

import (
	"github.com/addis-eats/addis-eats-capstone/internal/auth"
	"github.com/addis-eats/addis-eats-capstone/internal/menu"
	"github.com/addis-eats/addis-eats-capstone/internal/order"
	"github.com/addis-eats/addis-eats-capstone/internal/user"
)

// canViewOrder enforces per-object read access. Returns false (deny) by default.
func (app *application) canViewOrder(c auth.Claims, o order.Order) bool {
	switch c.Role {
	case user.RoleCustomer:
		return o.UserID == c.Sub
	case user.RoleCourier:
		return o.CourierID != nil && *o.CourierID == c.Sub
	case user.RoleRestaurant:
		return o.RestaurantID == c.Sub
	}
	return false
}

// canModifyOrder enforces per-object write access.
func (app *application) canModifyOrder(c auth.Claims, o order.Order) bool {
	switch c.Role {
	case user.RoleCustomer:
		return o.UserID == c.Sub
	case user.RoleCourier:
		return o.CourierID != nil && *o.CourierID == c.Sub
	case user.RoleRestaurant:
		return o.RestaurantID == c.Sub
	}
	return false
}

// canModifyDish restricts dish mutations to the owning restaurant.
func (app *application) canModifyDish(c auth.Claims, d menu.Dish) bool {
	return c.Role == user.RoleRestaurant && d.RestaurantID == c.Sub
}
