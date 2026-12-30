package order

import (
	"errors"
	"testing"

	"github.com/addis-eats/addis-eats-capstone/internal/delivery"
	"github.com/addis-eats/addis-eats-capstone/internal/user"
)

func TestNewOrderTotalsTable(t *testing.T) {
	cases := []struct {
		name         string
		area         string
		items        []OrderItem
		wantSubtotal int
		wantDelivery int
		wantService  int
		wantTotal    int
	}{
		{
			name:         "bole_below_threshold",
			area:         "Bole",
			items:        []OrderItem{{DishID: "d-1", Quantity: 2, UnitSantim: 15000}},
			wantSubtotal: 30000,
			wantDelivery: 4500,
			wantService:  1500,
			wantTotal:    36000,
		},
		{
			name:         "kirkos_free_delivery_at_threshold",
			area:         "Kirkos",
			items:        []OrderItem{{DishID: "d-1", Quantity: 2, UnitSantim: 25000}},
			wantSubtotal: 50000,
			wantDelivery: 0,
			wantService:  2500,
			wantTotal:    52500,
		},
		{
			name:         "yeka_truncates_service_fee",
			area:         "Yeka",
			items:        []OrderItem{{DishID: "d-1", Quantity: 1, UnitSantim: 1235}},
			wantSubtotal: 1235,
			wantDelivery: 5000,
			wantService:  61, // (1235 * 5) / 100 = 6175 / 100 = 61 (truncated)
			wantTotal:    6296,
		},
		{
			name:         "akaki_kality_higher_fee",
			area:         "Akaki Kality",
			items:        []OrderItem{{DishID: "d-1", Quantity: 1, UnitSantim: 20000}},
			wantSubtotal: 20000,
			wantDelivery: 7000,
			wantService:  1000,
			wantTotal:    28000,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o, err := NewOrder("u-1", "r-1", tc.area, tc.items)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if o.SubtotalSantim != tc.wantSubtotal {
				t.Errorf("subtotal = %d, want %d", o.SubtotalSantim, tc.wantSubtotal)
			}
			if o.DeliverySantim != tc.wantDelivery {
				t.Errorf("delivery = %d, want %d", o.DeliverySantim, tc.wantDelivery)
			}
			if o.ServiceSantim != tc.wantService {
				t.Errorf("service = %d, want %d", o.ServiceSantim, tc.wantService)
			}
			if o.TotalSantim != tc.wantTotal {
				t.Errorf("total = %d, want %d", o.TotalSantim, tc.wantTotal)
			}
			if o.Items[0].OrderID != o.ID {
				t.Errorf("item OrderID %q != order ID %q", o.Items[0].OrderID, o.ID)
			}
		})
	}
}

func TestNewOrderValidationBranches(t *testing.T) {
	cases := []struct {
		name    string
		area    string
		items   []OrderItem
		wantErr error
	}{
		{"empty_items", "Bole", nil, ErrEmptyItems},
		{"unserved_area", "Adama", []OrderItem{{DishID: "d-1", Quantity: 1, UnitSantim: 1000}}, delivery.ErrUnservedArea},
		{"zero_quantity", "Bole", []OrderItem{{DishID: "d-1", Quantity: 0, UnitSantim: 1000}}, ErrInvalidItem},
		{"empty_dish_id", "Bole", []OrderItem{{DishID: "", Quantity: 1, UnitSantim: 1000}}, ErrInvalidItem},
		{"zero_unit_price", "Bole", []OrderItem{{DishID: "d-1", Quantity: 1, UnitSantim: 0}}, ErrInvalidItem},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewOrder("u-1", "r-1", tc.area, tc.items)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got err %v, want %v", err, tc.wantErr)
			}
		})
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
