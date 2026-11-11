package service

import "context"

// PaymentCallback is the service-owned entry point for mock-bank results.
type PaymentCallback interface {
	// ProcessOrderPayment handles the result encoded in token under the selected
	// payment policy. A nil error confirms callback handling; callers must not
	// assume that every successful callback causes a new payment transition.
	ProcessOrderPayment(ctx context.Context, token string) error
}

var _ PaymentCallback = (*PaymentService)(nil)
