//go:build integration

package v2_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	mock "github.com/beastixq/marketplace/internal/mocks/service"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"
)

func registerIntegrationUser(t *testing.T, f *fixture, c d.UserRegistration) d.User {
	t.Helper()
	u, err := f.s.RegisterUser(f.ctx, c)
	require.NoError(t, err)
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM checkout_receipts WHERE buyer_id=$1",
			"DELETE FROM orders WHERE user_id=$1",
			"DELETE FROM users WHERE id=$1",
		} {
			if _, err := f.pool.Exec(f.ctx, query, u.ID); err != nil {
				t.Errorf("fixture user cleanup: %v", err)
			}
		}
	})
	return u
}

func extraUser(t *testing.T, f *fixture, role m.UserRole, name string) svc.Actor {
	t.Helper()
	u := registerIntegrationUser(t, f, d.UserRegistration{
		FullName: name, Email: uuid.NewString() + "@example.test", Password: "password1", Role: role,
	})
	return actor(u.ID, role)
}

func TestV2AccountAuthPersistence_Integration(t *testing.T) {
	f := fresh(t)
	c := d.UserRegistration{
		Role: m.RoleBuyer, FullName: "u2", Email: uuid.NewString() + "@example.test", Password: "password1",
	}
	u := registerIntegrationUser(t, f, c)
	require.Empty(t, u.PasswordHash)
	persisted, err := f.repository.GetUser(f.ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, c.FullName, persisted.FullName)
	require.Equal(t, c.Email, persisted.Email)
	require.Equal(t, c.Role, persisted.Role)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(persisted.PasswordHash), []byte(c.Password)))

	// PostgreSQL is real here; the separate Redis suite covers revocation storage.
	revocations := mock.NewMockRevocations(gomock.NewController(t))
	revocations.EXPECT().Contains(f.ctx, gomock.Any()).Return(false, nil).Times(2)
	s := svc.New(f.repository, revocations, nil, f.cfg)
	issued, err := s.IssueToken(f.ctx, c.Email, c.Password)
	require.NoError(t, err)
	buyer, _, err := s.Authenticate(f.ctx, issued.AccessToken)
	require.NoError(t, err)
	require.Equal(t, actor(u.ID, m.RoleBuyer), buyer)

	_, err = s.RegisterUser(f.ctx, c)
	require.ErrorIs(t, err, svc.ErrConflict)
	_, err = s.IssueToken(f.ctx, c.Email, "wrong-password")
	require.ErrorIs(t, err, svc.ErrUnauthorized)

	require.NoError(t, s.DeleteUser(f.ctx, buyer, u.ID))
	_, err = s.IssueToken(f.ctx, c.Email, c.Password)
	require.ErrorIs(t, err, svc.ErrUnauthorized)
	_, _, err = s.Authenticate(f.ctx, issued.AccessToken)
	require.ErrorIs(t, err, svc.ErrUnauthorized)
	var deleted bool
	require.NoError(t, f.pool.QueryRow(f.ctx, "SELECT deleted_at IS NOT NULL FROM users WHERE id=$1", u.ID).Scan(&deleted))
	require.True(t, deleted)
}

