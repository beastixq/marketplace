// Package v2 implements application policy independently of HTTP and persistence.
package v2

import (
	"context"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/beastixq/marketplace/internal/port"
	"github.com/beastixq/marketplace/internal/service"
	"time"
)

type UserRepo interface {
	// GetUser returns an active user including its password hash for application authentication; absent/deleted is ErrNotFound.
	GetUser(context.Context, int64) (d.User, error)
	// LockUser returns an active user under an exclusive transaction lock; missing
	// or deleted users return ErrNotFound. Call only inside WithinTx.
	LockUser(context.Context, int64) (d.User, error)
	// FindUserByEmail returns an active authentication record; absence is ErrNotFound.
	FindUserByEmail(context.Context, string) (d.User, error)
	// ListUsers applies all filters with AND and returns only active users in ID order.
	ListUsers(context.Context, d.UserFilter) (d.List[d.User], error)
	// InsertUser persists a prehashed user and returns generated fields; uniqueness conflicts are ErrConflict.
	InsertUser(context.Context, d.User) (d.User, error)
	// SaveUser replaces a locked active record and returns the saved version; never resurrects deleted users.
	SaveUser(context.Context, d.User) (d.User, error)
	// DeleteUser soft-deletes an active user; histories remain; absent/deleted is ErrNotFound.
	DeleteUser(context.Context, int64) error
}

// AuthRepo persists login state. State changes and challenge replacement run
// under the user lock in WithinTx. SMTP acceptance is recorded by challenge ID.
type AuthRepo interface {
	// GetAuthState returns ErrNotFound if no attempts have been recorded yet.
	GetAuthState(context.Context, int64) (d.AuthState, error)
	SaveAuthState(context.Context, d.AuthState) error
	// GetAuthChallenge returns the most recent challenge for the given purpose.
	GetAuthChallenge(context.Context, int64, d.ChallengePurpose) (d.AuthChallenge, error)
	// FindAuthChallenge identifies the owner; re-read under the user lock before confirmation.
	FindAuthChallenge(context.Context, string) (d.AuthChallenge, error)
	// SaveAuthChallenge replaces the previous challenge of the same purpose.
	SaveAuthChallenge(context.Context, d.AuthChallenge) error
	// MarkAuthChallengeSent records SMTP acceptance after commit, only for the
	// exact challenge; a replaced or deleted challenge returns ErrNotFound.
	MarkAuthChallengeSent(context.Context, string) error
	// Deletion is idempotent.
	DeleteAuthChallenges(context.Context, int64) error
}

