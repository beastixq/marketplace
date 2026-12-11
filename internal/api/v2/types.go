// Package v2 defines the HTTP transport contract shared by server and clients.
// It deliberately has no dependencies on application or persistence packages.
package v2

import (
	"bytes"
	"encoding/json"
	"time"
)

type ID = int64
type Money = string
type Price = string
type UserRole = string
type OrderStatus = string

// Field preserves all three merge-patch states: absent, null and a value.
type Field[T any] struct {
	Present bool
	Null    bool
	Value   T
}

func (f *Field[T]) UnmarshalJSON(b []byte) error {
	f.Present = true
	f.Null = bytes.Equal(bytes.TrimSpace(b), []byte("null"))
	if f.Null {
		var z T
		f.Value = z
		return nil
	}
	return json.Unmarshal(b, &f.Value)
}
func (f Field[T]) MarshalJSON() ([]byte, error) {
	if f.Null || !f.Present {
		return []byte("null"), nil
	}
	return json.Marshal(f.Value)
}
func (f Field[T]) IsZero() bool { return !f.Present }
func Set[T any](v T) Field[T]   { return Field[T]{Present: true, Value: v} }
func Clear[T any]() Field[T]    { return Field[T]{Present: true, Null: true} }

type Page[T any] struct {
	Items   []T  `json:"items"`
	Page    int  `json:"page"`
	Limit   int  `json:"limit"`
	HasMore bool `json:"has_more"`
}
type UserRegistration struct {
	Email    string   `json:"email"`
	Password string   `json:"password"`
	FullName string   `json:"full_name"`
	Phone    *string  `json:"phone,omitempty"`
	Role     UserRole `json:"role"`
}
type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type Token struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresAt   time.Time `json:"expires_at"`
}
type AuthChallenge struct {
	ChallengeID string    `json:"challenge_id"`
	ExpiresAt   time.Time `json:"expires_at"`
}
type ChallengeConfirmation struct {
	ChallengeID string `json:"challenge_id"`
	Code        string `json:"code"`
}
type AccountRecoveryRequest struct {
	Email string `json:"email"`
}
type AccountRecoveryConfirmation struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}
type User struct {
	ID        ID        `json:"id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Phone     *string   `json:"phone"`
	Role      UserRole  `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}
type UserPatch struct {
	Email    Field[string]   `json:"email,omitzero"`
	FullName Field[string]   `json:"full_name,omitzero"`
	Phone    Field[string]   `json:"phone,omitzero"`
	Role     Field[UserRole] `json:"role,omitzero"`
}
type PasswordPatch struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}
type Seller struct {
	ID          ID        `json:"id"`
	CompanyName string    `json:"company_name"`
	Description *string   `json:"description"`
	Rating      *float64  `json:"rating"`
	CreatedAt   time.Time `json:"created_at"`
}
type SellerCreate struct {
	CompanyName string  `json:"company_name"`
	Description *string `json:"description,omitempty"`
}
type SellerPatch struct {
	CompanyName Field[string] `json:"company_name,omitzero"`
	Description Field[string] `json:"description,omitzero"`
}
type Category struct {
	ID          ID      `json:"id"`
	Name        string  `json:"name"`
	ParentID    *ID     `json:"parent_id"`
	Description *string `json:"description"`
}
type CategoryCreate struct {
	Name        string  `json:"name"`
	ParentID    *ID     `json:"parent_id,omitempty"`
	Description *string `json:"description,omitempty"`
}
type CategoryPatch struct {
	Name        Field[string] `json:"name,omitzero"`
	ParentID    Field[ID]     `json:"parent_id,omitzero"`
	Description Field[string] `json:"description,omitzero"`
}
type PublicProduct struct {
	ID                ID        `json:"id"`
	SellerID          ID        `json:"seller_id"`
	Name              string    `json:"name"`
	Description       *string   `json:"description"`
	Price             Price     `json:"price"`
	Currency          string    `json:"currency"`
	CategoryIDs       []ID      `json:"category_ids"`
	Rating            *float64  `json:"rating"`
	AvailableQuantity int64     `json:"available_quantity"`
	CreatedAt         time.Time `json:"created_at"`
}
type ManagedProduct struct {
	PublicProduct
	StockQuantity    int64 `json:"stock_quantity"`
	ReservedQuantity int64 `json:"reserved_quantity"`
}

