// Package v2 contains domain aggregates and commands for the v2 application.
package v2

import (
	m "github.com/beastixq/marketplace/internal/model"
	"github.com/shopspring/decimal"
	"time"
)

// Field distinguishes an omitted change, an explicit null, and a value.
type Field[T any] struct {
	Set   bool
	Null  bool
	Value T
}
type Page struct {
	Page  int
	Limit int
}
type List[T any] struct {
	HasMore bool
	Items   []T
	Total   int64
	Page    int
	Limit   int
}
type User = m.User
type Seller = m.Seller
type Address = m.Address
type Category = m.Category
type PriceHistory = m.ProductPriceHistory

type Product struct {
	m.Product
	CategoryIDs []int64
	Revision    int64
}

// ProductPrecondition contains concrete strong tags parsed by the transport.
type ProductPrecondition struct{ Tags []string }

// ProductView carries the service visibility decision; transports must omit
// inventory fields unless Managed is true.

type ProductView struct {
	Product Product
	Managed bool
	ETag    string
}
type Review struct {
	m.Review
	AuthorName string
}
type CartItem struct {
	ProductID  int64
	SellerID   int64
	Name       string
	Quantity   int
	UnitPrice  decimal.Decimal
	LineAmount decimal.Decimal
	DeletedAt  *time.Time
}
type Cart struct {
	ID          int64
	BuyerID     int64
	CreatedAt   time.Time
	Items       []CartItem
	TotalAmount decimal.Decimal
}
type OrderItem struct {
	ProductID       int64
	Name            string
	Quantity        int
	PriceAtPurchase decimal.Decimal
	LineAmount      decimal.Decimal
}
type AddressSnapshot struct {
	ID        int64
	City      string
	Street    string
	House     string
	ZipCode   string
	IsDefault bool
}
type PaymentPolicy string

const (
	PolicyLegacy PaymentPolicy = "legacy"
	PolicyV2     PaymentPolicy = "v2"
)

// A nil CheckedOutAt identifies a legacy read; strict checkout results always
// carry both the immutable snapshot and checkout timestamp.
type Order struct {
	AddressID        *int64
	ID               int64
	BuyerID          int64
	SellerID         *int64
	Address          *AddressSnapshot
	Status           m.OrderStatus
	Items            []OrderItem
	TotalAmount      decimal.Decimal
	CreatedAt        time.Time
	CheckedOutAt     *time.Time
	PaymentExpiresAt time.Time
	PaymentPolicy    PaymentPolicy
}
type CheckoutResult struct {
	Orders   []Order
	Replayed bool
}
type Receipt struct {
	BuyerID     int64
	Key         string
	CartID      int64
	AddressID   int64
	CompletedAt time.Time
	Result      CheckoutResult
}
type Token struct {
	AccessToken string
	ExpiresAt   time.Time
	ChallengeID string
}
type PaymentLink struct {
	OrderID    int64
	PaymentURL string
	ExpiresAt  time.Time
}

type UserRegistration struct {
	Email    string
	Password string
	FullName string
	Phone    *string
	Role     m.UserRole
}
type UserPatch struct {
	Email    Field[string]
	FullName Field[string]
	Phone    Field[string]
	Role     Field[m.UserRole]
}
type SellerCreate struct {
	CompanyName string
	Description *string
}
type SellerPatch struct {
	CompanyName Field[string]
	Description Field[string]
}
type CategoryCreate struct {
	Name        string
	ParentID    *int64
	Description *string
}
type CategoryPatch struct {
	Name        Field[string]
	ParentID    Field[int64]
	Description Field[string]
}
type ProductCreate struct {
	SellerID      *int64
	Name          string
	Description   *string
	Price         decimal.Decimal
	StockQuantity int
	CategoryIDs   []int64
}
type ProductPatch struct {
	Name          Field[string]
	Description   Field[string]
	Price         Field[decimal.Decimal]
	StockQuantity Field[int]
	CategoryIDs   Field[[]int64]
}
type AddressCreate struct {
	City      string
	Street    string
	House     string
	ZipCode   string
	IsDefault bool
}
type AddressPatch struct {
	City      Field[string]
	Street    Field[string]
	House     Field[string]
	ZipCode   Field[string]
	IsDefault Field[bool]
}
type ReviewCreate struct {
	Rating  int8
	Comment *string
}
type ReviewPatch struct {
	Rating  Field[int8]
	Comment Field[string]
}
type CheckoutCommand struct {
	CartID    int64
	AddressID int64
	Key       string
}
type UserFilter struct {
	Page
	Search string
	Role   *m.UserRole
}
type CategoryFilter struct {
	Page
	Search   string
	ParentID *int64
	Root     bool
}
type ProductFilter struct {
	CategoryIDs []int64
	Page
	Search         string
	CategoryID     *int64
	SellerID       *int64
	MinPrice       *decimal.Decimal
	MaxPrice       *decimal.Decimal
	SortingOrder   string
	IncludeDeleted bool
}
type ReviewFilter struct {
	Page
	ProductID *int64
	UserID    *int64
}
type OrderFilter struct {
	Page
	Status   *m.OrderStatus
	BuyerID  *int64
	SellerID *int64
}
type DateRange struct {
	From time.Time
	To   time.Time
}
type HistoryFilter struct {
	Page
	From *time.Time
	To   *time.Time
}
type ReportFilter struct {
	Page
	DateRange
	Period m.ReportPeriod
}
type SellerStatistics struct {
	TotalOrders    int64
	TotalRevenue   decimal.Decimal
	AvgOrderValue  decimal.Decimal
	TopProductName *string
}
type PlatformReport = m.PlatformStats
type DynamicsPoint = m.OrderDynamicsPoint
type CategorySales = m.CategorySalesStats

// InventoryDelta is a service-computed change applied atomically with a transition.
type InventoryDelta struct {
	ProductID int64
	Stock     int
	Reserved  int
}
