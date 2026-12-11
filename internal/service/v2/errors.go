package v2

import (
	"errors"
	"fmt"
)

var (
	ErrBadRequest             = errors.New("bad_request")
	ErrCartNotFound           = fmt.Errorf("cart_not_found: %w", ErrNotFound)
	ErrCartItemExists         = fmt.Errorf("cart_item_exists: %w", ErrConflict)
	ErrCartEmpty              = fmt.Errorf("cart_empty: %w", ErrConflict)
	ErrNotFound               = errors.New("not_found")
	ErrForbidden              = errors.New("forbidden")
	ErrUnauthorized           = errors.New("unauthorized")
	ErrAuthMailUnavailable    = errors.New("auth_mail_unavailable")
	ErrValidation             = errors.New("validation_error")
	ErrConflict               = errors.New("conflict")
	ErrInsufficientStock      = errors.New("insufficient_stock")
	ErrStaleProduct           = errors.New("stale_product")
	ErrMissingIfMatch         = errors.New("missing_if_match")
	ErrInvalidIfMatch         = errors.New("invalid_if_match")
	ErrKeyMismatch            = errors.New("idempotency_key_mismatch")
	ErrCheckoutInProgress     = errors.New("checkout_in_progress")
	ErrInvalidTransition      = errors.New("invalid_transition")
	ErrPaymentExpired         = errors.New("payment_expired")
	ErrPaymentRejected        = errors.New("payment_rejected")
	ErrPaymentDeclined        = fmt.Errorf("payment_declined: %w", ErrPaymentRejected)
	ErrPaymentAmountMismatch  = fmt.Errorf("payment_amount_mismatch: %w", ErrPaymentRejected)
	ErrStockBelowReserved     = fmt.Errorf("stock_below_reserved: %w", ErrConflict)
	ErrReviewPurchaseRequired = errors.New("review_purchase_required")
	ErrReviewAlreadyExists    = errors.New("review_already_exists")
)