// ProductRead is the public/managed union. Stock fields are absent in public views.
type ProductRead struct {
	PublicProduct
	StockQuantity    *int64 `json:"stock_quantity,omitempty"`
	ReservedQuantity *int64 `json:"reserved_quantity,omitempty"`
}
type ProductCreate struct {
	Name          string  `json:"name"`
	Description   *string `json:"description,omitempty"`
	Price         Price   `json:"price"`
	StockQuantity int64   `json:"stock_quantity"`
	CategoryIDs   []ID    `json:"category_ids"`
}
type AdminProductCreate struct {
	SellerID ID `json:"seller_id"`
	ProductCreate
}
type ProductPatch struct {
	Name          Field[string] `json:"name,omitzero"`
	Description   Field[string] `json:"description,omitzero"`
	Price         Field[Price]  `json:"price,omitzero"`
	StockQuantity Field[int64]  `json:"stock_quantity,omitzero"`
	CategoryIDs   Field[[]ID]   `json:"category_ids,omitzero"`
}
type PriceHistoryEntry struct {
	ID        ID        `json:"id"`
	OldPrice  Price     `json:"old_price"`
	NewPrice  Price     `json:"new_price"`
	ChangedAt time.Time `json:"changed_at"`
}
type Address struct {
	ID        ID     `json:"id"`
	City      string `json:"city"`
	Street    string `json:"street"`
	House     string `json:"house"`
	ZipCode   string `json:"zip_code"`
	IsDefault bool   `json:"is_default"`
}
type AddressCreate struct {
	City      string `json:"city"`
	Street    string `json:"street"`
	House     string `json:"house"`
	ZipCode   string `json:"zip_code"`
	IsDefault bool   `json:"is_default"`
}
type AddressPatch struct {
	City      Field[string] `json:"city,omitzero"`
	Street    Field[string] `json:"street,omitzero"`
	House     Field[string] `json:"house,omitzero"`
	ZipCode   Field[string] `json:"zip_code,omitzero"`
	IsDefault Field[bool]   `json:"is_default,omitzero"`
}
type CartItemCreate struct {
	ProductID ID    `json:"product_id"`
	Quantity  int64 `json:"quantity"`
}
type QuantityPatch struct {
	Quantity int64 `json:"quantity"`
}
type CartItem struct {
	ProductID  ID         `json:"product_id"`
	SellerID   ID         `json:"seller_id"`
	Name       string     `json:"name"`
	Quantity   int64      `json:"quantity"`
	UnitPrice  Price      `json:"unit_price"`
	LineAmount Money      `json:"line_amount"`
	DeletedAt  *time.Time `json:"deleted_at"`
}
type Cart struct {
	ID          ID         `json:"id"`
	Status      string     `json:"status"`
	Items       []CartItem `json:"items"`
	Currency    string     `json:"currency"`
	TotalAmount Money      `json:"total_amount"`
}
type CheckoutRequest struct {
	CartID    ID `json:"cart_id"`
	AddressID ID `json:"address_id"`
}
type CheckoutResult struct {
	Orders []Order `json:"orders"`
}
type OrderItem struct {
	ProductID       ID     `json:"product_id"`
	Name            string `json:"name"`
	Quantity        int64  `json:"quantity"`
	PriceAtPurchase Price  `json:"price_at_purchase"`
	LineAmount      Money  `json:"line_amount"`
}
type OrderAddressSnapshot struct {
	ID        ID     `json:"id"`
	City      string `json:"city"`
	Street    string `json:"street"`
	House     string `json:"house"`
	ZipCode   string `json:"zip_code"`
	IsDefault bool   `json:"is_default"`
}
type Order struct {
	ID               ID                   `json:"id"`
	BuyerID          ID                   `json:"buyer_id"`
	SellerID         ID                   `json:"seller_id"`
	Address          OrderAddressSnapshot `json:"address"`
	Status           OrderStatus          `json:"status"`
	Items            []OrderItem          `json:"items"`
	TotalAmount      Money                `json:"total_amount"`
	Currency         string               `json:"currency"`
	CreatedAt        time.Time            `json:"created_at"`
	CheckedOutAt     time.Time            `json:"checked_out_at"`
	PaymentExpiresAt time.Time            `json:"payment_expires_at"`
}

