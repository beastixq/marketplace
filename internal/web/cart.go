package web

import (
	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/beastixq/marketplace/internal/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"net/http"
	"strconv"
	"time"
)

type cartItemDisplay struct {
	model.OrderItem
	ProductName string
	UnitPrice   decimal.Decimal
	TotalPrice  string
	DeletedAt   *time.Time
}

func cartItems(items []api.CartItem) []cartItemDisplay {
	display := make([]cartItemDisplay, 0, len(items))
	for _, v := range items {
		display = append(display, cartItemDisplay{OrderItem: model.OrderItem{ProductID: v.ProductID, Quantity: int(v.Quantity), PriceAtPurchase: money(v.UnitPrice)}, ProductName: v.Name, UnitPrice: money(v.UnitPrice), TotalPrice: v.LineAmount, DeletedAt: v.DeletedAt})
	}
	return display
}
func orderItems(items []api.OrderItem) []cartItemDisplay {
	display := make([]cartItemDisplay, 0, len(items))
	for _, v := range items {
		display = append(display, cartItemDisplay{OrderItem: model.OrderItem{ProductID: v.ProductID, Quantity: int(v.Quantity), PriceAtPurchase: money(v.PriceAtPurchase)}, ProductName: v.Name, UnitPrice: money(v.PriceAtPurchase), TotalPrice: v.LineAmount})
	}
	return display
}
func checkoutKey() string { return uuid.NewString() }
func (wh *WebHandler) Cart(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "buyer")
	if user == nil {
		return
	}
	cart, err := wh.api(r).GetCurrentCart(r.Context())
	if err != nil {
		var p *client.Error
		if !isAPIError(err, http.StatusNotFound, &p) {
			apiError(w, err)
			return
		}
		wh.render(w, "cart", map[string]any{"User": user, "Error": r.URL.Query().Get("error"), "HasCart": false})
		return
	}
	var addresses []api.Address
	for page := 1; ; page++ {
		p, err := wh.api(r).ListCurrentAddresses(r.Context(), client.ListCurrentAddressesParams{Page: page, Limit: 100})
		if err != nil {
			apiError(w, err)
			return
		}
		addresses = append(addresses, p.Items...)
		if !p.HasMore {
			break
		}
	}

	deleted := false
	for _, v := range cart.Items {
		if v.DeletedAt != nil {
			deleted = true
		}
	}
	wh.render(w, "cart", map[string]any{"User": user, "Cart": cart, "Items": cartItems(cart.Items), "CartTotal": cart.TotalAmount, "HasCart": true, "Addresses": addresses, "Error": r.URL.Query().Get("error"), "HasDeletedItems": deleted, "CheckoutKey": checkoutKey()})
}
func (wh *WebHandler) CartAdd(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer") == nil {
		return
	}
	id, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid product ID", http.StatusBadRequest)
		return
	}
	qty, err := strconv.ParseInt(r.FormValue("quantity"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid quantity", http.StatusBadRequest)
		return
	}
	_, err = wh.api(r).CreateCartItem(r.Context(), api.CartItemCreate{ProductID: id, Quantity: qty})
	path := "/products/" + strconv.FormatInt(id, 10)
	if err != nil {
		var p *client.Error
		if isAPIError(err, http.StatusConflict, &p) && p.Code == "cart_item_exists" {
			wh.redirectMessage(w, r, path, "notice", "already-in-cart")
			return
		}
		wh.redirectMessage(w, r, path, "review_error", "Could not add the product to your cart. Please try again.")
		return
	}
	wh.redirectMessage(w, r, path, "notice", "added-to-cart")
}
func (wh *WebHandler) CartRemoveItem(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if err := wh.api(r).DeleteCartItem(r.Context(), id); err != nil {
		wh.redirectMessage(w, r, "/cart", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/cart"), http.StatusSeeOther)
}
func (wh *WebHandler) CartUpdateQuantity(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	qty, err := strconv.ParseInt(r.FormValue("quantity"), 10, 64)
	if err != nil {
		wh.redirectMessage(w, r, "/cart", "error", "Invalid quantity")
		return
	}
	if _, err := wh.api(r).PatchCartItem(r.Context(), id, api.QuantityPatch{Quantity: qty}); err != nil {
		wh.redirectMessage(w, r, "/cart", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/cart"), http.StatusSeeOther)
}
func (wh *WebHandler) CartCheckout(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "buyer")
	if user == nil {
		return
	}
	cartID, err := strconv.ParseInt(r.FormValue("cart_id"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid cart ID", http.StatusBadRequest)
		return
	}
	addressRaw := r.FormValue("address_id")
	addressID, err := strconv.ParseInt(addressRaw, 10, 64)
	if err != nil {
		http.Error(w, "Invalid address ID", http.StatusBadRequest)
		return
	}
	key := r.FormValue("idempotency_key")
	if key == "" {
		http.Error(w, "Checkout key is required", http.StatusBadRequest)
		return
	}
	// A retry retains its original request and key. An edited address starts a new attempt.
	if previous := r.FormValue("key_address"); previous != "" && previous != addressRaw {
		key = checkoutKey()
	}
	if previous := r.FormValue("key_cart_id"); previous != "" && previous != r.FormValue("cart_id") {
		key = checkoutKey()
	}
	_, err = wh.api(r).CheckoutCart(r.Context(), key, api.CheckoutRequest{CartID: cartID, AddressID: addressID})
	if err != nil {
		wh.render(w, "cart", map[string]any{"User": user, "Error": "Checkout failed: " + err.Error(), "CheckoutRetry": true, "CheckoutKey": key, "CheckoutCartID": cartID, "CheckoutAddressID": addressRaw})
		return
	}
	http.Redirect(w, r, wh.webPath("/orders"), http.StatusSeeOther)
}
