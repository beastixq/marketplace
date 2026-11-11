package v2

import (
	"net/http"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	legacyModel "github.com/beastixq/marketplace/internal/model"
	model "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/google/uuid"
)

func (h *Handler) CheckoutCart(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 || len(keys[0]) != 36 || uuid.Validate(keys[0]) != nil {
		problem(w, r, http.StatusBadRequest, "invalid_request", "Invalid or missing Idempotency-Key")
		return
	}
	input, ok := decodeBody[dto.CheckoutRequest](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.CheckoutCart(ctx, actor, model.CheckoutCommand{CartID: input.CartID, AddressID: input.AddressID, Key: keys[0]})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, mapCheckout(result))
}

func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	values := r.URL.Query()
	filter := model.OrderFilter{Page: pagination(r)}
	if raw := values.Get("status"); raw != "" {
		s := legacyModel.OrderStatus(raw)
		filter.Status = &s
	}
	result, err := h.service.ListOrders(ctx, actor, filter)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapOrder))
}

func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "order_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetOrder(ctx, actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapOrder(result))
}

func (h *Handler) PatchOrderStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "order_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.OrderStatusPatch](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.PatchOrderStatus(ctx, actor, id, legacyModel.OrderStatus(input.Status))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapOrder(result))
}

func (h *Handler) GetOrderPaymentLink(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "order_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetOrderPaymentLink(ctx, actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, dto.PaymentLink{OrderID: result.OrderID, PaymentURL: result.PaymentURL, ExpiresAt: result.ExpiresAt})
}

func (h *Handler) ProcessMockBankCallback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	input, ok := decodeBody[dto.PaymentCallback](h, w, r)
	if !ok {
		return
	}
	h.noContent(w, r, h.service.ProcessMockBankCallback(ctx, input.Token))
}