type AuthMailer interface {
	// SendCode delivers one confirmation to the account's email without
	// writing the raw code to application logs.
	SendCode(context.Context, string, d.ChallengePurpose, string, string, time.Time) error
}
type SellerRepo interface {
	// GetSeller returns the existing profile by profile ID, including owner ID for policy checks.
	GetSeller(context.Context, int64) (d.Seller, error)
	// FindSellerByUser reads a profile without creating it; missing is ErrNotFound.
	FindSellerByUser(context.Context, int64) (d.Seller, error)
	// InsertSeller creates one profile per owner; duplicate is ErrConflict.
	InsertSeller(context.Context, d.Seller) (d.Seller, error)
	// SaveSeller saves the existing profile; ownership is validated by the application.
	SaveSeller(context.Context, d.Seller) (d.Seller, error)
	// DeleteSeller removes a profile only if persistence integrity permits; dependencies return ErrConflict.
	DeleteSeller(context.Context, int64) error
}
type CategoryRepo interface {
	// GetCategory returns the existing category; missing is ErrNotFound.
	GetCategory(context.Context, int64) (d.Category, error)
	// ListCategories combines search and direct-parent filters and sorts by ID ascending.
	ListCategories(context.Context, d.CategoryFilter) (d.List[d.Category], error)
	// InsertCategory persists nullable parent/description; duplicate names return ErrConflict.
	InsertCategory(context.Context, d.Category) (d.Category, error)
	// SaveCategory replaces the category, including explicit nullable fields; missing is ErrNotFound.
	SaveCategory(context.Context, d.Category) (d.Category, error)
	// DeleteCategory deletes the category; data-integrity dependencies may return ErrConflict.
	DeleteCategory(context.Context, int64) error
}
type ProductRepo interface {
	// GetProduct returns a coherent aggregate with category IDs and revision, including deleted products; policy remains with the caller.
	GetProduct(context.Context, int64) (d.Product, error)
	// LockProducts returns existing rows (including deleted rows) in ID order under
	// transaction locks. The caller must verify cardinality and active status.
	LockProducts(context.Context, []int64) ([]d.Product, error)
	// ListProducts returns coherent aggregates matching AND filters and OR category IDs; price ties sort by ID in the selected direction.
	ListProducts(context.Context, d.ProductFilter) (d.List[d.Product], error)
	// InsertProduct atomically persists product/category links and returns the current aggregate and revision.
	InsertProduct(context.Context, d.Product) (d.Product, error)
	// SaveProduct compares expectedRevision atomically; mismatch is ErrStaleProduct.
	SaveProduct(context.Context, d.Product, int64) (d.Product, error)
	// DeleteProduct soft-deletes only the expected revision; stale revision returns ErrStaleProduct.
	DeleteProduct(context.Context, int64, int64) error
	// ListProductPriceHistory returns optional bounded history ordered changed_at DESC, id DESC.
	ListProductPriceHistory(context.Context, int64, d.HistoryFilter) (d.List[d.PriceHistory], error)
}
type AddressRepo interface {
	// GetAddress returns the existing address including owner ID; it makes no authorization decision.
	GetAddress(context.Context, int64) (d.Address, error)
	// ListAddresses returns only the supplied owner addresses, sorted by ID ascending.
	ListAddresses(context.Context, int64, d.Page) (d.List[d.Address], error)
	// InsertAddress persists the owned address and enforces the unique default-address invariant atomically.
	InsertAddress(context.Context, d.Address) (d.Address, error)
	// SaveAddress persists the full address, including false is_default, without altering order snapshots.
	SaveAddress(context.Context, d.Address) (d.Address, error)
	// DeleteAddress removes an address; existing order references return ErrConflict.
	DeleteAddress(context.Context, int64) error
}
type ReviewRepo interface {
	// GetReview projects the current public author name, including for soft-deleted authors; missing is ErrNotFound.
	GetReview(context.Context, int64) (d.Review, error)
	// ListReviews combines optional owner/product filters and sorts created_at DESC, id DESC.
	ListReviews(context.Context, d.ReviewFilter) (d.List[d.Review], error)
	// HasDeliveredPurchase is true only for a matching product in an order currently delivered.
	HasDeliveredPurchase(context.Context, int64, int64) (bool, error)
	// InsertReview creates a review and returns its projection; duplicates return ErrReviewAlreadyExists.
	InsertReview(context.Context, d.Review) (d.Review, error)
	// SaveReview persists rating/comment, including explicit null comment, and returns the projection.
	SaveReview(context.Context, d.Review) (d.Review, error)
	// DeleteReview removes a review and atomically maintains product/seller ratings; missing is ErrNotFound.
	DeleteReview(context.Context, int64) error
}
type OrderRepo interface {
	// GetCart reads the existing draft; missing drafts return ErrNotFound.
	// lock=true serializes mutations and requires a transaction.
	GetCart(context.Context, int64, bool) (d.Cart, error)
	// EnsureCart creates or locks the unique draft inside a mutation transaction.
	EnsureCart(context.Context, int64) (d.Cart, error)
	// SetCartItem inserts only when create=true (duplicate ErrConflict), otherwise updates only (missing ErrNotFound); never reserves stock.
	SetCartItem(context.Context, int64, int64, int, bool) error
	// DeleteCartItem removes one product from the locked draft; missing is ErrNotFound and inventory stays unchanged.
	DeleteCartItem(context.Context, int64, int64) error
	// GetOrder returns a coherent order/items aggregate; lock=true locks the order in the current transaction. Legacy address stays unresolved with AddressID set.
	GetOrder(context.Context, int64, bool) (d.Order, error)
	// ListOrders applies service-provided ownership scope, excludes drafts, and orders created_at DESC, id DESC.
	ListOrders(context.Context, d.OrderFilter) (d.List[d.Order], error)
	// CompleteCheckout persists service-computed orders, consumes the locked draft,
	// and reserves products atomically. Single seller preserves cart ID/created_at.
	CompleteCheckout(context.Context, d.Cart, []d.Order) ([]d.Order, error)
	// TransitionOrder persists the target status and exactly the supplied inventory
	// deltas for a locked order. It never derives business effects from status.
	TransitionOrder(context.Context, d.Order, m.OrderStatus, []d.InventoryDelta) (d.Order, error)
	// ListExpiredOrders returns pending IDs with effective deadline <= now; the caller must lock and recheck.
	ListExpiredOrders(context.Context, time.Time) ([]int64, error)
	// TryCheckoutGuard takes a transaction-scoped nonblocking key guard.
	TryCheckoutGuard(context.Context, int64, string) (bool, error)
	// GetReceipt reads the stored immutable result before any draft lookup; the caller verifies the completion-based 24h lifetime.
	GetReceipt(context.Context, int64, string) (d.Receipt, error)
	// InsertReceipt persists the successful result in the checkout transaction under its key guard; unexpired results cannot be replaced.
	InsertReceipt(context.Context, d.Receipt) error
}
type ReportRepo interface {
	// SellerStatistics aggregates paid/shipped/delivered over [From,To); an empty range returns zero totals and nil top product.
	SellerStatistics(context.Context, int64, d.DateRange) (d.SellerStatistics, error)
	// PlatformReport returns active resource counts and paid/shipped/delivered revenue without personal contact data.
	PlatformReport(context.Context) (d.PlatformReport, error)
	// OrderDynamics groups all non-draft orders in UTC over [From,To), with paid/shipped/delivered revenue; period_start ASC.
	OrderDynamics(context.Context, d.ReportFilter) (d.List[d.DynamicsPoint], error)
	// CategorySales aggregates paid/shipped/delivered over [From,To), counting each product category; revenue DESC, category ID ASC.
	CategorySales(context.Context, d.ReportFilter) (d.List[d.CategorySales], error)
}

