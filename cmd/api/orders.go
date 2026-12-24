package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/addis-eats/addis-eats-capstone/internal/delivery"
	"github.com/addis-eats/addis-eats-capstone/internal/jobs"
	"github.com/addis-eats/addis-eats-capstone/internal/notify"
	"github.com/addis-eats/addis-eats-capstone/internal/order"
	"github.com/addis-eats/addis-eats-capstone/internal/user"
	"github.com/addis-eats/addis-eats-capstone/internal/validator"
)

type orderItemInput struct {
	DishID   string `json:"dish_id"`
	Quantity int    `json:"quantity"`
}

type createOrderRequest struct {
	Area  string           `json:"area"`
	Items []orderItemInput `json:"items"`
}

func (in *createOrderRequest) Normalize() {
	in.Area = strings.TrimSpace(in.Area)
	for i := range in.Items {
		in.Items[i].DishID = strings.TrimSpace(in.Items[i].DishID)
	}
}

func (in createOrderRequest) Validate(v *validator.Validator) {
	v.Check(in.Area != "", "area", "must be provided")
	if in.Area != "" {
		v.Check(validator.In(in.Area, delivery.ServedAreas...), "area", "must be a served delivery area")
	}

	v.Check(len(in.Items) > 0, "items", "must not be empty")
	v.Check(len(in.Items) <= validator.MaxOrderItems, "items", fmt.Sprintf("must not contain more than %d items", validator.MaxOrderItems))

	dishIDs := make([]string, 0, len(in.Items))
	for _, it := range in.Items {
		v.Check(it.DishID != "", "items", "each item must include a dish_id")
		v.Check(it.Quantity >= 1 && it.Quantity <= validator.MaxItemQuantity,
			"items", fmt.Sprintf("quantity must be between 1 and %d", validator.MaxItemQuantity))
		dishIDs = append(dishIDs, it.DishID)
	}
	if len(dishIDs) > 0 {
		v.Check(validator.Unique(dishIDs), "items", "must not contain duplicate dish_id values")
	}
}

type updateOrderRequest struct {
	Status *string `json:"status"`
}

func (in *updateOrderRequest) Normalize() {
	if in.Status != nil {
		s := strings.TrimSpace(*in.Status)
		in.Status = &s
	}
}

func (in updateOrderRequest) Validate(v *validator.Validator) {
	v.Check(in.Status != nil && *in.Status != "", "status", "must be provided")
	if in.Status != nil && *in.Status != "" {
		v.Check(order.Status(*in.Status).Valid(), "status", "must be a valid order status")
	}
}

// createOrder places an order for the authenticated customer.
// @Summary      Place an order
// @Tags         orders
// @Accept       json
// @Produce      json
// @Security     bearerAuth
// @Param        body  body      createOrderRequest  true  "Order payload"
// @Success      201   {object}  OrderResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      403   {object}  ErrorResponse
// @Failure      422   {object}  ErrorResponse
// @Failure      429   {object}  ErrorResponse
// @Router       /orders [post]
func (app *application) createOrder(w http.ResponseWriter, r *http.Request) {
	var in createOrderRequest
	if err := app.decodeJSON(w, r, &in); err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	in.Normalize()

	v := validator.New()
	in.Validate(v)
	if !v.Valid() {
		app.failedValidation(w, r, v.Errors)
		return
	}

	claims, ok := claimsFrom(r.Context())
	if !ok {
		app.unauthorized(w, r, "")
		return
	}

	orderItems := make([]order.OrderItem, 0, len(in.Items))
	restaurantID := ""
	for _, it := range in.Items {
		d, err := app.dishes.ByID(r.Context(), it.DishID)
		if err != nil {
			v.AddError("items", fmt.Sprintf("unknown dish_id %q", it.DishID))
			app.failedValidation(w, r, v.Errors)
			return
		}
		if !d.IsAvailable {
			v.AddError("items", fmt.Sprintf("dish %q is currently unavailable", it.DishID))
			app.failedValidation(w, r, v.Errors)
			return
		}
		if restaurantID == "" {
			restaurantID = d.RestaurantID
		} else if d.RestaurantID != restaurantID {
			v.AddError("items", "all items in an order must belong to the same restaurant")
			app.failedValidation(w, r, v.Errors)
			return
		}
		orderItems = append(orderItems, order.OrderItem{
			DishID:     d.ID,
			Quantity:   it.Quantity,
			UnitSantim: d.PriceSantim,
		})
	}

	o, err := order.NewOrder(claims.Sub, restaurantID, in.Area, orderItems)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	if err := app.orders.Create(r.Context(), o); err != nil {
		app.handleError(w, r, err)
		return
	}

	app.enqueueOrderNotification(r.Context(), getRequestID(r.Context()), o, "order.created",
		fmt.Sprintf("order:%s:created", o.ID),
		"Order Confirmed — Addis Eats",
	)

	headers := make(http.Header)
	headers.Set("Location", fmt.Sprintf("/v1/orders/%s", o.ID))
	if err := app.writeJSON(w, http.StatusCreated, envelope{"data": o}, headers); err != nil {
		app.serverError(w, r, err)
	}
}

