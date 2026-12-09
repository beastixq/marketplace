package generators

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type item struct{ product, quantity int }
type order struct {
	buyer  int
	status string
	items  []item
	legacy bool
}
type dataset struct {
	counts                                               Counts
	admins, analysts, buyers, sellers, historyPerProduct int
	orders                                               []order
}

func newDataset(profile string) *dataset {
	s := &dataset{admins: 1, analysts: 1, buyers: 2, sellers: 2, historyPerProduct: 2}
	s.counts = Counts{Users: 6, Sellers: 2, Categories: 3, Products: 6, Addresses: 4, Reviews: 2, PriceHistory: 12}
	s.orders = []order{
		{buyer: 0, status: "draft", items: []item{{0, 1}, {1, 2}}},
		{buyer: 1, status: "draft", items: []item{{2, 1}}},
		{buyer: 0, status: "pending", items: []item{{0, 2}}},
		{buyer: 0, status: "paid", items: []item{{1, 1}}},
		{buyer: 1, status: "shipped", items: []item{{2, 1}}},
		{buyer: 0, status: "delivered", items: []item{{0, 1}, {2, 1}}},
		{buyer: 1, status: "delivered", items: []item{{1, 2}}},
		{buyer: 1, status: "cancelled", items: []item{{3, 1}}},
		{buyer: 1, status: "delivered", items: []item{{4, 1}}, legacy: true},
		{buyer: 0, status: "delivered", items: []item{{3, 1}}},
	}
	if profile == "bulk" || profile == "large-catalog" {
		s.admins, s.analysts, s.buyers, s.sellers, s.historyPerProduct = 100, 100, 1000, 1000, 5
		s.counts = Counts{Users: 2200, Sellers: 1000, Categories: 1000, Products: 2000, Addresses: 2000, Reviews: 2800, PriceHistory: 10000}
		s.orders = make([]order, 0, 15000)
		for i := 0; i < s.buyers; i++ {
			s.orders = append(s.orders, order{buyer: i, status: "draft", items: []item{{i * 2, 1}, {((i + 1) % s.sellers) * 2, 2}}})
		}
		states := []string{"pending", "paid", "shipped", "delivered", "cancelled"}
		if profile == "large-catalog" {
			s.counts.Products = 10000
			s.counts.PriceHistory = s.counts.Products * s.historyPerProduct
			// Historical pending orders would expire during the benchmark and
			// introduce background writes unrelated to the measured workload.
			states[0] = "cancelled"
		}
		for i := 0; i < 14000; i++ {
			seller := (i/s.buyers + i%s.buyers) % s.sellers
			s.orders = append(s.orders, order{buyer: i % s.buyers, status: states[i%len(states)], items: []item{{seller * 2, 1 + i%3}, {seller*2 + 1, 1 + (i+1)%3}}})
		}
	}
	s.counts.Orders = len(s.orders)
	for _, o := range s.orders {
		s.counts.Items += len(o.items)
	}
	return s
}