// Repository aggregates independently scoped ports for transaction composition.
// WithinTx propagates a transaction through ctx and rolls back on callback errors.
type Repository interface {
	UserRepo
	AuthRepo
	SellerRepo
	CategoryRepo
	ProductRepo
	AddressRepo
	ReviewRepo
	OrderRepo
	ReportRepo
	WithinTx(context.Context, func(context.Context) error) error
}
type Revocations interface {
	// Contains must check authoritative storage; failures fail authorization closed.
	Contains(context.Context, string) (bool, error)
	Add(context.Context, string, time.Duration) error
}

// ReceiptCache accelerates successful receipt replay. PostgreSQL remains the
// source of truth; all cache errors fall back to the repository.
type ReceiptCache interface {
	Get(context.Context, int64, string) (d.Receipt, error)
	Put(context.Context, d.Receipt, time.Duration) error
}

type Clock interface{ Now() time.Time }
type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

type Config struct {
	ProductCache       ProductCache
	ProductMetadata    ProductMetadataReader
	ReceiptCache       ReceiptCache
	BcryptCost         int
	JWTSecret          string
	TokenTTL           time.Duration
	PaymentTTL         time.Duration
	Clock              Clock
	EmailRequired      bool
	AuthMaxAttempts    int
	AuthLockDuration   time.Duration
	AuthCodeTTL        time.Duration
	AuthResendInterval time.Duration
	AuthMailer         AuthMailer
}
type Service struct {
	repo        Repository
	revocations Revocations
	gateway     port.PaymentGateway
	config      Config
}

func New(repo Repository, revocations Revocations, gateway port.PaymentGateway, cfg Config) *Service {
	if cfg.BcryptCost == 0 {
		cfg.BcryptCost = 10
	}
	if cfg.Clock == nil {
		cfg.Clock = realClock{}
	}
	if cfg.TokenTTL <= 0 {
		cfg.TokenTTL = 24 * time.Hour
	}
	if cfg.PaymentTTL <= 0 {
		cfg.PaymentTTL = 30 * time.Minute
	}
	if cfg.AuthMaxAttempts <= 0 {
		cfg.AuthMaxAttempts = 5
	}
	if cfg.AuthLockDuration <= 0 {
		cfg.AuthLockDuration = 15 * time.Minute
	}
	if cfg.AuthCodeTTL <= 0 {
		cfg.AuthCodeTTL = 5 * time.Minute
	}
	if cfg.AuthResendInterval <= 0 {
		cfg.AuthResendInterval = time.Minute
	}
	return &Service{repo: repo, revocations: revocations, gateway: gateway, config: cfg}
}

type Actor = service.Actor
