package v2

import (
	"context"
	"fmt"
	"net/http"

	api "github.com/beastixq/marketplace/internal/api/v2"
)

type ProductResult struct {
	Product api.ProductRead
	ETag    string
	Header  http.Header
}
type CheckoutResult struct {
	api.CheckoutResult
	Header http.Header
}

func (c *Client) RegisterUser(ctx context.Context, body api.UserRegistration) (*api.User, error) {
	var v api.User
	_, err := c.do(ctx, http.MethodPost, "/api/v2/users", nil, body, nil, &v)
	return &v, err
}

// LoginResult describes the two successful responses of POST /tokens:
// either a bearer token or an outstanding email confirmation.
type LoginResult struct {
	api.Token
	ChallengeID string `json:"challenge_id"`
}

func (c *Client) IssueToken(ctx context.Context, body api.Credentials) (*LoginResult, error) {
	var v LoginResult
	_, err := c.do(ctx, http.MethodPost, "/api/v2/tokens", nil, body, nil, &v)
	return &v, err
}
func (c *Client) ConfirmToken(ctx context.Context, body api.ChallengeConfirmation) (*api.Token, error) {
	var v api.Token
	_, err := c.do(ctx, http.MethodPost, "/api/v2/tokens/confirmations", nil, body, nil, &v)
	return &v, err
}
func (c *Client) RequestAccountRecovery(ctx context.Context, body api.AccountRecoveryRequest) error {
	_, err := c.do(ctx, http.MethodPost, "/api/v2/account-recoveries", nil, body, nil, nil)
	return err
}
func (c *Client) ConfirmAccountRecovery(ctx context.Context, body api.AccountRecoveryConfirmation) error {
	_, err := c.do(ctx, http.MethodPost, "/api/v2/account-recoveries/confirmations", nil, body, nil, nil)
	return err
}
func (c *Client) RevokeCurrentToken(ctx context.Context) error {
	_, err := c.do(ctx, http.MethodDelete, "/api/v2/tokens/current", nil, nil, nil, nil)
	return err
}
func (c *Client) GetCurrentUser(ctx context.Context) (*api.User, error) {
	var v api.User
	_, err := c.do(ctx, http.MethodGet, "/api/v2/users/me", nil, nil, nil, &v)
	return &v, err
}
func (c *Client) ChangeCurrentPassword(ctx context.Context, body api.PasswordPatch) error {
	_, err := c.do(ctx, http.MethodPatch, "/api/v2/users/me/password", nil, body, nil, nil)
	return err
}
func (c *Client) ListUsers(ctx context.Context, p ListUsersParams) (*api.UserPage, error) {
	var v api.UserPage
	_, err := c.do(ctx, http.MethodGet, "/api/v2/users", p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) GetUser(ctx context.Context, id int64) (*api.User, error) {
	var v api.User
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/users/%d", id), nil, nil, nil, &v)
	return &v, err
}
func (c *Client) PatchUser(ctx context.Context, id int64, body api.UserPatch) (*api.User, error) {
	var v api.User
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/users/%d", id), nil, body, nil, &v)
	return &v, err
}
func (c *Client) DeleteUser(ctx context.Context, id int64) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/users/%d", id), nil, nil, nil, nil)
	return err
}
func (c *Client) ListCategories(ctx context.Context, p ListCategoriesParams) (*api.CategoryPage, error) {
	var v api.CategoryPage
	_, err := c.do(ctx, http.MethodGet, "/api/v2/categories", p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) GetCategory(ctx context.Context, id int64) (*api.Category, error) {
	var v api.Category
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/categories/%d", id), nil, nil, nil, &v)
	return &v, err
}
func (c *Client) CreateCategory(ctx context.Context, body api.CategoryCreate) (*api.Category, error) {
	var v api.Category
	_, err := c.do(ctx, http.MethodPost, "/api/v2/categories", nil, body, nil, &v)
	return &v, err
}
func (c *Client) PatchCategory(ctx context.Context, id int64, body api.CategoryPatch) (*api.Category, error) {
	var v api.Category
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/categories/%d", id), nil, body, nil, &v)
	return &v, err
}
func (c *Client) DeleteCategory(ctx context.Context, id int64) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/categories/%d", id), nil, nil, nil, nil)
	return err
}
func (c *Client) ListProducts(ctx context.Context, p ListProductsParams) (*api.ProductPage, error) {
	var v api.ProductPage
	_, err := c.do(ctx, http.MethodGet, "/api/v2/products", p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) GetProduct(ctx context.Context, id int64) (*ProductResult, error) {
	return c.product(ctx, http.MethodGet, fmt.Sprintf("/api/v2/products/%d", id), nil, nil)
}
func (c *Client) CreateProduct(ctx context.Context, body api.ProductCreate) (*ProductResult, error) {
	return c.product(ctx, http.MethodPost, "/api/v2/products", body, nil)
}

// CreateAdminProduct is the admin branch of the createProduct request union.
func (c *Client) CreateAdminProduct(ctx context.Context, body api.AdminProductCreate) (*ProductResult, error) {
	return c.product(ctx, http.MethodPost, "/api/v2/products", body, nil)
}
func (c *Client) PatchProduct(ctx context.Context, id int64, etag string, body api.ProductPatch) (*ProductResult, error) {
	return c.product(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/products/%d", id), body, http.Header{"If-Match": []string{etag}})
}
func (c *Client) DeleteProduct(ctx context.Context, id int64, etag string) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/products/%d", id), nil, nil, http.Header{"If-Match": []string{etag}}, nil)
	return err
}
func (c *Client) product(ctx context.Context, method, path string, body any, h http.Header) (*ProductResult, error) {
	var v api.ProductRead
	headers, err := c.do(ctx, method, path, nil, body, h, &v)
	return &ProductResult{Product: v, ETag: headers.Get("ETag"), Header: headers}, err
}
func (c *Client) ListProductPriceHistory(ctx context.Context, id int64, p ListProductPriceHistoryParams) (*api.PriceHistoryPage, error) {
	var v api.PriceHistoryPage
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/products/%d/price-history", id), p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) ListProductReviews(ctx context.Context, id int64, p ListProductReviewsParams) (*api.ReviewPage, error) {
	var v api.ReviewPage
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/products/%d/reviews", id), p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) GetProductReviewEligibility(ctx context.Context, id int64) (*api.ReviewEligibility, error) {
	var v api.ReviewEligibility
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/products/%d/review-eligibility", id), nil, nil, nil, &v)
	return &v, err
}
func (c *Client) CreateProductReview(ctx context.Context, id int64, body api.ReviewCreate) (*api.Review, error) {
	var v api.Review
	_, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/v2/products/%d/reviews", id), nil, body, nil, &v)
	return &v, err
}
func (c *Client) CreateSellerProfile(ctx context.Context, body api.SellerCreate) (*api.Seller, error) {
	var v api.Seller
	_, err := c.do(ctx, http.MethodPost, "/api/v2/sellers", nil, body, nil, &v)
	return &v, err
}
func (c *Client) GetCurrentSeller(ctx context.Context) (*api.Seller, error) {
	var v api.Seller
	_, err := c.do(ctx, http.MethodGet, "/api/v2/sellers/me", nil, nil, nil, &v)
	return &v, err
}
func (c *Client) GetSeller(ctx context.Context, id int64) (*api.Seller, error) {
	var v api.Seller
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/sellers/%d", id), nil, nil, nil, &v)
	return &v, err
}
func (c *Client) PatchSeller(ctx context.Context, id int64, body api.SellerPatch) (*api.Seller, error) {
	var v api.Seller
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/sellers/%d", id), nil, body, nil, &v)
	return &v, err
}
func (c *Client) DeleteSeller(ctx context.Context, id int64) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/sellers/%d", id), nil, nil, nil, nil)
	return err
}
func (c *Client) ListCurrentAddresses(ctx context.Context, p ListCurrentAddressesParams) (*api.AddressPage, error) {
	var v api.AddressPage
	_, err := c.do(ctx, http.MethodGet, "/api/v2/users/me/addresses", p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) GetCurrentAddress(ctx context.Context, id int64) (*api.Address, error) {
	var v api.Address
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/users/me/addresses/%d", id), nil, nil, nil, &v)
	return &v, err
}
func (c *Client) CreateCurrentAddress(ctx context.Context, body api.AddressCreate) (*api.Address, error) {
	var v api.Address
	_, err := c.do(ctx, http.MethodPost, "/api/v2/users/me/addresses", nil, body, nil, &v)
	return &v, err
}
func (c *Client) PatchCurrentAddress(ctx context.Context, id int64, body api.AddressPatch) (*api.Address, error) {
	var v api.Address
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/users/me/addresses/%d", id), nil, body, nil, &v)
	return &v, err
}
func (c *Client) DeleteCurrentAddress(ctx context.Context, id int64) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/users/me/addresses/%d", id), nil, nil, nil, nil)
	return err
}
func (c *Client) GetCurrentCart(ctx context.Context) (*api.Cart, error) {
	var v api.Cart
	_, err := c.do(ctx, http.MethodGet, "/api/v2/users/me/cart", nil, nil, nil, &v)
	return &v, err
}
func (c *Client) CreateCartItem(ctx context.Context, body api.CartItemCreate) (*api.CartItem, error) {
	var v api.CartItem
	_, err := c.do(ctx, http.MethodPost, "/api/v2/users/me/cart/items", nil, body, nil, &v)
	return &v, err
}
func (c *Client) PatchCartItem(ctx context.Context, id int64, body api.QuantityPatch) (*api.CartItem, error) {
	var v api.CartItem
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/users/me/cart/items/%d", id), nil, body, nil, &v)
	return &v, err
}
func (c *Client) DeleteCartItem(ctx context.Context, id int64) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/users/me/cart/items/%d", id), nil, nil, nil, nil)
	return err
}
func (c *Client) CheckoutCart(ctx context.Context, key string, body api.CheckoutRequest) (*CheckoutResult, error) {
	var v api.CheckoutResult
	h, err := c.do(ctx, http.MethodPost, "/api/v2/orders", nil, body, http.Header{"Idempotency-Key": []string{key}}, &v)
	return &CheckoutResult{CheckoutResult: v, Header: h}, err
}
func (c *Client) ListOrders(ctx context.Context, p ListOrdersParams) (*api.OrderPage, error) {
	var v api.OrderPage
	_, err := c.do(ctx, http.MethodGet, "/api/v2/orders", p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) GetOrder(ctx context.Context, id int64) (*api.OrderRead, error) {
	var v api.OrderRead
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/orders/%d", id), nil, nil, nil, &v)
	return &v, err
}
func (c *Client) PatchOrderStatus(ctx context.Context, id int64, body api.OrderStatusPatch) (*api.OrderRead, error) {
	var v api.OrderRead
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/orders/%d", id), nil, body, nil, &v)
	return &v, err
}
func (c *Client) GetOrderPaymentLink(ctx context.Context, id int64) (*api.PaymentLink, error) {
	var v api.PaymentLink
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/orders/%d/payment-link", id), nil, nil, nil, &v)
	return &v, err
}
func (c *Client) ProcessMockBankCallback(ctx context.Context, body api.PaymentCallback) error {
	_, err := c.do(ctx, http.MethodPost, "/api/v2/payment-callbacks/mock-bank", nil, body, nil, nil)
	return err
}
func (c *Client) ListReviews(ctx context.Context, p ListReviewsParams) (*api.ReviewPage, error) {
	var v api.ReviewPage
	_, err := c.do(ctx, http.MethodGet, "/api/v2/reviews", p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) GetReview(ctx context.Context, id int64) (*api.Review, error) {
	var v api.Review
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/reviews/%d", id), nil, nil, nil, &v)
	return &v, err
}
func (c *Client) PatchReview(ctx context.Context, id int64, body api.ReviewPatch) (*api.Review, error) {
	var v api.Review
	_, err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/reviews/%d", id), nil, body, nil, &v)
	return &v, err
}
func (c *Client) DeleteReview(ctx context.Context, id int64) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/reviews/%d", id), nil, nil, nil, nil)
	return err
}
func (c *Client) GetSellerStatistics(ctx context.Context, id int64, p GetSellerStatisticsParams) (*api.SellerStatistics, error) {
	var v api.SellerStatistics
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v2/sellers/%d/statistics", id), p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) GetPlatformReport(ctx context.Context) (*api.PlatformReport, error) {
	var v api.PlatformReport
	_, err := c.do(ctx, http.MethodGet, "/api/v2/reports/platform", nil, nil, nil, &v)
	return &v, err
}
func (c *Client) GetOrderDynamicsReport(ctx context.Context, p GetOrderDynamicsReportParams) (*api.OrderDynamicsPage, error) {
	var v api.OrderDynamicsPage
	_, err := c.do(ctx, http.MethodGet, "/api/v2/reports/order-dynamics", p.query(), nil, nil, &v)
	return &v, err
}
func (c *Client) GetCategorySalesReport(ctx context.Context, p GetCategorySalesReportParams) (*api.CategorySalesPage, error) {
	var v api.CategorySalesPage
	_, err := c.do(ctx, http.MethodGet, "/api/v2/reports/category-sales", p.query(), nil, nil, &v)
	return &v, err
}
