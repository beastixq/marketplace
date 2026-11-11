package v2

import (
	dto "github.com/beastixq/marketplace/internal/api/v2"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/shopspring/decimal"
)

func mapPage[A, B any](v d.List[A], convert func(A) B) dto.Page[B] {
	items := make([]B, 0, len(v.Items))
	for _, i := range v.Items {
		items = append(items, convert(i))
	}
	return dto.Page[B]{Items: items, Page: v.Page, Limit: v.Limit, HasMore: v.HasMore}
}
func field[T any](v dto.Field[T]) d.Field[T] {
	return d.Field[T]{Set: v.Present, Null: v.Null, Value: v.Value}
}
func intField(v dto.Field[int64]) d.Field[int] {
	return d.Field[int]{Set: v.Present, Null: v.Null, Value: int(v.Value)}
}
func ratingField(v dto.Field[int]) d.Field[int8] {
	return d.Field[int8]{Set: v.Present, Null: v.Null, Value: int8(v.Value)}
}
func priceField(v dto.Field[string]) d.Field[decimal.Decimal] {
	p, _ := decimal.NewFromString(v.Value)
	return d.Field[decimal.Decimal]{Set: v.Present, Null: v.Null, Value: p}
}
func roleField(v dto.Field[string]) d.Field[m.UserRole] {
	return d.Field[m.UserRole]{Set: v.Present, Null: v.Null, Value: m.UserRole(v.Value)}
}
func mapUser(v d.User) dto.User {
	return dto.User{ID: v.ID, Email: v.Email, FullName: v.FullName, Phone: v.Phone, Role: string(v.Role), CreatedAt: v.CreatedAt}
}
func rating(v *float32) *float64 {
	if v == nil {
		return nil
	}
	r := float64(*v)
	return &r
}
func mapSeller(v d.Seller) dto.Seller {
	return dto.Seller{ID: v.ID, CompanyName: v.CompanyName, Description: v.Description, Rating: rating(v.Rating), CreatedAt: v.CreatedAt}
}
func mapCategory(v d.Category) dto.Category {
	return dto.Category{ID: v.ID, Name: v.Name, ParentID: v.ParentID, Description: v.Description}
}
func mapProduct(v d.ProductView) dto.ProductRead {
	p := v.Product
	ids := p.CategoryIDs
	if ids == nil {
		ids = []int64{}
	}
	r := dto.ProductRead{PublicProduct: dto.PublicProduct{ID: p.ID, SellerID: p.SellerID, Name: p.Name, Description: p.Description, Price: p.Price.StringFixed(2), Currency: "RUB", CategoryIDs: ids, Rating: rating(p.Rating), AvailableQuantity: int64(p.AvailableQuantity()), CreatedAt: p.CreatedAt}}
	if v.Managed {
		stock, reserved := int64(p.StockQuantity), int64(p.ReservedQuantity)
		r.StockQuantity = &stock
		r.ReservedQuantity = &reserved
	}
	return r
}
func mapHistory(v d.PriceHistory) dto.PriceHistoryEntry {
	return dto.PriceHistoryEntry{ID: v.ID, OldPrice: v.OldPrice.StringFixed(2), NewPrice: v.NewPrice.StringFixed(2), ChangedAt: v.ChangedAt}
}
func mapAddress(v d.Address) dto.Address {
	return dto.Address{ID: v.ID, City: v.City, Street: v.Street, House: v.House, ZipCode: v.ZipCode, IsDefault: v.IsDefault}
}
func mapReview(v d.Review) dto.Review {
	return dto.Review{ID: v.ID, ProductID: v.ProductID, AuthorID: v.UserID, AuthorName: v.AuthorName, Rating: int(v.Rating), Comment: v.Comment, CreatedAt: v.CreatedAt}
}
func mapCartItem(v d.CartItem) dto.CartItem {
	return dto.CartItem{ProductID: v.ProductID, SellerID: v.SellerID, Name: v.Name, Quantity: int64(v.Quantity), UnitPrice: v.UnitPrice.StringFixed(2), LineAmount: v.LineAmount.StringFixed(2), DeletedAt: v.DeletedAt}
}
func mapCart(v d.Cart) dto.Cart {
	items := make([]dto.CartItem, 0, len(v.Items))
	for _, i := range v.Items {
		items = append(items, mapCartItem(i))
	}
	return dto.Cart{ID: v.ID, Status: "draft", Items: items, Currency: "RUB", TotalAmount: v.TotalAmount.StringFixed(2)}
}
func mapOrder(v d.Order) dto.OrderRead {
	items := make([]dto.OrderItem, 0, len(v.Items))
	for _, i := range v.Items {
		items = append(items, dto.OrderItem{ProductID: i.ProductID, Name: i.Name, Quantity: int64(i.Quantity), PriceAtPurchase: i.PriceAtPurchase.StringFixed(2), LineAmount: i.LineAmount.StringFixed(2)})
	}
	var addr *dto.OrderAddressSnapshot
	if v.Address != nil {
		a := v.Address
		addr = &dto.OrderAddressSnapshot{ID: a.ID, City: a.City, Street: a.Street, House: a.House, ZipCode: a.ZipCode, IsDefault: a.IsDefault}
	}
	return dto.OrderRead{ID: v.ID, BuyerID: v.BuyerID, SellerID: v.SellerID, Address: addr, Status: string(v.Status), Items: items, TotalAmount: v.TotalAmount.StringFixed(2), Currency: "RUB", CreatedAt: v.CreatedAt, CheckedOutAt: v.CheckedOutAt, PaymentExpiresAt: v.PaymentExpiresAt}
}
func mapCheckout(v d.CheckoutResult) dto.CheckoutResult {
	out := dto.CheckoutResult{Orders: make([]dto.Order, 0, len(v.Orders))}
	for _, i := range v.Orders {
		r := mapOrder(i)
		out.Orders = append(out.Orders, dto.Order{ID: r.ID, BuyerID: r.BuyerID, SellerID: *r.SellerID, Address: *r.Address, Status: r.Status, Items: r.Items, TotalAmount: r.TotalAmount, Currency: r.Currency, CreatedAt: r.CreatedAt, CheckedOutAt: *r.CheckedOutAt, PaymentExpiresAt: r.PaymentExpiresAt})
	}
	return out
}
func mapStats(v d.SellerStatistics) dto.SellerStatistics {
	return dto.SellerStatistics{TotalOrders: v.TotalOrders, TotalRevenue: v.TotalRevenue.StringFixed(2), AvgOrderValue: v.AvgOrderValue.StringFixed(2), TopProductName: v.TopProductName}
}
func mapPlatform(v d.PlatformReport) dto.PlatformReport {
	out := dto.PlatformReport{TotalUsers: v.TotalUsers, TotalSellers: v.TotalSellers, TotalProducts: v.TotalProducts, TotalOrders: v.TotalOrders, TotalRevenue: v.TotalRevenue.StringFixed(2), TotalReviews: v.TotalReviews, UsersByRole: []dto.RoleCount{}, OrdersByStatus: []dto.StatusCount{}, TopProducts: []dto.TopProduct{}}
	for _, i := range v.UsersByRole {
		out.UsersByRole = append(out.UsersByRole, dto.RoleCount{Role: string(i.Role), Count: i.Count})
	}
	for _, i := range v.OrdersByStatus {
		out.OrdersByStatus = append(out.OrdersByStatus, dto.StatusCount{Status: string(i.Status), Count: i.Count})
	}
	for _, i := range v.TopProducts {
		out.TopProducts = append(out.TopProducts, dto.TopProduct{ProductID: i.ID, Name: i.Name, Revenue: i.Revenue.StringFixed(2), UnitsSold: i.UnitsSold})
	}
	return out
}
func mapDynamics(v d.DynamicsPoint) dto.OrderDynamicsPoint {
	return dto.OrderDynamicsPoint{PeriodStart: v.PeriodStart, OrdersCount: v.OrdersCount, Revenue: v.Revenue.StringFixed(2)}
}
func mapSales(v d.CategorySales) dto.CategorySales {
	return dto.CategorySales{CategoryID: v.CategoryID, CategoryName: v.CategoryName, OrdersCount: v.OrdersCount, UnitsSold: v.UnitsSold, Revenue: v.Revenue.StringFixed(2)}
}