func (s *dataset) insert(ctx context.Context, tx pgx.Tx, hash string, ttl time.Duration) error {
	// Anchor all historical rows to this run, keeping prices consistent throughout
	// the more recent order interval. Runtime defaults use transaction start time.
	now := time.Now().UTC()
	created := now.AddDate(0, 0, -120)
	var rows [][]any
	for _, role := range []struct {
		name, prefix string
		count        int
	}{{"admin", "a", s.admins}, {"analyst", "n", s.analysts}, {"buyer", "b", s.buyers}, {"seller", "s", s.sellers}} {
		for i := 1; i <= role.count; i++ {
			name := fmt.Sprintf("%s%d", role.prefix, i)
			rows = append(rows, []any{name + "@example.test", hash, name, nil, role.name, created})
		}
	}
	users, err := insertRows(ctx, tx, "users", []string{"email", "password_hash", "full_name", "phone", "role", "created_at"}, rows, true)
	if err != nil {
		return err
	}
	buyerIDs := users[s.admins+s.analysts : s.admins+s.analysts+s.buyers]
	sellerUsers := users[s.admins+s.analysts+s.buyers:]
	rows = nil
	for i, uid := range sellerUsers {
		rows = append(rows, []any{uid, fmt.Sprintf("s%d", i+1), "", created})
	}
	sellerIDs, err := insertRows(ctx, tx, "sellers", []string{"user_id", "company_name", "description", "created_at"}, rows, true)
	if err != nil {
		return err
	}
	// One root and its direct children provide stable tree/filter examples.
	roots, err := insertRows(ctx, tx, "categories", []string{"name", "description"}, [][]any{{"c1", ""}}, true)
	if err != nil {
		return err
	}
	rows = nil
	for i := 1; i < s.counts.Categories; i++ {
		rows = append(rows, []any{fmt.Sprintf("c%d", i+1), "", roots[0]})
	}
	children, err := insertRows(ctx, tx, "categories", []string{"name", "description", "parent_id"}, rows, true)
	if err != nil {
		return err
	}
	categoryIDs := append(roots, children...)
	reserve := make([]int, s.counts.Products)
	for _, o := range s.orders {
		if o.status == "pending" || o.status == "paid" {
			for _, it := range o.items {
				reserve[it.product] += it.quantity
			}
		}
	}
	prices := make([]decimal.Decimal, s.counts.Products)
	rows = nil
	for i := 0; i < s.counts.Products; i++ {
		prices[i] = decimal.New(int64(10001+i*137), -2)
		rows = append(rows, []any{sellerIDs[s.productSeller(i)], fmt.Sprintf("p%d", i+1), "", prices[i].StringFixed(2), reserve[i] + 100, reserve[i], created})
	}
	productIDs, err := insertRows(ctx, tx, "products", []string{"seller_id", "name", "description", "price", "stock_quantity", "reserved_quantity", "created_at"}, rows, true)
	if err != nil {
		return err
	}
	rows = nil
	for i, pid := range productIDs {
		rows = append(rows, []any{pid, categoryIDs[i%len(categoryIDs)]})
	}
	if _, err = insertRows(ctx, tx, "product_categories", []string{"product_id", "category_id"}, rows, false); err != nil {
		return err
	}
	rows = nil
	for _, uid := range buyerIDs {
		for j := 0; j < 2; j++ {
			rows = append(rows, []any{uid, fmt.Sprintf("c%d", j+1), fmt.Sprintf("s%d", j+1), fmt.Sprintf("%d", j+1), "1", j == 0, created})
		}
	}
	addressIDs, err := insertRows(ctx, tx, "addresses", []string{"user_id", "city", "street", "house", "zip_code", "is_default", "created_at"}, rows, true)
	if err != nil {
		return err
	}
	rows = nil
	for i, pid := range productIDs {
		for j := 0; j < s.historyPerProduct; j++ {
			old := prices[i].Sub(decimal.New(int64(s.historyPerProduct-j), -2))
			next := old.Add(decimal.New(1, -2))
			rows = append(rows, []any{pid, old.StringFixed(2), next.StringFixed(2), created.AddDate(0, 0, j+1), fmt.Sprintf("s%d", s.productSeller(i)+1)})
		}
	}
	if _, err = insertRows(ctx, tx, "product_price_history", []string{"product_id", "old_price", "new_price", "changed_at", "changed_by"}, rows, false); err != nil {
		return err
	}
	rows = nil
	for i, o := range s.orders {
		orderCreated := now.AddDate(0, 0, -90+i%60)
		updated := orderCreated.Add(3 * time.Hour)
		total := decimal.Zero
		for _, it := range o.items {
			total = total.Add(prices[it.product].Mul(decimal.NewFromInt(int64(it.quantity))))
		}
		var sellerID, addressID, checked, deadline, snapshotID, city, street, house, zip, isDefault any
		policy := "legacy"
		if o.status == "draft" {
			total = decimal.Zero
		} else {
			sellerID = sellerIDs[s.productSeller(o.items[0].product)]
			addressID = addressIDs[o.buyer*2]
			if !o.legacy {
				snapshotID, city, street, house, zip, isDefault = addressID, "c1", "s1", "1", "1", true
				// Pending rows become v2 in one final UPDATE, after slow bulk generation.
				// No intermediate legacy policy is visible outside this transaction.
				if o.status != "pending" {
					policy = "v2"
					checked = orderCreated.Add(time.Hour)
					deadline = orderCreated.Add(time.Hour).Add(ttl)
				}
			}
		}
		rows = append(rows, []any{buyerIDs[o.buyer], sellerID, addressID, o.status, total.StringFixed(2), orderCreated, updated, policy, checked, deadline, snapshotID, city, street, house, zip, isDefault})
	}
	orderIDs, err := insertRows(ctx, tx, "orders", []string{"user_id", "seller_id", "address_id", "status", "total_amount", "created_at", "updated_at", "payment_policy", "checked_out_at", "payment_expires_at", "snapshot_address_id", "snapshot_city", "snapshot_street", "snapshot_house", "snapshot_zip_code", "snapshot_is_default"}, rows, true)
	if err != nil {
		return err
	}
	rows = nil
	for i, o := range s.orders {
		for _, it := range o.items {
			rows = append(rows, []any{orderIDs[i], productIDs[it.product], it.quantity, prices[it.product].StringFixed(2)})
		}
	}
	if _, err = insertRows(ctx, tx, "order_items", []string{"order_id", "product_id", "quantity", "price_at_purchase"}, rows, false); err != nil {
		return err
	}
	rows = nil
	seen := make(map[[2]int]bool)
	for i, o := range s.orders {
		if o.status != "delivered" || len(rows) >= s.counts.Reviews {
			continue
		}
		it := o.items[0]
		pair := [2]int{o.buyer, it.product}
		if seen[pair] {
			continue
		}
		seen[pair] = true
		rows = append(rows, []any{buyerIDs[o.buyer], productIDs[it.product], 1 + len(rows)%5, "", now.AddDate(0, 0, -90+i%60).Add(4 * time.Hour)})
	}
	if len(rows) != s.counts.Reviews {
		return fmt.Errorf("expected %d delivered review pairs, got %d", s.counts.Reviews, len(rows))
	}
	if _, err = insertRows(ctx, tx, "reviews", []string{"user_id", "product_id", "rating", "comment", "created_at"}, rows, false); err != nil {
		return err
	}
	// statement_timestamp, unlike now(), advances beyond transaction start. One final
	// statement grants pending orders the configured TTL immediately before commit.
	// The old policy is legacy, so the immutable v2 snapshot trigger permits this.
	return exec(ctx, tx, psql.Update("orders").Set("payment_policy", "v2").Set("checked_out_at", sq.Expr("statement_timestamp()")).Set("payment_expires_at", sq.Expr("statement_timestamp() + ? * interval '1 microsecond'", ttl.Microseconds())).Set("updated_at", sq.Expr("statement_timestamp()")).Where(sq.Eq{"status": "pending"}))
}

func (s *dataset) productSeller(product int) int {
	if s.sellers == 2 {
		return product % 2
	}
	return (product / 2) % s.sellers
}
