package v2

import (
	"encoding/json"
	"errors"
	"net/http"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func problem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	writeProblem(w, r, status, code, detail, nil)
}
func writeProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string, violations []dto.Violation) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(dto.Problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Detail: detail, Instance: publicPath(r, r.URL.Path), Code: code, Errors: violations})
}
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	for _, item := range []struct {
		err    error
		status int
		code   string
	}{
		{svc.ErrBadRequest, http.StatusBadRequest, "invalid_request"},
		{svc.ErrStockBelowReserved, http.StatusConflict, "stock_below_reserved"},
		{svc.ErrPaymentDeclined, http.StatusUnprocessableEntity, "payment_declined"},
		{svc.ErrPaymentAmountMismatch, http.StatusUnprocessableEntity, "payment_amount_mismatch"},
		{svc.ErrCartNotFound, http.StatusNotFound, "cart_not_found"},
		{svc.ErrCartItemExists, http.StatusConflict, "cart_item_exists"},
		{svc.ErrCartEmpty, http.StatusConflict, "cart_empty"},
		{svc.ErrUnauthorized, http.StatusUnauthorized, "unauthorized"},
		{svc.ErrAuthMailUnavailable, http.StatusServiceUnavailable, "auth_mail_unavailable"},
		{svc.ErrForbidden, http.StatusForbidden, "forbidden"},
		{svc.ErrNotFound, http.StatusNotFound, "resource_not_found"},
		{svc.ErrValidation, http.StatusUnprocessableEntity, "validation_failed"},
		{svc.ErrConflict, http.StatusConflict, "resource_conflict"},
		{svc.ErrInsufficientStock, http.StatusConflict, "insufficient_stock"},
		{svc.ErrStaleProduct, http.StatusPreconditionFailed, "product_version_mismatch"},
		{svc.ErrMissingIfMatch, http.StatusPreconditionRequired, "if_match_required"},
		{svc.ErrInvalidIfMatch, http.StatusBadRequest, "invalid_request"},
		{svc.ErrKeyMismatch, http.StatusConflict, "idempotency_key_reused"},
		{svc.ErrCheckoutInProgress, http.StatusConflict, "checkout_in_progress"},
		{svc.ErrInvalidTransition, http.StatusConflict, "order_transition_invalid"},
		{svc.ErrPaymentExpired, http.StatusGone, "payment_expired"},
		{svc.ErrPaymentRejected, http.StatusUnprocessableEntity, "payment_declined"},
		{svc.ErrReviewPurchaseRequired, http.StatusForbidden, "review_not_eligible"},
		{svc.ErrReviewAlreadyExists, http.StatusConflict, "review_exists"},
	} {
		if errors.Is(err, item.err) {
			status, code = item.status, item.code
			break
		}
	}
	if status == http.StatusInternalServerError && h.logger != nil {
		h.logger.Error("v2 request failed", "error", err, "path", r.URL.Path)
	}
	problem(w, r, status, code, http.StatusText(status))
}

func (h *Handler) noContent(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
