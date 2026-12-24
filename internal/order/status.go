// Package order defines the Order aggregate, santim pricing, status transition table, and Store.
package order

import "github.com/addis-eats/addis-eats-capstone/internal/user"

// Status represents an order's lifecycle state.
type Status string

const (
	Pending   Status = "pending"
	Accepted  Status = "accepted"
	Rejected  Status = "rejected"
	Preparing Status = "preparing"
	OnTheWay  Status = "on_the_way"
	Delivered Status = "delivered"
	Cancelled Status = "cancelled"
)

// AllStatuses lists every recognized order status.
var AllStatuses = []Status{
	Pending,
	Accepted,
	Rejected,
	Preparing,
	OnTheWay,
	Delivered,
	Cancelled,
}

// Valid reports whether s is a recognized order status.
func (s Status) Valid() bool {
	for _, st := range AllStatuses {
		if s == st {
			return true
		}
	}
	return false
}

type transition struct {
	from Status
	to   Status
	role user.Role
}

// allowed encodes the deny-by-default transition table.
var allowed = map[transition]bool{
	{Pending, Cancelled, user.RoleCustomer}:    true,
	{Pending, Accepted, user.RoleRestaurant}:   true,
	{Pending, Rejected, user.RoleRestaurant}:   true,
	{Accepted, Preparing, user.RoleRestaurant}: true,
	{Preparing, OnTheWay, user.RoleCourier}:    true,
	{OnTheWay, Delivered, user.RoleCourier}:    true,
}

// CanTransition reports whether role may move an order from -> to.
func CanTransition(from, to Status, role user.Role) bool {
	return allowed[transition{from: from, to: to, role: role}]
}
