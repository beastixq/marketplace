package web

import (
	"fmt"
	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/shopspring/decimal"
	"net/http"
	"strconv"
	"time"
)

func (wh *WebHandler) SellerDashboard(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "seller")
	if user == nil {
		return
	}
	seller, err := wh.api(r).GetCurrentSeller(r.Context())
	if err != nil {
		var p *client.Error
		if !isAPIError(err, http.StatusNotFound, &p) {
			apiError(w, err)
			return
		}
	}
	data := map[string]any{"User": user, "HasSeller": seller != nil, "Error": r.URL.Query().Get("error"), "Success": r.URL.Query().Get("success")}
	if seller != nil {
		data["Seller"] = sellerModel(*seller)
		if s, err := wh.api(r).GetSellerStatistics(r.Context(), seller.ID, client.GetSellerStatisticsParams{DateFrom: time.Now().AddDate(-1, 0, 0), DateTo: time.Now()}); err == nil {
			data["Stats"] = statsModel(*s)
		}
	}
	wh.render(w, "seller", data)
}
func (wh *WebHandler) SellerCreate(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "seller") == nil {
		return
	}
	if _, err := wh.api(r).CreateSellerProfile(r.Context(), api.SellerCreate{CompanyName: r.FormValue("company_name"), Description: optionalString(r.FormValue("description"))}); err != nil {
		wh.redirectMessage(w, r, "/seller", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/seller"), http.StatusSeeOther)
}
func (wh *WebHandler) SellerUpdate(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "seller") == nil {
		return
	}
	seller, err := wh.api(r).GetCurrentSeller(r.Context())
	if err != nil {
		apiError(w, err)
		return
	}
	if _, err := wh.api(r).PatchSeller(r.Context(), seller.ID, api.SellerPatch{CompanyName: api.Set(r.FormValue("company_name")), Description: nullableField(r.FormValue("description"))}); err != nil {
		wh.redirectMessage(w, r, "/seller", "error", err.Error())
		return
	}
	wh.redirectMessage(w, r, "/seller", "success", "Profile updated")
}
func (wh *WebHandler) SellerOrders(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "seller")
	if user == nil {
		return
	}
	orders, err := wh.api(r).ListOrders(r.Context(), client.ListOrdersParams{Page: pageNumber(r), Limit: 50})
	if err != nil {
		apiError(w, err)
		return
	}
	wh.render(w, "seller-orders", map[string]any{"User": user, "Orders": orders.Items, "Error": r.URL.Query().Get("error"), "Page": orders.Page, "HasMore": orders.HasMore})
}
func (wh *WebHandler) SellerProducts(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "seller")
	if user == nil {
		return
	}
	seller, err := wh.api(r).GetCurrentSeller(r.Context())
	if err != nil {
		wh.redirectMessage(w, r, "/seller", "error", err.Error())
		return
	}
	p, err := wh.api(r).ListProducts(r.Context(), client.ListProductsParams{Page: pageNumber(r), Limit: 50, SellerID: seller.ID})
	if err != nil {
		apiError(w, err)
		return
	}
	products := make([]productView, 0, len(p.Items))
	// Collection responses have no per-item validator. Render each card from the
	// same detail response that supplies its delete form's validator.
	for _, v := range p.Items {
		detail, err := wh.api(r).GetProduct(r.Context(), v.ID)
		if err != nil {
			apiError(w, err)
			return
		}
		view := productModel(detail.Product)
		view.ETag = detail.ETag
		products = append(products, view)
	}
	wh.render(w, "seller-products", map[string]any{"User": user, "Products": products, "CategoryPicker": wh.categoryPickerData(r, "/seller/products", nil), "Error": r.URL.Query().Get("error"), "Page": p.Page, "HasMore": p.HasMore})
}
func formPrice(raw string) (string, error) {
	p, err := decimal.NewFromString(raw)
	if err != nil {
		return "", fmt.Errorf("Invalid price")
	}
	if !p.Equal(p.Truncate(2)) {
		return "", fmt.Errorf("Price must have at most two decimal places")
	}
	return p.StringFixed(2), nil
}
func (wh *WebHandler) SellerProductCreate(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "seller") == nil {
		return
	}
	ids, msg := parseRequiredCategoryIDs(r)
	if msg != "" {
		wh.redirectMessage(w, r, "/seller/products", "error", msg)
		return
	}
	price, err := formPrice(r.FormValue("price"))
	if err != nil {
		wh.redirectMessage(w, r, "/seller/products", "error", err.Error())
		return
	}
	stock, err := strconv.ParseInt(r.FormValue("stock_quantity"), 10, 64)
	if err != nil {
		wh.redirectMessage(w, r, "/seller/products", "error", "Invalid stock quantity")
		return
	}
	_, err = wh.api(r).CreateProduct(r.Context(), api.ProductCreate{Name: r.FormValue("name"), Description: optionalString(r.FormValue("description")), Price: price, StockQuantity: stock, CategoryIDs: ids})
	if err != nil {
		wh.redirectMessage(w, r, "/seller/products", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/seller/products"), http.StatusSeeOther)
}
func (wh *WebHandler) SellerProductEditPage(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "seller")
	if user == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	detail, err := wh.api(r).GetProduct(r.Context(), id)
	if err != nil {
		apiError(w, err)
		return
	}
	product := productModel(detail.Product)
	if !product.Managed {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	wh.render(w, "product-edit", map[string]any{"User": user, "Product": product, "ETag": detail.ETag, "CategoryPicker": wh.categoryPickerData(r, fmt.Sprintf("/seller/products/%d/edit", id), wh.productCategories(r, product.CategoryIDs)), "Error": ""})
}

type productForm struct {
	ID                   int64
	Name                 string
	Description          *string
	Price, StockQuantity string
}

func (wh *WebHandler) SellerProductEditSubmit(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "seller")
	if user == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	input := productForm{ID: id, Name: r.FormValue("name"), Description: optionalString(r.FormValue("description")), Price: r.FormValue("price"), StockQuantity: r.FormValue("stock_quantity")}
	ids, msg := parseRequiredCategoryIDs(r)
	etag := r.FormValue("etag")
	renderErr := func(msg string) {
		wh.render(w, "product-edit", map[string]any{"User": user, "Product": input, "ETag": etag, "CategoryPicker": wh.categoryPickerData(r, fmt.Sprintf("/seller/products/%d/edit", id), wh.productCategories(r, ids)), "Error": msg})
	}
	if msg != "" {
		renderErr(msg)
		return
	}
	if etag == "" {
		renderErr("Product version is missing. Reload the page before saving.")
		return
	}
	price, err := formPrice(input.Price)
	if err != nil {
		renderErr(err.Error())
		return
	}
	stock, err := strconv.ParseInt(input.StockQuantity, 10, 64)
	if err != nil {
		renderErr("Invalid stock quantity")
		return
	}
	_, err = wh.api(r).PatchProduct(r.Context(), id, etag, api.ProductPatch{Name: api.Set(input.Name), Description: nullableField(r.FormValue("description")), Price: api.Set(price), StockQuantity: api.Set(stock), CategoryIDs: api.Set(ids)})
	if err != nil {
		var p *client.Error
		if isAPIError(err, http.StatusPreconditionFailed, &p) {
			renderErr("This product changed since you opened it. Your input is preserved. Reload the product and review the changes before saving.")
			return
		}
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/seller/products"), http.StatusSeeOther)
}
func (wh *WebHandler) SellerProductDelete(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "seller") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if err := wh.api(r).DeleteProduct(r.Context(), id, r.FormValue("etag")); err != nil {
		wh.redirectMessage(w, r, "/seller/products", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/seller/products"), http.StatusSeeOther)
}
func (wh *WebHandler) SellerOrderShip(w http.ResponseWriter, r *http.Request) {
	wh.sellerOrderStatus(w, r, "shipped")
}
func (wh *WebHandler) SellerOrderDeliver(w http.ResponseWriter, r *http.Request) {
	wh.sellerOrderStatus(w, r, "delivered")
}
func (wh *WebHandler) sellerOrderStatus(w http.ResponseWriter, r *http.Request, status string) {
	if wh.requireRole(w, r, "seller") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if _, err := wh.api(r).PatchOrderStatus(r.Context(), id, api.OrderStatusPatch{Status: status}); err != nil {
		wh.redirectMessage(w, r, "/seller/orders", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/seller/orders"), http.StatusSeeOther)
}
