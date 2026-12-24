package order

import (
	"testing"

	"github.com/addis-eats/addis-eats-capstone/internal/user"
)

func TestNewOrderTotalsAndSnapshot(t *testing.T) {
	items := []OrderItem{
		{DishID: "d-1", Quantity: 2, UnitSantim: 15000}, // 30000
	}
	o, err := NewOrder("u-1", "r-1", "Bole", items)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if o.SubtotalSantim != 30000 {
		t.Fatalf("got subtotal %d, want 30000", o.SubtotalSantim)
	}
	if o.DeliverySantim != 4500 {
		t.Fatalf("got delivery %d, want 4500", o.DeliverySantim)
	}
	if o.ServiceSantim != 1500 {
		t.Fatalf("got service %d, want 1500", o.ServiceSantim)
	}
	if o.TotalSantim != 36000 {
		t.Fatalf("got total %d, want 36000", o.TotalSantim)
	}
	if o.Items[0].OrderID != o.ID {
		t.Fatalf("order item OrderID %q != order ID %q", o.Items[0].OrderID, o.ID)
	}
}

func TestTransitionGrid(t *testing.T) {
	roles := []user.Role{user.RoleCustomer, user.RoleRestaurant, user.RoleCourier, user.RoleOperator}

	for _, from := range AllStatuses {
		for _, to := range AllStatuses {
			for _, role := range roles {
				got := CanTransition(from, to, role)
				want := (from == Pending && to == Cancelled && role == user.RoleCustomer) ||
					(from == Pending && to == Accepted && role == user.RoleRestaurant) ||
					(from == Pending && to == Rejected && role == user.RoleRestaurant) ||
					(from == Accepted && to == Preparing && role == user.RoleRestaurant) ||
					(from == Preparing && to == OnTheWay && role == user.RoleCourier) ||
					(from == OnTheWay && to == Delivered && role == user.RoleCourier)
				if got != want {
					t.Errorf("CanTransition(%s -> %s, %s) = %v, want %v", from, to, role, got, want)
				}
			}
		}
	}
}
