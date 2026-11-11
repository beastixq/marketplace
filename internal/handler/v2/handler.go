package v2

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	"github.com/beastixq/marketplace/internal/middleware"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/shopspring/decimal"
)

type request struct {
	w          http.ResponseWriter
	r          *http.Request
	op         operation
	id         string
	actor      svc.Actor
	claims     m.TokenClaims
	resourceID int64
	page       d.Page
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request, id string, op operation) {
	w.Header().Set("Cache-Control", "no-store")
	req := request{w: w, r: r, op: op, id: id, page: d.Page{Page: 1, Limit: 20}}
	headers := r.Header.Values("Authorization")
	if len(headers) > 0 && (!op.public || op.optionalAuth) {
		if len(headers) != 1 {
			problem(w, r, http.StatusUnauthorized, "unauthorized", "Invalid bearer token")
			return
		}
		parts := strings.Fields(headers[0])
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			problem(w, r, http.StatusUnauthorized, "unauthorized", "Invalid bearer token")
			return
		}
		actor, claims, err := h.service.Authenticate(r.Context(), parts[1])
		if err != nil {
			h.fail(w, r, err)
			return
		}
		req.actor, req.claims = actor, claims
		middleware.PublishActor(r.Context(), claims)
	} else if !op.public {
		problem(w, r, http.StatusUnauthorized, "unauthorized", "Bearer token required")
		return
	}
	if err := validateQuery(r, op); err != nil {
		problem(w, r, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	idValue, err := pathID(r)
	if err != nil {
		problem(w, r, http.StatusBadRequest, "invalid_request", "Invalid resource ID")
		return
	}
	req.resourceID = idValue
	q := r.URL.Query()
	if q.Has("page") {
		req.page.Page, _ = strconv.Atoi(q.Get("page"))
	}
	if q.Has("limit") {
		req.page.Limit, _ = strconv.Atoi(q.Get("limit"))
	}
	if req.page.Page < 1 || req.page.Limit < 1 || int64(req.page.Page-1) > (int64(^uint64(0)>>1)/int64(req.page.Limit)) {
		problem(w, r, http.StatusBadRequest, "invalid_request", "Pagination exceeds supported range")
		return
	}
	switch id {
	case "registerUser", "issueToken", "revokeCurrentToken", "getCurrentUser", "getUser", "listUsers", "patchUser", "deleteUser", "changeCurrentPassword":
		h.identity(req)
	case "listCategories", "getCategory", "createCategory", "patchCategory", "deleteCategory", "createSellerProfile", "getCurrentSeller", "getSeller", "patchSeller", "deleteSeller", "listProducts", "getProduct", "createProduct", "patchProduct", "deleteProduct", "listProductPriceHistory":
		h.catalog(req)
	default:
		h.commerce(req)
	}
}
func (q request) ctx() context.Context { return q.r.Context() }
func body[T any](q request) (T, bool)  { var v T; ok := decodeBody(q.w, q.r, q.op, &v); return v, ok }
func output[A, B any](h *Handler, q request, v A, err error, mapper func(A) B) {
	if err != nil {
		h.fail(q.w, q.r, err)
		return
	}
	out := mapper(v)
	status := http.StatusOK
	switch q.id {
	case "registerUser", "issueToken", "createCategory", "createSellerProfile", "createProduct", "createCurrentAddress", "createCartItem", "checkoutCart", "createProductReview":
		status = http.StatusCreated
	}
	switch value := any(out).(type) {
	case dto.User:
		if q.id == "registerUser" {
			q.w.Header().Set("Location", "/api/v2/users/"+strconv.FormatInt(value.ID, 10))
		}
	case dto.Token:
		q.w.Header().Set("Location", "/api/v2/tokens/current")
	case dto.Category:
		if q.id == "createCategory" {
			q.w.Header().Set("Location", "/api/v2/categories/"+strconv.FormatInt(value.ID, 10))
		}
	case dto.Seller:
		if q.id == "createSellerProfile" {
			q.w.Header().Set("Location", "/api/v2/sellers/"+strconv.FormatInt(value.ID, 10))
		}
	case dto.ProductRead:
		if q.id == "createProduct" {
			q.w.Header().Set("Location", "/api/v2/products/"+strconv.FormatInt(value.ID, 10))
		}
	case dto.Address:
		if q.id == "createCurrentAddress" {
			q.w.Header().Set("Location", "/api/v2/users/me/addresses/"+strconv.FormatInt(value.ID, 10))
		}
	case dto.Review:
		if q.id == "createProductReview" {
			q.w.Header().Set("Location", "/api/v2/reviews/"+strconv.FormatInt(value.ID, 10))
		}
	case dto.CartItem:
		if q.id == "createCartItem" {
			q.w.Header().Set("Location", "/api/v2/users/me/cart/items/"+strconv.FormatInt(value.ProductID, 10))
		}
	}
	writeJSON(q.w, status, out)
}
func (h *Handler) empty(q request, err error) {
	if err != nil {
		h.fail(q.w, q.r, err)
		return
	}
	q.w.WriteHeader(http.StatusNoContent)
}
func (h *Handler) identity(q request) {
	ctx, a, id := q.ctx(), q.actor, q.resourceID
	switch q.id {
	case "registerUser":
		c, ok := body[dto.UserRegistration](q)
		if !ok {
			return
		}
		v, e := h.service.RegisterUser(ctx, d.UserRegistration{Email: c.Email, Password: c.Password, FullName: c.FullName, Phone: c.Phone, Role: m.UserRole(c.Role)})
		output(h, q, v, e, mapUser)
	case "issueToken":
		c, ok := body[dto.Credentials](q)
		if !ok {
			return
		}
		v, e := h.service.IssueToken(ctx, c.Email, c.Password)
		output(h, q, v, e, func(v d.Token) dto.Token {
			return dto.Token{AccessToken: v.AccessToken, TokenType: "Bearer", ExpiresAt: v.ExpiresAt}
		})
	case "revokeCurrentToken":
		h.empty(q, h.service.RevokeCurrentToken(ctx, q.claims))
	case "getCurrentUser":
		v, e := h.service.GetCurrentUser(ctx, a)
		output(h, q, v, e, mapUser)
	case "getUser":
		v, e := h.service.GetUser(ctx, a, id)
		output(h, q, v, e, mapUser)
	case "listUsers":
		f := d.UserFilter{Page: q.page, Search: q.r.URL.Query().Get("search")}
		if role := q.r.URL.Query().Get("role"); role != "" {
			r := m.UserRole(role)
			f.Role = &r
		}
		v, e := h.service.ListUsers(ctx, a, f)
		output(h, q, v, e, func(v d.List[d.User]) dto.UserPage { return mapPage(v, mapUser) })
	case "patchUser":
		c, ok := body[dto.UserPatch](q)
		if !ok {
			return
		}
		v, e := h.service.PatchUser(ctx, a, id, d.UserPatch{Email: field(c.Email), FullName: field(c.FullName), Phone: field(c.Phone), Role: roleField(c.Role)})
		output(h, q, v, e, mapUser)
	case "deleteUser":
		h.empty(q, h.service.DeleteUser(ctx, a, id))
	case "changeCurrentPassword":
		c, ok := body[dto.PasswordPatch](q)
		if !ok {
			return
		}
		h.empty(q, h.service.ChangeCurrentPassword(ctx, a, c.CurrentPassword, c.NewPassword))
	}
}
func (h *Handler) catalog(q request) {
	ctx, a, id := q.ctx(), q.actor, q.resourceID
	values := q.r.URL.Query()
	switch q.id {
	case "listCategories":
		f := d.CategoryFilter{Page: q.page, Search: values.Get("search")}
		if parent := values.Get("parent"); parent != "" {
			if parent == "root" {
				f.Root = true
			} else {
				v, _ := strconv.ParseInt(parent, 10, 64)
				f.ParentID = &v
			}
		}
		v, e := h.service.ListCategories(ctx, f)
		output(h, q, v, e, func(v d.List[d.Category]) dto.CategoryPage { return mapPage(v, mapCategory) })
	case "getCategory":
		v, e := h.service.GetCategory(ctx, id)
		output(h, q, v, e, mapCategory)
	case "createCategory":
		c, ok := body[dto.CategoryCreate](q)
		if !ok {
			return
		}
		v, e := h.service.CreateCategory(ctx, a, d.CategoryCreate{Name: c.Name, ParentID: c.ParentID, Description: c.Description})
		output(h, q, v, e, mapCategory)
	case "patchCategory":
		c, ok := body[dto.CategoryPatch](q)
		if !ok {
			return
		}
		v, e := h.service.PatchCategory(ctx, a, id, d.CategoryPatch{Name: field(c.Name), ParentID: field(c.ParentID), Description: field(c.Description)})
		output(h, q, v, e, mapCategory)
	case "deleteCategory":
		h.empty(q, h.service.DeleteCategory(ctx, a, id))
	case "createSellerProfile":
		c, ok := body[dto.SellerCreate](q)
		if !ok {
			return
		}
		v, e := h.service.CreateSellerProfile(ctx, a, d.SellerCreate{CompanyName: c.CompanyName, Description: c.Description})
		output(h, q, v, e, mapSeller)
	case "getCurrentSeller":
		v, e := h.service.GetCurrentSeller(ctx, a)
		output(h, q, v, e, mapSeller)
	case "getSeller":
		v, e := h.service.GetSeller(ctx, id)
		output(h, q, v, e, mapSeller)
	case "patchSeller":
		c, ok := body[dto.SellerPatch](q)
		if !ok {
			return
		}
		v, e := h.service.PatchSeller(ctx, a, id, d.SellerPatch{CompanyName: field(c.CompanyName), Description: field(c.Description)})
		output(h, q, v, e, mapSeller)
	case "deleteSeller":
		h.empty(q, h.service.DeleteSeller(ctx, a, id))
	case "listProducts":
		f := d.ProductFilter{Page: q.page, Search: values.Get("name"), SortingOrder: values.Get("sorting_order")}
		if raw := values.Get("category_ids"); raw != "" {
			for _, item := range strings.Split(raw, ",") {
				i, _ := strconv.ParseInt(item, 10, 64)
				f.CategoryIDs = append(f.CategoryIDs, i)
			}
		}
		if raw := values.Get("seller_id"); raw != "" {
			i, _ := strconv.ParseInt(raw, 10, 64)
			f.SellerID = &i
		}
		if raw := values.Get("min_price"); raw != "" {
			p, _ := decimal.NewFromString(raw)
			f.MinPrice = &p
		}
		if raw := values.Get("max_price"); raw != "" {
			p, _ := decimal.NewFromString(raw)
			f.MaxPrice = &p
		}
		if f.MinPrice != nil && f.MaxPrice != nil && f.MinPrice.GreaterThan(*f.MaxPrice) {
			problem(q.w, q.r, http.StatusBadRequest, "invalid_request", "min_price must not exceed max_price")
			return
		}
		q.w.Header().Set("Vary", "Authorization")
		v, e := h.service.ListProducts(ctx, a, f)
		output(h, q, v, e, func(v d.List[d.ProductView]) dto.ProductPage { return mapPage(v, mapProduct) })
	case "getProduct":
		v, e := h.service.GetProduct(ctx, a, id)
		if e == nil {
			q.w.Header().Set("ETag", v.ETag)
			q.w.Header().Set("Vary", "Authorization")
		}
		output(h, q, v, e, mapProduct)
	case "createProduct":
		c, ok := body[dto.AdminProductCreate](q)
		if !ok {
			return
		}
		p, _ := decimal.NewFromString(c.Price)
		cmd := d.ProductCreate{Name: c.Name, Description: c.Description, Price: p, StockQuantity: int(c.StockQuantity), CategoryIDs: c.CategoryIDs}
		if c.SellerID != 0 {
			cmd.SellerID = &c.SellerID
		}
		v, e := h.service.CreateProduct(ctx, a, cmd)
		if e == nil {
			q.w.Header().Set("ETag", v.ETag)
		}
		output(h, q, v, e, mapProduct)
	case "patchProduct":
		pre, e := ifMatch(q.r)
		if e != nil {
			h.fail(q.w, q.r, e)
			return
		}
		c, ok := body[dto.ProductPatch](q)
		if !ok {
			return
		}
		v, e := h.service.PatchProduct(ctx, a, id, pre, d.ProductPatch{Name: field(c.Name), Description: field(c.Description), Price: priceField(c.Price), StockQuantity: intField(c.StockQuantity), CategoryIDs: field(c.CategoryIDs)})
		if e == nil {
			q.w.Header().Set("ETag", v.ETag)
		}
		output(h, q, v, e, mapProduct)
	case "deleteProduct":
		pre, e := ifMatch(q.r)
		if e != nil {
			h.fail(q.w, q.r, e)
			return
		}
		h.empty(q, h.service.DeleteProduct(ctx, a, id, pre))
	case "listProductPriceHistory":
		f := d.HistoryFilter{Page: q.page}
		if raw := values.Get("date_from"); raw != "" {
			v, _ := time.Parse(time.RFC3339, raw)
			f.From = &v
		}
		if raw := values.Get("date_to"); raw != "" {
			v, _ := time.Parse(time.RFC3339, raw)
			f.To = &v
		}
		if f.From != nil && f.To != nil && !f.From.Before(*f.To) {
			problem(q.w, q.r, http.StatusBadRequest, "invalid_request", "date_from must precede date_to")
			return
		}
		v, e := h.service.ListProductPriceHistory(ctx, id, f)
		output(h, q, v, e, func(v d.List[d.PriceHistory]) dto.PriceHistoryPage { return mapPage(v, mapHistory) })
	}
}
