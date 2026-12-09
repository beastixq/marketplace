package v2

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	model "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/shopspring/decimal"
)

func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	values := r.URL.Query()
	filter := model.ProductFilter{Page: pagination(r), Search: values.Get("name"), SortingOrder: values.Get("sorting_order")}
	if raw := values.Get("category_ids"); raw != "" {
		for _, item := range strings.Split(raw, ",") {
			i, _ := strconv.ParseInt(item, 10, 64)
			filter.CategoryIDs = append(filter.CategoryIDs, i)
		}
	}
	if raw := values.Get("seller_id"); raw != "" {
		i, _ := strconv.ParseInt(raw, 10, 64)
		filter.SellerID = &i
	}
	if raw := values.Get("min_price"); raw != "" {
		p, _ := decimal.NewFromString(raw)
		filter.MinPrice = &p
	}
	if raw := values.Get("max_price"); raw != "" {
		p, _ := decimal.NewFromString(raw)
		filter.MaxPrice = &p
	}
	if filter.MinPrice != nil && filter.MaxPrice != nil && filter.MinPrice.GreaterThan(*filter.MaxPrice) {
		problem(w, r, http.StatusBadRequest, "invalid_request", "min_price must not exceed max_price")
		return
	}
	w.Header().Set("Vary", "Authorization")
	result, err := h.service.ListProducts(ctx, actor, filter)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapProduct))
}

func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "product_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetProduct(ctx, actor, id)
	if err == nil {
		w.Header().Set("ETag", result.ETag)
		w.Header().Set("Vary", "Authorization")
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapProduct(result))
}

func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.AdminProductCreate](h, w, r)
	if !ok {
		return
	}
	p, _ := decimal.NewFromString(input.Price)
	cmd := model.ProductCreate{Name: input.Name, Description: input.Description, Price: p, StockQuantity: int(input.StockQuantity), CategoryIDs: input.CategoryIDs}
	if input.SellerID != 0 {
		cmd.SellerID = &input.SellerID
	}
	result, err := h.service.CreateProduct(ctx, actor, cmd)
	if err == nil {
		w.Header().Set("ETag", result.ETag)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", publicPath(r, "/api/v2/products/"+strconv.FormatInt(result.Product.ID, 10)))
	writeJSON(w, http.StatusCreated, mapProduct(result))
}

func (h *Handler) PatchProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "product_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	pre, err := ifMatch(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	input, ok := decodeBody[dto.ProductPatch](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.PatchProduct(ctx, actor, id, pre, model.ProductPatch{Name: field(input.Name), Description: field(input.Description), Price: priceField(input.Price), StockQuantity: intField(input.StockQuantity), CategoryIDs: field(input.CategoryIDs)})
	if err == nil {
		w.Header().Set("ETag", result.ETag)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapProduct(result))
}

func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "product_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	pre, err := ifMatch(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.noContent(w, r, h.service.DeleteProduct(ctx, actor, id, pre))
}

func (h *Handler) ListProductPriceHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "product_id")
	if !ok {
		return
	}
	ctx := r.Context()
	values := r.URL.Query()
	filter := model.HistoryFilter{Page: pagination(r)}
	if raw := values.Get("date_from"); raw != "" {
		result, _ := time.Parse(time.RFC3339, raw)
		filter.From = &result
	}
	if raw := values.Get("date_to"); raw != "" {
		result, _ := time.Parse(time.RFC3339, raw)
		filter.To = &result
	}
	if filter.From != nil && filter.To != nil && !filter.From.Before(*filter.To) {
		problem(w, r, http.StatusBadRequest, "invalid_request", "date_from must precede date_to")
		return
	}
	result, err := h.service.ListProductPriceHistory(ctx, id, filter)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapHistory))
}
