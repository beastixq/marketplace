//go:build integration

package generators_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/beastixq/marketplace/cmd/seed/generators"
	m "github.com/beastixq/marketplace/internal/model"
	repository "github.com/beastixq/marketplace/internal/repository"
	service "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"golang.org/x/crypto/bcrypt"
)

func TestSeed_IndependentProfiles_Integration(t *testing.T) {
	for _, tc := range []struct {
		name, env string
		counts    map[string]int64
	}{
		{"demo", "V2_SEED_DEMO_DATABASE_URL", map[string]int64{"users": 8, "sellers": 2, "categories": 3, "products": 6, "addresses": 4, "orders": 10, "order_items": 12, "reviews": 2, "product_price_history": 12, "checkout_receipts": 0}},
		{"bulk", "V2_SEED_BULK_DATABASE_URL", map[string]int64{"users": 2202, "sellers": 1000, "categories": 1000, "products": 2000, "addresses": 2000, "orders": 15000, "order_items": 30000, "reviews": 2800, "product_price_history": 10000, "checkout_receipts": 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dsn := os.Getenv(tc.env)
			if dsn == "" {
				t.Fatalf("%s must name the separate seeded QA database", tc.env)
			}
			ctx := context.Background()
			pool, e := pgxpool.New(ctx, dsn)
			if e != nil {
				t.Fatal(e)
			}
			defer pool.Close()
			for table, want := range tc.counts {
				var got int64
				if e := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&got); e != nil {
					t.Fatal(e)
				}
				if got != want {
					t.Errorf("%s=%d, want%d", table, got, want)
				}
			}
			checks := []struct{ name, query string }{
				{"totals", `SELECT count(*) FROM orders o WHERE status<>'draft' AND total_amount <> COALESCE((SELECT sum(i.quantity*i.price_at_purchase) FROM order_items i WHERE i.order_id=o.id),0)`},
				{"seller ownership", `SELECT count(*) FROM orders o JOIN order_items i ON i.order_id=o.id JOIN products p ON p.id=i.product_id WHERE o.status<>'draft' AND o.seller_id IS DISTINCT FROM p.seller_id`},
				{"address ownership", `SELECT count(*) FROM orders o JOIN addresses a ON a.id=o.address_id WHERE a.user_id<>o.user_id`},
				{"one draft", `SELECT count(*) FROM (SELECT user_id FROM orders WHERE status='draft' GROUP BY user_id HAVING count(*)>1) q`},
				{"snapshot", `SELECT count(*) FROM orders WHERE payment_policy='v2' AND (checked_out_at IS NULL OR payment_expires_at-checked_out_at<>interval '2 minutes' OR snapshot_address_id IS NULL OR snapshot_city='' OR snapshot_street='' OR snapshot_house='' OR snapshot_zip_code='')`},
				{"draft policy", `SELECT count(*) FROM orders WHERE status='draft' AND (payment_policy<>'legacy' OR checked_out_at IS NOT NULL)`},
				{"reserve", `SELECT count(*) FROM products p WHERE reserved_quantity <> COALESCE((SELECT sum(i.quantity) FROM order_items i JOIN orders o ON o.id=i.order_id WHERE i.product_id=p.id AND o.status IN ('pending','paid')),0) OR stock_quantity<reserved_quantity`},
				{"review eligibility", `SELECT count(*) FROM reviews r WHERE NOT EXISTS (SELECT 1 FROM orders o JOIN order_items i ON i.order_id=o.id WHERE o.user_id=r.user_id AND i.product_id=r.product_id AND o.status='delivered')`},
				{"short user names", `SELECT count(*) FROM users WHERE email LIKE '%@example.test' AND full_name !~ '^[bsan][1-9][0-9]*$'`},
				{"short entity names", `SELECT (SELECT count(*) FROM products WHERE name !~ '^p[1-9][0-9]*$')+(SELECT count(*) FROM sellers WHERE company_name !~ '^s[1-9][0-9]*$')+(SELECT count(*) FROM categories WHERE name !~ '^c[1-9][0-9]*$')`},
				{"role ownership", `SELECT (SELECT count(*) FROM sellers s JOIN users u ON u.id=s.user_id WHERE u.role<>'seller')+(SELECT count(*) FROM addresses a JOIN users u ON u.id=a.user_id WHERE u.role<>'buyer')`},
				{"empty descriptions", `SELECT (SELECT count(*) FROM products WHERE description IS DISTINCT FROM '')+(SELECT count(*) FROM sellers WHERE description IS DISTINCT FROM '')+(SELECT count(*) FROM categories WHERE description IS DISTINCT FROM '')+(SELECT count(*) FROM reviews WHERE comment IS DISTINCT FROM '')`},
				{"current history price", `SELECT count(*) FROM products p WHERE p.price IS DISTINCT FROM (SELECT h.new_price FROM product_price_history h WHERE h.product_id=p.id ORDER BY h.changed_at DESC,h.id DESC LIMIT 1)`},
			}
			for _, check := range checks {
				t.Run(check.name, func(t *testing.T) {
					var count int64
					if e := pool.QueryRow(ctx, check.query).Scan(&count); e != nil {
						t.Fatal(e)
					}
					if count != 0 {
						t.Errorf("violations=%d", count)
					}
				})
			}
			var hash string
			if e := pool.QueryRow(ctx, "SELECT password_hash FROM users WHERE email='b1@example.test'").Scan(&hash); e != nil {
				t.Fatal(e)
			}
			if e := bcrypt.CompareHashAndPassword([]byte(hash), []byte("Seed123!")); e != nil {
				t.Fatal("documented buyer credentials do not work")
			}
			if tc.name == "demo" {
				for _, email := range []string{"b2@example.test", "s1@example.test", "s2@example.test", "a1@example.test", "n1@example.test"} {
					if e := pool.QueryRow(ctx, "SELECT password_hash FROM users WHERE email=$1", email).Scan(&hash); e != nil {
						t.Fatal(e)
					}
					if e := bcrypt.CompareHashAndPassword([]byte(hash), []byte("Seed123!")); e != nil {
						t.Errorf("documented credentials fail: %s", email)
					}
				}
			}
			// Draft totals are a read projection over current product prices;
			// the legacy persisted draft total is not the cart contract.
			var buyerID int64
			if e := pool.QueryRow(ctx, "SELECT id FROM users WHERE email='b1@example.test'").Scan(&buyerID); e != nil {
				t.Fatal(e)
			}
			cart, e := service.New(repository.NewV2Repository(pool, 30*time.Minute), nil, nil, service.Config{}).GetCurrentCart(ctx, service.Actor{UserID: buyerID, Role: m.RoleBuyer})
			if e != nil {
				t.Fatal(e)
			}
			var expected string
			if e := pool.QueryRow(ctx, "SELECT sum(i.quantity*p.price)::text FROM orders o JOIN order_items i ON i.order_id=o.id JOIN products p ON p.id=i.product_id WHERE o.user_id=$1 AND o.status='draft'", buyerID).Scan(&expected); e != nil {
				t.Fatal(e)
			}
			if !cart.TotalAmount.Equal(decimal.RequireFromString(expected)) {
				t.Fatalf("draft total=%s want%s", cart.TotalAmount, expected)
			}
			if _, e := generators.Seed(ctx, pool, tc.name, 4, 2*time.Minute); e == nil || !strings.Contains(e.Error(), "not fresh") {
				t.Fatalf("repeat error=%v", e)
			}
			if _, e := generators.Seed(ctx, pool, "invalid", 4, 2*time.Minute); e == nil {
				t.Fatal("unknown profile accepted")
			}
			for table, want := range tc.counts {
				var got int64
				if e := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&got); e != nil {
					t.Fatal(e)
				}
				if got != want {
					t.Errorf("guard changed %s: %d", table, got)
				}
			}
		})
	}
}
