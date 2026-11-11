package v2

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	"github.com/beastixq/marketplace/internal/middleware"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *svc.Service
	logger  *slog.Logger
}

func NewRouter(service *svc.Service, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	h := &Handler{service: service, logger: logger}
	r := chi.NewRouter()
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		problem(w, r, http.StatusNotFound, "resource_not_found", "Resource not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		methods := []string{}
		for _, op := range operations {
			if pathMatches(op.path, r.URL.Path) {
				methods = append(methods, op.method)
			}
		}
		sort.Strings(methods)
		if len(methods) > 0 {
			w.Header().Set("Allow", strings.Join(methods, ", "))
		}
		problem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	})
	// Each operation has a typed dispatch branch; registration uses the canonical
	// path/method metadata to keep method and validation rules together.
	for id, op := range operations {
		id, op := id, op
		r.MethodFunc(op.method, op.path, func(w http.ResponseWriter, r *http.Request) { h.serve(w, r, id, op) })
	}
	transport := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.ErrorContext(req.Context(), "v2 panic recovered", "panic", recovered, "path", req.URL.Path)
				problem(w, req, http.StatusInternalServerError, "internal_error", "Internal Server Error")
			}
		}()
		// Prefer a literal resource over an identifier placeholder before checking
		// the method, so /users/me cannot fall through to /users/{user_id}.
		best := -1
		methods := []string{}
		for _, op := range operations {
			if !pathMatches(op.path, req.URL.Path) {
				continue
			}
			score := len(strings.Split(op.path, "/")) - strings.Count(op.path, "{")
			if score > best {
				best = score
				methods = nil
			}
			if score == best {
				methods = append(methods, op.method)
			}
		}
		if best >= 0 {
			supported := false
			for _, method := range methods {
				if method == req.Method {
					supported = true
				}
			}
			if !supported {
				sort.Strings(methods)
				w.Header().Set("Allow", strings.Join(methods, ", "))
				problem(w, req, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
				return
			}
		}
		r.ServeHTTP(w, req)
	})
	return middleware.ActorHolder()(middleware.RequestLogger(logger)(transport))
}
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
	_ = json.NewEncoder(w).Encode(dto.Problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Detail: detail, Instance: r.URL.Path, Code: code, Errors: violations})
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
func pathID(r *http.Request) (int64, error) {
	for _, name := range []string{"product_id", "category_id", "seller_id", "user_id", "address_id", "order_id", "review_id"} {
		if raw := chi.URLParam(r, name); raw != "" {
			id, e := strconv.ParseInt(raw, 10, 64)
			if e != nil || id < 1 {
				return 0, errors.New("invalid ID")
			}
			return id, nil
		}
	}
	return 0, nil
}
func ifMatch(r *http.Request) (d.ProductPrecondition, error) {
	values := r.Header.Values("If-Match")
	if len(values) == 0 {
		return d.ProductPrecondition{}, svc.ErrMissingIfMatch
	}
	raw := strings.Join(values, ",")
	if strings.Trim(raw, " \t") == "" {
		return d.ProductPrecondition{}, svc.ErrInvalidIfMatch
	}
	tags := []string{}
	for {
		raw = strings.Trim(raw, " \t")
		weak := strings.HasPrefix(raw, "W/")
		if weak {
			raw = raw[2:]
		}
		if len(raw) == 0 || raw[0] != '"' {
			return d.ProductPrecondition{}, svc.ErrInvalidIfMatch
		}
		end := strings.IndexByte(raw[1:], '"')
		if end < 0 {
			return d.ProductPrecondition{}, svc.ErrInvalidIfMatch
		}
		end++
		tag := raw[:end+1]
		for _, c := range tag[1 : len(tag)-1] {
			if c < 0x21 || c == 0x7f {
				return d.ProductPrecondition{}, svc.ErrInvalidIfMatch
			}
		}
		if !weak {
			tags = append(tags, tag)
		}
		raw = strings.Trim(raw[end+1:], " \t")
		if raw == "" {
			break
		}
		if raw[0] != ',' || strings.Trim(raw[1:], " \t") == "" {
			return d.ProductPrecondition{}, svc.ErrInvalidIfMatch
		}
		raw = raw[1:]
	}
	return d.ProductPrecondition{Tags: tags}, nil
}

func pathMatches(pattern, path string) bool {
	a, b := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(a) != len(b) {
		return false
	}
	for i, part := range a {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") && b[i] != "" {
			continue
		}
		if part != b[i] {
			return false
		}
	}
	return true
}