func (app *application) enqueueOrderNotification(ctx context.Context, reqID string, o order.Order, tmpl, key, subject string) {
	if app.outbox == nil {
		return
	}
	recipient := o.UserID
	if u, err := app.users.ByID(ctx, o.UserID); err == nil && u.Phone != "" {
		recipient = u.Phone
	}
	totalETB := fmt.Sprintf("%d.%02d", o.TotalSantim/100, o.TotalSantim%100)
	enqueued := app.outbox.Enqueue(notify.Notification{
		Key:       key,
		Recipient: recipient,
		Template:  tmpl,
		Subject:   subject,
		Data: map[string]any{
			"order_id":  o.ID,
			"status":    string(o.Status),
			"total_etb": totalETB,
		},
	})
	if enqueued && app.pool != nil {
		_ = app.pool.Submit(jobs.Job{
			Name:      "notify." + tmpl,
			RequestID: reqID,
			Run: func(c context.Context) error {
				app.outbox.Drain(c)
				return nil
			},
		})
	}
}

// listOrders lists orders scoped strictly by the caller's JWT role and subject.
// @Summary      List orders
// @Tags         orders
// @Produce      json
// @Security     bearerAuth
// @Param        status  query     string  false  "Filter by order status"
// @Param        page    query     int     false  "Page number (default 1)"
// @Param        limit   query     int     false  "Items per page (default 20, max 100)"
// @Success      200     {object}  OrderListResponse
// @Failure      400     {object}  ErrorResponse
// @Failure      401     {object}  ErrorResponse
// @Failure      403     {object}  ErrorResponse
// @Router       /orders [get]
func (app *application) listOrders(w http.ResponseWriter, r *http.Request) {
	claims, ok := claimsFrom(r.Context())
	if !ok {
		app.unauthorized(w, r, "")
		return
	}

	qs := r.URL.Query()
	status, err := readOptionalStatus(qs, "status")
	if err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	page, err := readPositiveInt(qs, "page", 1)
	if err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	limit, err := readPositiveInt(qs, "limit", 20)
	if err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	limit = min(limit, 100)

	f := order.Filter{Status: status}
	switch claims.Role {
	case user.RoleCustomer:
		f.UserID = claims.Sub
	case user.RoleCourier:
		f.CourierID = claims.Sub
	case user.RoleRestaurant:
		f.RestaurantID = claims.Sub
	default:
		app.forbidden(w, r)
		return
	}

	orders, total, err := app.orders.Page(r.Context(), f, page, limit)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	if err := app.writeJSON(w, http.StatusOK, envelope{
		"data": orders,
		"meta": newMeta(page, limit, total),
	}, nil); err != nil {
		app.serverError(w, r, err)
	}
}

// showOrder returns one order if owned by the caller, otherwise 404.
// @Summary      Get an order
// @Tags         orders
// @Produce      json
// @Security     bearerAuth
// @Param        id   path      string  true  "Order ID"
// @Success      200  {object}  OrderResponse
// @Failure      401  {object}  ErrorResponse
// @Failure      404  {object}  ErrorResponse
// @Router       /orders/{id} [get]
func (app *application) showOrder(w http.ResponseWriter, r *http.Request) {
	claims, ok := claimsFrom(r.Context())
	if !ok {
		app.unauthorized(w, r, "")
		return
	}

	o, err := app.orders.ByID(r.Context(), r.PathValue("id"))
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if !app.canViewOrder(claims, o) {
		app.notFound(w, r, "")
		return
	}

	if err := app.writeJSON(w, http.StatusOK, envelope{"data": o}, nil); err != nil {
		app.serverError(w, r, err)
	}
}

// updateOrder transitions an order status according to the role/state transition table.
// @Summary      Update order status
// @Tags         orders
// @Accept       json
// @Produce      json
// @Security     bearerAuth
// @Param        id    path      string              true  "Order ID"
// @Param        body  body      updateOrderRequest  true  "New status"
// @Success      200   {object}  OrderResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      404   {object}  ErrorResponse
// @Failure      422   {object}  ErrorResponse
// @Router       /orders/{id} [patch]
func (app *application) updateOrder(w http.ResponseWriter, r *http.Request) {
	var in updateOrderRequest
	if err := app.decodeJSON(w, r, &in); err != nil {
		app.badRequest(w, r, err.Error())
		return
	}
	in.Normalize()

	v := validator.New()
	in.Validate(v)
	if !v.Valid() {
		app.failedValidation(w, r, v.Errors)
		return
	}

	claims, ok := claimsFrom(r.Context())
	if !ok {
		app.unauthorized(w, r, "")
		return
	}

	o, err := app.orders.ByID(r.Context(), r.PathValue("id"))
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	if !app.canModifyOrder(claims, o) {
		app.notFound(w, r, "")
		return
	}

	next := order.Status(*in.Status)
	if !order.CanTransition(o.Status, next, claims.Role) {
		app.failedValidation(w, r, map[string]string{
			"status": fmt.Sprintf("cannot move from %s to %s", o.Status, next),
		})
		return
	}

	updated, err := app.orders.SetStatus(r.Context(), o.ID, next)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	if app.hub != nil {
		app.hub.BroadcastOrderStatus(updated.ID, string(updated.Status))
	}

	app.enqueueOrderNotification(r.Context(), getRequestID(r.Context()), updated, "order.status",
		fmt.Sprintf("order:%s:status:%s", updated.ID, updated.Status),
		fmt.Sprintf("Order %s is now %s", updated.ID, updated.Status),
	)

	if err := app.writeJSON(w, http.StatusOK, envelope{"data": updated}, nil); err != nil {
		app.serverError(w, r, err)
	}
}