func TestV2ResourceOwnershipPersistence_Integration(t *testing.T) {
	f := fresh(t)
	t.Run("address ownership and role", func(t *testing.T) {
		other := extraUser(t, f, m.RoleBuyer, "u2")
		mine, err := f.s.ListCurrentAddresses(f.ctx, f.buyer, d.Page{})
		require.NoError(t, err)
		require.Equal(t, []d.Address{f.address}, mine.Items)
		theirs, err := f.s.ListCurrentAddresses(f.ctx, other, d.Page{})
		require.NoError(t, err)
		require.Empty(t, theirs.Items)
		_, err = f.s.PatchCurrentAddress(f.ctx, other, f.address.ID, d.AddressPatch{City: field("c2")})
		require.ErrorIs(t, err, svc.ErrForbidden)
		_, err = f.s.CreateCurrentAddress(f.ctx, f.seller, d.AddressCreate{City: "c2", Street: "s1", House: "1", ZipCode: "1"})
		require.ErrorIs(t, err, svc.ErrForbidden)
	})
	t.Run("seller ownership and role", func(t *testing.T) {
		other := extraUser(t, f, m.RoleSeller, "s2")
		profile, err := f.s.GetCurrentSeller(f.ctx, f.seller)
		require.NoError(t, err)
		require.Equal(t, f.seller.UserID, profile.UserID)
		require.Equal(t, f.product.Product.SellerID, profile.ID)
		_, err = f.s.PatchSeller(f.ctx, other, profile.ID, d.SellerPatch{CompanyName: field("s2")})
		require.ErrorIs(t, err, svc.ErrForbidden)
		_, err = f.s.CreateSellerProfile(f.ctx, f.buyer, d.SellerCreate{CompanyName: "s2"})
		require.ErrorIs(t, err, svc.ErrForbidden)
	})
	t.Run("category persisted and buyer blocked", func(t *testing.T) {
		c, err := f.s.GetCategory(f.ctx, f.category.ID)
		require.NoError(t, err)
		require.Equal(t, f.category, c)
		_, err = f.s.CreateCategory(f.ctx, f.buyer, d.CategoryCreate{Name: "c2"})
		require.ErrorIs(t, err, svc.ErrForbidden)
	})
}

// A category may disappear after application validation and before the product
// save. The real repository must roll back price, history and category writes.
type disappearingCategory struct {
	svc.Repository
	id int64
}

func (r disappearingCategory) GetCategory(ctx context.Context, id int64) (d.Category, error) {
	if id == r.id {
		return d.Category{ID: id}, nil
	}
	return r.Repository.GetCategory(ctx, id)
}

func TestV2ProductUpdateHistoryAndRollback_Integration(t *testing.T) {
	f := fresh(t)
	admin := actor(f.buyer.UserID, m.RoleAdmin)
	c, err := f.s.CreateCategory(f.ctx, admin, d.CategoryCreate{Name: fmt.Sprintf("c%d", f.seller.UserID)})
	require.NoError(t, err)
	t.Cleanup(func() {
		if _, err := f.pool.Exec(f.ctx, "DELETE FROM product_categories WHERE product_id=$1 AND category_id=$2", f.product.Product.ID, c.ID); err != nil {
			t.Errorf("product category cleanup: %v", err)
		}
		if err := f.s.DeleteCategory(f.ctx, admin, c.ID); err != nil {
			t.Errorf("category cleanup: %v", err)
		}
	})

	id := f.product.Product.ID
	price := decimal.RequireFromString("4.25")
	updated, err := f.s.PatchProduct(f.ctx, f.seller, id, d.ProductPrecondition{Tags: []string{f.product.ETag}}, d.ProductPatch{Price: field(price), CategoryIDs: field([]int64{c.ID})})
	require.NoError(t, err)
	require.True(t, price.Equal(updated.Product.Price))
	require.Equal(t, []int64{c.ID}, updated.Product.CategoryIDs)
	history, err := f.s.ListProductPriceHistory(f.ctx, id, d.HistoryFilter{})
	require.NoError(t, err)
	require.Len(t, history.Items, 1)
	require.True(t, f.product.Product.Price.Equal(history.Items[0].OldPrice))
	require.True(t, price.Equal(history.Items[0].NewPrice))

	var missing int64
	require.NoError(t, f.pool.QueryRow(f.ctx, "SELECT coalesce(max(id),0)+1 FROM categories").Scan(&missing))
	s := f.service(disappearingCategory{Repository: f.repository, id: missing}, nil)
	_, err = s.PatchProduct(f.ctx, f.seller, id, d.ProductPrecondition{Tags: []string{updated.ETag}}, d.ProductPatch{
		Price: field(decimal.NewFromInt(5)), CategoryIDs: field([]int64{missing}),
	})
	require.Error(t, err, "missing category must fail at persistence")
	got, err := f.s.GetProduct(f.ctx, f.seller, id)
	require.NoError(t, err)
	require.Equal(t, updated, got, "failed write changed the revision, price or category links")
	after, err := f.s.ListProductPriceHistory(f.ctx, id, d.HistoryFilter{})
	require.NoError(t, err)
	require.Equal(t, history, after, "failed write inserted a price history entry")

	_, err = f.s.CheckoutCart(f.ctx, f.buyer, f.command(t, 1))
	require.NoError(t, err)
	reserved, err := f.s.GetProduct(f.ctx, f.seller, id)
	require.NoError(t, err)
	_, err = f.s.PatchProduct(f.ctx, f.seller, id, d.ProductPrecondition{Tags: []string{reserved.ETag}}, d.ProductPatch{StockQuantity: field(0)})
	require.ErrorIs(t, err, svc.ErrStockBelowReserved)
	stock, err := f.repository.GetProduct(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, 10, stock.StockQuantity)
	require.Equal(t, 1, stock.ReservedQuantity)
}