// OrderRead includes legacy orders whose checkout time was never persisted.
type OrderRead struct {
	ID               ID                    `json:"id"`
	BuyerID          ID                    `json:"buyer_id"`
	SellerID         *ID                   `json:"seller_id"`
	Address          *OrderAddressSnapshot `json:"address"`
	Status           OrderStatus           `json:"status"`
	Items            []OrderItem           `json:"items"`
	TotalAmount      Money                 `json:"total_amount"`
	Currency         string                `json:"currency"`
	CreatedAt        time.Time             `json:"created_at"`
	CheckedOutAt     *time.Time            `json:"checked_out_at"`
	PaymentExpiresAt time.Time             `json:"payment_expires_at"`
}
type LegacyOrder = OrderRead
type OrderStatusPatch struct {
	Status OrderStatus `json:"status"`
}
type PaymentLink struct {
	OrderID    ID        `json:"order_id"`
	PaymentURL string    `json:"payment_url"`
	ExpiresAt  time.Time `json:"expires_at"`
}
type PaymentCallback struct {
	Token string `json:"token"`
}
type MockBankResult struct {
	OrderID ID    `json:"order_id"`
	Amount  Money `json:"amount"`
	Success bool  `json:"success"`
}
type Review struct {
	ID         ID        `json:"id"`
	ProductID  ID        `json:"product_id"`
	AuthorID   ID        `json:"author_id"`
	AuthorName string    `json:"author_name"`
	Rating     int       `json:"rating"`
	Comment    *string   `json:"comment"`
	CreatedAt  time.Time `json:"created_at"`
}
type ReviewCreate struct {
	Rating  int     `json:"rating"`
	Comment *string `json:"comment,omitempty"`
}
type ReviewPatch struct {
	Rating  Field[int]    `json:"rating,omitzero"`
	Comment Field[string] `json:"comment,omitzero"`
}
type ReviewEligibility struct {
	CanReview bool `json:"can_review"`
}
type SellerStatistics struct {
	TotalOrders    int64   `json:"total_orders"`
	TotalRevenue   Money   `json:"total_revenue"`
	AvgOrderValue  Money   `json:"avg_order_value"`
	TopProductName *string `json:"top_product_name"`
}
type RoleCount struct {
	Role  UserRole `json:"role"`
	Count int64    `json:"count"`
}
type StatusCount struct {
	Status OrderStatus `json:"status"`
	Count  int64       `json:"count"`
}
type TopProduct struct {
	ProductID ID     `json:"product_id"`
	Name      string `json:"name"`
	Revenue   Money  `json:"revenue"`
	UnitsSold int64  `json:"units_sold"`
}
type PlatformReport struct {
	TotalUsers     int64         `json:"total_users"`
	TotalSellers   int64         `json:"total_sellers"`
	TotalProducts  int64         `json:"total_products"`
	TotalOrders    int64         `json:"total_orders"`
	TotalRevenue   Money         `json:"total_revenue"`
	TotalReviews   int64         `json:"total_reviews"`
	UsersByRole    []RoleCount   `json:"users_by_role"`
	OrdersByStatus []StatusCount `json:"orders_by_status"`
	TopProducts    []TopProduct  `json:"top_products"`
}
type OrderDynamicsPoint struct {
	PeriodStart time.Time `json:"period_start"`
	OrdersCount int64     `json:"orders_count"`
	Revenue     Money     `json:"revenue"`
}
type CategorySales struct {
	CategoryID   ID     `json:"category_id"`
	CategoryName string `json:"category_name"`
	OrdersCount  int64  `json:"orders_count"`
	UnitsSold    int64  `json:"units_sold"`
	Revenue      Money  `json:"revenue"`
}
type Violation struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
type Problem struct {
	Type     string      `json:"type"`
	Title    string      `json:"title"`
	Status   int         `json:"status"`
	Detail   string      `json:"detail"`
	Instance string      `json:"instance"`
	Code     string      `json:"code"`
	Errors   []Violation `json:"errors,omitempty"`
}
type CategoryPage = Page[Category]
type ProductPage = Page[ProductRead]
type PriceHistoryPage = Page[PriceHistoryEntry]
type AddressPage = Page[Address]
type UserPage = Page[User]
type OrderPage = Page[OrderRead]
type ReviewPage = Page[Review]
type OrderDynamicsPage = Page[OrderDynamicsPoint]
type CategorySalesPage = Page[CategorySales]
