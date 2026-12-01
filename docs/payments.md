# Payments

Mock Bank is the payment gateway. `internal/adapter/payment` implements the
external gateway port; `internal/service/v2/orders.go` owns payment policy.
A buyer requests `GET /api/v2/orders/{order_id}/payment-link` for a pending,
unexpired owned order. The bank page at `/mock_bank/payment` submits its result
to the v2 callback `POST /api/v2/payment-callbacks/mock-bank`. The service locks
the order, checks its effective deadline, result and exact amount, and marks it
paid atomically. A decline, incorrect amount or expired deadline does not release
or consume stock. Repeated callbacks for completed/cancelled payment return success
without another transition.

Checkout persists `checked_out_at` and `payment_expires_at`; payment changes neither.
Historical orders lacking these fields retain their effective deadline computed
from creation time plus configured TTL. The same v2 service handles both kinds
of records, including expiration. There is no old payment service or v1 callback.

`cmd/api` owns the expiration worker and stops it before closing dependencies.
The worker rechecks pending state and deadline inside a transaction before
cancelling and releasing the reserved quantity. Physical stock changes on shipping.

The base URL `payment.gateway_url` can include a public path prefix. The adapter
appends `/mock_bank/payment`. When running behind NGINX, Compose supplies the
address through `PAYMENT_GATEWAY_URL`. The `payment.ttl` setting controls the
deadline, and `orders.expiration_check_interval` sets the worker interval.
See [OpenAPI](../api/openapi.yaml) for HTTP responses and
[order lifecycle](order-lifecycle.md) for domain rules.
