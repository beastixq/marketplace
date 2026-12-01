//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	repo "github.com/beastixq/marketplace/internal/repository"
	"github.com/shopspring/decimal"
)

func newV2RepoFixture(t *testing.T) (context.Context, *repo.V2Repository) {
	t.Helper()
	requireIntegrationDatabase(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)
	return ctx, repo.NewV2Repository(testPool, 30*time.Minute)
}

func requireRepoOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Fixtures use SQL so a setup write cannot hide a mapping bug in the adapter
// method under test. Cleanup removes only the rows created by each test.
func v2FixtureUser(t *testing.T, role m.UserRole) d.User {
	t.Helper()
	ctx := context.Background()
	u := d.User{Role: role}
	err := testPool.QueryRow(ctx, `
		WITH fixture AS (SELECT nextval(pg_get_serial_sequence('users', 'id')) AS id)
		INSERT INTO users (id, email, password_hash, full_name, role)
		SELECT id, 'u' || id || '@example.test', '', 'u' || id, $1 FROM fixture
		RETURNING id, email, full_name
	`, role).Scan(&u.ID, &u.Email, &u.FullName)
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM users WHERE id=$1", u.ID) })
	return u
}

func v2FixtureSeller(t *testing.T) d.Seller {
	t.Helper()
	u := v2FixtureUser(t, m.RoleSeller)
	s := d.Seller{UserID: u.ID, CompanyName: "s1"}
	err := testPool.QueryRow(context.Background(),
		"INSERT INTO sellers (user_id, company_name) VALUES ($1,$2) RETURNING id",
		s.UserID, s.CompanyName).Scan(&s.ID)
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM sellers WHERE id=$1", s.ID) })
	return s
}

func v2FixtureCategory(t *testing.T, parentID *int64) d.Category {
	t.Helper()
	c := d.Category{ParentID: parentID}
	err := testPool.QueryRow(context.Background(), `
		WITH fixture AS (SELECT nextval(pg_get_serial_sequence('categories', 'id')) AS id)
		INSERT INTO categories (id, name, parent_id)
		SELECT id, 'c' || id, $1 FROM fixture RETURNING id,name
	`, parentID).Scan(&c.ID, &c.Name)
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM categories WHERE id=$1", c.ID) })
	return c
}

func v2FixtureProduct(t *testing.T, sellerID int64, name string, price int64) d.Product {
	t.Helper()
	p := d.Product{Product: m.Product{
		SellerID: sellerID, Name: name, Price: decimal.NewFromInt(price), StockQuantity: 10,
	}}
	err := testPool.QueryRow(context.Background(),
		"INSERT INTO products (seller_id, name, price, stock_quantity) VALUES ($1,$2,$3,$4) RETURNING id,revision",
		p.SellerID, p.Name, p.Price, p.StockQuantity).Scan(&p.ID, &p.Revision)
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM products WHERE id=$1", p.ID) })
	return p
}

func v2FixtureOrder(t *testing.T, buyerID, sellerID int64, status m.OrderStatus, at time.Time, total int64) int64 {
	t.Helper()
	var id int64
	err := testPool.QueryRow(context.Background(),
		"INSERT INTO orders (user_id, seller_id, status, created_at, total_amount) VALUES ($1,$2,$3,$4,$5) RETURNING id",
		buyerID, sellerID, status, at, total).Scan(&id)
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM orders WHERE id=$1", id) })
	return id
}

func v2FixtureOrderItem(t *testing.T, orderID, productID int64, quantity int, price int64) {
	t.Helper()
	_, err := testPool.Exec(context.Background(),
		"INSERT INTO order_items (order_id, product_id, quantity, price_at_purchase) VALUES ($1,$2,$3,$4)",
		orderID, productID, quantity, price)
	requireRepoOK(t, err)
}