func TestV2ReportAggregates_Integration(t *testing.T) {
	base := fresh(t)
	analyst := actor(base.buyer.UserID, m.RoleAnalyst)
	admin := actor(base.buyer.UserID, m.RoleAdmin)
	before, err := base.s.GetPlatformReport(base.ctx, analyst)
	require.NoError(t, err)
	f := fresh(t)
	result, err := f.s.CheckoutCart(f.ctx, f.buyer, f.command(t, 1))
	require.NoError(t, err)
	require.Len(t, result.Orders, 1)
	order := result.Orders[0]
	require.NoError(t, f.s.ProcessMockBankCallback(f.ctx, token(order, order.TotalAmount)))
	after, err := f.s.GetPlatformReport(f.ctx, analyst)
	require.NoError(t, err)
	require.Equal(t, int64(2), after.TotalUsers-before.TotalUsers)
	require.Equal(t, int64(1), after.TotalSellers-before.TotalSellers)
	require.Equal(t, int64(1), after.TotalProducts-before.TotalProducts)
	require.Equal(t, int64(1), after.TotalOrders-before.TotalOrders)
	require.True(t, order.TotalAmount.Equal(after.TotalRevenue.Sub(before.TotalRevenue)))

	orders, err := f.s.ListOrders(f.ctx, admin, d.OrderFilter{Status: value(m.OrderStatus(m.StatusPaid))})
	require.NoError(t, err)
	require.Contains(t, orders.Items, must(f.s.GetOrder(f.ctx, f.buyer, order.ID)))
	for _, o := range orders.Items {
		require.Equal(t, m.OrderStatus(m.StatusPaid), o.Status)
	}
	_, err = f.s.ListOrders(f.ctx, analyst, d.OrderFilter{})
	require.ErrorIs(t, err, svc.ErrForbidden)
	_, err = f.s.GetPlatformReport(f.ctx, f.buyer)
	require.ErrorIs(t, err, svc.ErrForbidden)

	from := order.CreatedAt.UTC().Truncate(24 * time.Hour)
	dates := d.DateRange{From: from, To: from.AddDate(0, 0, 1)}
	sales, err := f.s.GetCategorySalesReport(f.ctx, analyst, d.ReportFilter{DateRange: dates})
	require.NoError(t, err)
	ownCategory := slices.IndexFunc(sales.Items, func(s d.CategorySales) bool { return s.CategoryID == f.category.ID })
	require.GreaterOrEqual(t, ownCategory, 0)
	require.Equal(t, int64(1), sales.Items[ownCategory].OrdersCount)
	require.Equal(t, int64(1), sales.Items[ownCategory].UnitsSold)
	require.True(t, order.TotalAmount.Equal(sales.Items[ownCategory].Revenue))
	sum, err := f.s.GetSellerStatistics(f.ctx, f.seller, f.product.Product.SellerID, dates)
	require.NoError(t, err)
	require.Equal(t, int64(1), sum.TotalOrders)
	require.True(t, order.TotalAmount.Equal(sum.TotalRevenue))
	require.True(t, order.TotalAmount.Equal(sum.AvgOrderValue))
	require.Equal(t, value("p1"), sum.TopProductName)
	_, err = f.s.GetOrderDynamicsReport(f.ctx, analyst, d.ReportFilter{DateRange: d.DateRange{From: dates.To, To: dates.From}})
	require.ErrorIs(t, err, svc.ErrValidation)
}
