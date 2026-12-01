package web

import (
	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"net/http"
	"strconv"
)

func (wh *WebHandler) Orders(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "buyer", "admin")
	if user == nil {
		return
	}
	p, err := wh.api(r).ListOrders(r.Context(), client.ListOrdersParams{Page: pageNumber(r), Limit: 100})
	if err != nil {
		apiError(w, err)
		return
	}
	var current, completed []api.OrderRead
	for _, v := range p.Items {
		switch v.Status {
		case "pending", "paid", "shipped":
			current = append(current, v)
		case "delivered", "cancelled":
			completed = append(completed, v)
		}
	}
	tab := r.URL.Query().Get("tab")
	if tab != "completed" {
		tab = "current"
	}
	wh.render(w, "orders", map[string]any{"User": user, "CurrentOrders": current, "CompletedOrders": completed, "Tab": tab, "Payment": r.URL.Query().Get("payment"), "PaymentError": r.URL.Query().Get("payment_error"), "Error": r.URL.Query().Get("error"), "Page": p.Page, "HasMore": p.HasMore})
}
func (wh *WebHandler) OrderDetail(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "buyer", "seller", "admin")
	if user == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	order, err := wh.api(r).GetOrder(r.Context(), id)
	if err != nil {
		apiError(w, err)
		return
	}
	var seller *api.Seller
	if order.SellerID != nil {
		seller, _ = wh.api(r).GetSeller(r.Context(), *order.SellerID)
	}
	wh.render(w, "order-detail", map[string]any{"User": user, "Order": order, "Items": orderItems(order.Items), "Seller": seller, "Address": order.Address, "LegacyAddress": order.CheckedOutAt == nil, "Payment": r.URL.Query().Get("payment"), "PaymentError": r.URL.Query().Get("payment_error")})
}
func (wh *WebHandler) OrderPay(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	link, err := wh.api(r).GetOrderPaymentLink(r.Context(), id)
	if err != nil {
		wh.redirectMessage(w, r, "/orders/"+strconv.FormatInt(id, 10), "payment_error", err.Error())
		return
	}
	http.Redirect(w, r, link.PaymentURL, http.StatusSeeOther)
}
func (wh *WebHandler) OrderCancel(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer", "admin") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if _, err := wh.api(r).PatchOrderStatus(r.Context(), id, api.OrderStatusPatch{Status: "cancelled"}); err != nil {
		wh.redirectMessage(w, r, "/orders", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/orders"), http.StatusSeeOther)
}
