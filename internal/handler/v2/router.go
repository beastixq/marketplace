package v2

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/beastixq/marketplace/api"
	"github.com/beastixq/marketplace/internal/middleware"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/go-chi/chi/v5"
)

func NewRouter(service *svc.Service, logger *slog.Logger, readOnly bool, publicPrefix string) (http.Handler, error) {
	if service == nil {
		return nil, fmt.Errorf("v2 router requires a service")
	}
	if logger == nil {
		logger = slog.Default()
	}
	validator, err := newValidator(api.Specification)
	if err != nil {
		return nil, fmt.Errorf("create v2 request validator: %w", err)
	}
	h := &Handler{service: service, logger: logger, validator: validator}
	r := chi.NewRouter()
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		problem(w, r, http.StatusNotFound, "resource_not_found", "Resource not found")
	})
	r.Use(unsupportedMethods)

	// Each path has a 405 fallback with its allowed methods. This also keeps
	// /users/me and /sellers/me from falling through to identifier routes.
	r.Handle("/api/v2/users", methodNotAllowed("GET, POST"))
	r.Handle("/api/v2/users/me", methodNotAllowed("GET"))
	r.Handle("/api/v2/users/me/password", methodNotAllowed("PATCH"))
	r.Handle("/api/v2/users/{user_id}", methodNotAllowed("DELETE, GET, PATCH"))
	r.Handle("/api/v2/tokens", methodNotAllowed("POST"))
	r.Handle("/api/v2/tokens/confirmations", methodNotAllowed("POST"))
	r.Handle("/api/v2/account-recoveries", methodNotAllowed("POST"))
	r.Handle("/api/v2/account-recoveries/confirmations", methodNotAllowed("POST"))
	r.Handle("/api/v2/tokens/current", methodNotAllowed("DELETE"))
	r.Handle("/api/v2/sellers", methodNotAllowed("POST"))
	r.Handle("/api/v2/sellers/me", methodNotAllowed("GET"))
	r.Handle("/api/v2/sellers/{seller_id}", methodNotAllowed("DELETE, GET, PATCH"))
	r.Handle("/api/v2/sellers/{seller_id}/statistics", methodNotAllowed("GET"))
	r.Handle("/api/v2/categories", methodNotAllowed("GET, POST"))
	r.Handle("/api/v2/categories/{category_id}", methodNotAllowed("DELETE, GET, PATCH"))
	r.Handle("/api/v2/products", methodNotAllowed("GET, POST"))
	r.Handle("/api/v2/products/{product_id}", methodNotAllowed("DELETE, GET, PATCH"))
	r.Handle("/api/v2/products/{product_id}/price-history", methodNotAllowed("GET"))
	r.Handle("/api/v2/products/{product_id}/reviews", methodNotAllowed("GET, POST"))
	r.Handle("/api/v2/products/{product_id}/review-eligibility", methodNotAllowed("GET"))
	r.Handle("/api/v2/users/me/addresses", methodNotAllowed("GET, POST"))
	r.Handle("/api/v2/users/me/addresses/{address_id}", methodNotAllowed("DELETE, GET, PATCH"))
	r.Handle("/api/v2/users/me/cart", methodNotAllowed("GET"))
	r.Handle("/api/v2/users/me/cart/items", methodNotAllowed("POST"))
	r.Handle("/api/v2/users/me/cart/items/{product_id}", methodNotAllowed("DELETE, PATCH"))
	r.Handle("/api/v2/orders", methodNotAllowed("GET, POST"))
	r.Handle("/api/v2/orders/{order_id}", methodNotAllowed("GET, PATCH"))
	r.Handle("/api/v2/orders/{order_id}/payment-link", methodNotAllowed("GET"))
	r.Handle("/api/v2/payment-callbacks/mock-bank", methodNotAllowed("POST"))
	r.Handle("/api/v2/reviews", methodNotAllowed("GET"))
	r.Handle("/api/v2/reviews/{review_id}", methodNotAllowed("DELETE, GET, PATCH"))
	r.Handle("/api/v2/reports/platform", methodNotAllowed("GET"))
	r.Handle("/api/v2/reports/order-dynamics", methodNotAllowed("GET"))
	r.Handle("/api/v2/reports/category-sales", methodNotAllowed("GET"))

	// Public resources
	r.Group(func(r chi.Router) {
		r.Use(h.validateRequest)

		// Users
		r.Post("/api/v2/users", h.RegisterUser)

		// Tokens
		r.Post("/api/v2/tokens", h.IssueToken)
		r.Post("/api/v2/tokens/confirmations", h.ConfirmToken)
		r.Post("/api/v2/account-recoveries", h.RequestAccountRecovery)
		r.Post("/api/v2/account-recoveries/confirmations", h.ConfirmAccountRecovery)

		// Sellers
		r.Get("/api/v2/sellers/{seller_id}", h.GetSeller)

		// Categories
		r.Get("/api/v2/categories", h.ListCategories)
		r.Get("/api/v2/categories/{category_id}", h.GetCategory)

		// Products
		r.Get("/api/v2/products/{product_id}/price-history", h.ListProductPriceHistory)
		r.Get("/api/v2/products/{product_id}/reviews", h.ListProductReviews)

		// Payment callbacks
		r.Post("/api/v2/payment-callbacks/mock-bank", h.ProcessMockBankCallback)
	})

	// Authenticated resources
	r.Group(func(r chi.Router) {
		r.Use(h.requiredAuth, h.validateRequest)

		// Users
		r.Get("/api/v2/users", h.ListUsers)
		r.Get("/api/v2/users/me", h.GetCurrentUser)
		r.Patch("/api/v2/users/me/password", h.ChangeCurrentPassword)
		r.Get("/api/v2/users/{user_id}", h.GetUser)
		r.Patch("/api/v2/users/{user_id}", h.PatchUser)
		r.Delete("/api/v2/users/{user_id}", h.DeleteUser)

		// Tokens
		r.Delete("/api/v2/tokens/current", h.RevokeCurrentToken)

		// Sellers
		r.Post("/api/v2/sellers", h.CreateSellerProfile)
		r.Get("/api/v2/sellers/me", h.GetCurrentSeller)
		r.Patch("/api/v2/sellers/{seller_id}", h.PatchSeller)
		r.Delete("/api/v2/sellers/{seller_id}", h.DeleteSeller)
		r.Get("/api/v2/sellers/{seller_id}/statistics", h.GetSellerStatistics)

		// Categories
		r.Post("/api/v2/categories", h.CreateCategory)
		r.Patch("/api/v2/categories/{category_id}", h.PatchCategory)
		r.Delete("/api/v2/categories/{category_id}", h.DeleteCategory)

		// Products
		r.Post("/api/v2/products", h.CreateProduct)
		r.Patch("/api/v2/products/{product_id}", h.PatchProduct)
		r.Delete("/api/v2/products/{product_id}", h.DeleteProduct)
		r.Post("/api/v2/products/{product_id}/reviews", h.CreateProductReview)
		r.Get("/api/v2/products/{product_id}/review-eligibility", h.GetProductReviewEligibility)

		// Addresses
		r.Get("/api/v2/users/me/addresses", h.ListCurrentAddresses)
		r.Post("/api/v2/users/me/addresses", h.CreateCurrentAddress)
		r.Get("/api/v2/users/me/addresses/{address_id}", h.GetCurrentAddress)
		r.Patch("/api/v2/users/me/addresses/{address_id}", h.PatchCurrentAddress)
		r.Delete("/api/v2/users/me/addresses/{address_id}", h.DeleteCurrentAddress)

		// Cart
		r.Get("/api/v2/users/me/cart", h.GetCurrentCart)
		r.Post("/api/v2/users/me/cart/items", h.CreateCartItem)
		r.Patch("/api/v2/users/me/cart/items/{product_id}", h.PatchCartItem)
		r.Delete("/api/v2/users/me/cart/items/{product_id}", h.DeleteCartItem)

		// Orders
		r.Get("/api/v2/orders", h.ListOrders)
		r.Post("/api/v2/orders", h.CheckoutCart)
		r.Get("/api/v2/orders/{order_id}", h.GetOrder)
		r.Patch("/api/v2/orders/{order_id}", h.PatchOrderStatus)
		r.Get("/api/v2/orders/{order_id}/payment-link", h.GetOrderPaymentLink)

		// Reviews
		r.Get("/api/v2/reviews", h.ListReviews)
		r.Get("/api/v2/reviews/{review_id}", h.GetReview)
		r.Patch("/api/v2/reviews/{review_id}", h.PatchReview)
		r.Delete("/api/v2/reviews/{review_id}", h.DeleteReview)

		// Reports
		r.Get("/api/v2/reports/platform", h.GetPlatformReport)
		r.Get("/api/v2/reports/order-dynamics", h.GetOrderDynamicsReport)
		r.Get("/api/v2/reports/category-sales", h.GetCategorySalesReport)
	})

	// Catalog reads with optional authentication
	r.Group(func(r chi.Router) {
		r.Use(h.optionalAuth, h.validateRequest)

		// Products
		r.Get("/api/v2/products", h.ListProducts)
		r.Get("/api/v2/products/{product_id}", h.GetProduct)
	})

	var routes http.Handler = r
	if readOnly {
		routes = readOnlyRequests(routes)
	}
	return middleware.ActorHolder()(middleware.RequestLogger(logger)(h.transport(routes, publicPrefix))), nil
}

func methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		problem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	}
}

// None of the API routes supports OPTIONS. Route other unsupported verbs through
// that fallback so chi can also return the resource's Allow for extension verbs.
func unsupportedMethods(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete:
		default:
			chi.RouteContext(r.Context()).RouteMethod = http.MethodOptions
		}
		next.ServeHTTP(w, r)
	})
}
