package v2

import (
	"net/http"
	"strconv"

	dto "github.com/beastixq/marketplace/internal/api/v2"
)

func (h *Handler) GetCurrentCart(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetCurrentCart(ctx, actor)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapCart(result))
}

func (h *Handler) CreateCartItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.CartItemCreate](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.CreateCartItem(ctx, actor, input.ProductID, int(input.Quantity))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", publicPath(r, "/api/v2/users/me/cart/items/"+strconv.FormatInt(result.ProductID, 10)))
	writeJSON(w, http.StatusCreated, mapCartItem(result))
}

func (h *Handler) PatchCartItem(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "product_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.QuantityPatch](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.PatchCartItem(ctx, actor, id, int(input.Quantity))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapCartItem(result))
}

func (h *Handler) DeleteCartItem(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "product_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	h.noContent(w, r, h.service.DeleteCartItem(ctx, actor, id))
}
