//go:build integration

package repository_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	repo "github.com/beastixq/marketplace/internal/repository"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
)

func TestV2Repository_ListOrders_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	buyer, otherBuyer := v2FixtureUser(t, m.RoleBuyer), v2FixtureUser(t, m.RoleBuyer)
	seller, otherSeller := v2FixtureSeller(t), v2FixtureSeller(t)
	p := v2FixtureProduct(t, seller.ID, "p1", 10)
	at := time.Date(2040, 2, 3, 10, 0, 0, 0, time.UTC)
	order := v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, at, 16)
	v2FixtureOrderItem(t, order, p.ID, 2, 8)
	newer := v2FixtureOrder(t, buyer.ID, otherSeller.ID, m.StatusPaid, at.Add(time.Hour), 20)
	sold := v2FixtureOrder(t, otherBuyer.ID, seller.ID, m.StatusPaid, at.Add(-time.Hour), 5)
	v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPending, at.Add(2*time.Hour), 6)
	draft := v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusDraft, at.Add(3*time.Hour), 0)

	filter := d.OrderFilter{BuyerID: &buyer.ID, Page: d.Page{Page: 1, Limit: 1}}
	first, err := r.ListOrders(ctx, filter)
	requireRepoOK(t, err)
	if len(first.Items) != 1 || first.Items[0].Status != m.StatusPending || !first.HasMore {
		t.Fatalf("first buyer page = %+v, want pending order, no draft, and more pages", first)
	}
	paid := m.StatusPaid
	filter.Status = &paid
	list, err := r.ListOrders(ctx, filter)
	requireRepoOK(t, err)
	if len(list.Items) != 1 || list.Items[0].ID != newer || !list.HasMore {
		t.Fatalf("first buyer page filtered by status = %+v, want %d", list, newer)
	}
	filter.Page.Page = 2
	list, err = r.ListOrders(ctx, filter)
	requireRepoOK(t, err)
	if len(list.Items) != 1 || list.Items[0].ID != order || list.HasMore {
		t.Fatalf("last buyer page filtered by status = %+v, want %d", list, order)
	}

	list, err = r.ListOrders(ctx, d.OrderFilter{SellerID: &seller.ID, Status: &paid})
	requireRepoOK(t, err)
	if len(list.Items) != 2 || list.Items[0].ID != order || list.Items[1].ID != sold {
		t.Fatalf("seller order list = %+v, want %d then %d", list, order, sold)
	}
	list, err = r.ListOrders(ctx, d.OrderFilter{Status: &paid, Page: d.Page{Page: 1, Limit: 100}})
	requireRepoOK(t, err)
	for _, id := range []int64{order, newer, sold} {
		if !slices.ContainsFunc(list.Items, func(got d.Order) bool { return got.ID == id && got.Status == paid }) {
			t.Fatalf("admin paid order list is missing %d: %+v", id, list)
		}
	}

	got, err := r.GetOrder(ctx, order, false)
	requireRepoOK(t, err)
	if got.BuyerID != buyer.ID || got.SellerID == nil || *got.SellerID != seller.ID || got.Status != paid ||
		!got.CreatedAt.Equal(at) || !got.TotalAmount.Equal(decimal.NewFromInt(16)) || len(got.Items) != 1 {
		t.Fatalf("order = %+v, want buyer %d, seller %d, paid total 16 and one item", got, buyer.ID, seller.ID)
	}
	item := got.Items[0]
	if item.ProductID != p.ID || item.Name != p.Name || item.Quantity != 2 ||
		!item.PriceAtPurchase.Equal(decimal.NewFromInt(8)) || !item.LineAmount.Equal(decimal.NewFromInt(16)) {
		t.Fatalf("order item = %+v, want %d × 2 at historical price 8", item, p.ID)
	}
	if _, err := r.GetOrder(ctx, draft, false); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("get draft as order error = %v, want not found", err)
	}
}

func TestV2Repository_CartItems_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	buyer := v2FixtureUser(t, m.RoleBuyer)
	seller := v2FixtureSeller(t)
	p := v2FixtureProduct(t, seller.ID, "p1", 10)

	cart, err := r.EnsureCart(ctx, buyer.ID)
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM orders WHERE user_id=$1", buyer.ID) })
	again, err := r.EnsureCart(ctx, buyer.ID)
	requireRepoOK(t, err)
	if cart.ID <= 0 || cart.BuyerID != buyer.ID || again.ID != cart.ID || !cart.TotalAmount.IsZero() || len(cart.Items) != 0 {
		t.Fatalf("ensure cart was not idempotent or started nonempty: %+v, %+v", cart, again)
	}
	put := func(productID int64, quantity int, create bool) error {
		return r.WithinTx(ctx, func(txCtx context.Context) error {
			return r.SetCartItem(txCtx, cart.ID, productID, quantity, create)
		})
	}
	requireRepoOK(t, put(p.ID, 2, true))
	if err := put(p.ID, 1, true); !errors.Is(err, s.ErrConflict) {
		t.Fatalf("duplicate cart item error = %v, want conflict", err)
	}
	if err := put(-1, 1, true); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("missing product error = %v, want not found", err)
	}
	requireRepoOK(t, put(p.ID, 3, false))
	p.Price = decimal.NewFromInt(12)
	_, err = r.SaveProduct(ctx, p, p.Revision)
	requireRepoOK(t, err)
	got, err := r.GetCart(ctx, buyer.ID, false)
	requireRepoOK(t, err)
	if len(got.Items) != 1 || !got.TotalAmount.Equal(decimal.NewFromInt(36)) {
		t.Fatalf("cart = %+v, want one item and total 36 after price update", got)
	}
	item := got.Items[0]
	if item.ProductID != p.ID || item.SellerID != seller.ID || item.Quantity != 3 ||
		!item.UnitPrice.Equal(decimal.NewFromInt(12)) || !item.LineAmount.Equal(got.TotalAmount) {
		t.Fatalf("cart item = %+v, want quantity 3 at current price 12", item)
	}

	requireRepoOK(t, r.WithinTx(ctx, func(txCtx context.Context) error {
		return r.DeleteCartItem(txCtx, cart.ID, p.ID)
	}))
	got, err = r.GetCart(ctx, buyer.ID, false)
	requireRepoOK(t, err)
	if len(got.Items) != 0 || !got.TotalAmount.IsZero() {
		t.Fatalf("cart not empty after removal: %+v", got)
	}
	if err := put(p.ID, 1, false); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("update removed item error = %v, want not found", err)
	}
}

func TestV2Repository_GetCart_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	buyer, other := v2FixtureUser(t, m.RoleBuyer), v2FixtureUser(t, m.RoleBuyer)
	if _, err := r.GetCart(ctx, buyer.ID, true); err == nil {
		t.Fatal("locking without a transaction succeeded")
	}
	cart, err := r.EnsureCart(ctx, buyer.ID)
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM orders WHERE id=$1", cart.ID) })

	err = r.WithinTx(ctx, func(txCtx context.Context) error {
		got, err := r.GetCart(txCtx, buyer.ID, true)
		if err != nil {
			return err
		}
		if got.ID != cart.ID {
			t.Errorf("locked cart ID = %d, want %d", got.ID, cart.ID)
		}

		// The draft need not exist for a locked read to serialize creation.
		if _, err := r.GetCart(txCtx, other.ID, true); !errors.Is(err, s.ErrNotFound) {
			t.Errorf("get missing locked draft error = %v, want not found", err)
			return err
		}
		return r.WithinTx(ctx, func(contender context.Context) error {
			tx, ok := repo.GetTxFromCtx(contender)
			if !ok {
				t.Fatal("missing transaction on contender context")
			}
			if _, err := tx.Exec(contender, "SET LOCAL lock_timeout = '100ms'"); err != nil {
				return err
			}
			_, err := r.GetCart(contender, other.ID, true)
			return err
		})
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgerrcode.LockNotAvailable {
		t.Fatalf("contender for the same buyer = %v, want lock unavailable", err)
	}
}

func TestV2Repository_ListExpiredOrders_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	buyer := v2FixtureUser(t, m.RoleBuyer)
	seller := v2FixtureSeller(t)
	now := time.Date(2040, 2, 3, 10, 0, 0, 0, time.UTC)

	legacyExpired := v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPending, now.Add(-30*time.Minute), 10)
	legacyFuture := v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPending, now.Add(-29*time.Minute), 10)
	legacyPaid := v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, now.Add(-time.Hour), 10)
	address, err := r.InsertAddress(ctx, d.Address{UserID: buyer.ID})
	requireRepoOK(t, err)
	create := func(status m.OrderStatus, expires time.Time) int64 {
		t.Helper()
		id := v2FixtureOrder(t, buyer.ID, seller.ID, status, now.Add(-time.Hour), 20)
		_, err := testPool.Exec(ctx, `
			UPDATE orders SET payment_policy='v2', address_id=$1, snapshot_address_id=$1,
			snapshot_city='', snapshot_street='', snapshot_house='', snapshot_zip_code='', snapshot_is_default=false,
			checked_out_at=$2, payment_expires_at=$3 WHERE id=$4
		`, address.ID, expires.Add(-time.Minute), expires, id)
		requireRepoOK(t, err)
		return id
	}
	expired := create(m.StatusPending, now)
	future := create(m.StatusPending, now.Add(time.Second))
	paid := create(m.StatusPaid, now.Add(-time.Second))

	ids, err := r.ListExpiredOrders(ctx, now)
	requireRepoOK(t, err)
	for _, id := range []int64{legacyExpired, expired} {
		if !slices.Contains(ids, id) {
			t.Errorf("expired pending order %d not selected: %v", id, ids)
		}
	}
	for _, id := range []int64{legacyFuture, legacyPaid, future, paid} {
		if slices.Contains(ids, id) {
			t.Errorf("unexpired or paid order %d selected: %v", id, ids)
		}
	}
}

func TestV2Repository_TransitionOrder_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	buyer := v2FixtureUser(t, m.RoleBuyer)
	seller := v2FixtureSeller(t)
	p := v2FixtureProduct(t, seller.ID, "p1", 10)
	_, err := testPool.Exec(ctx, "UPDATE products SET reserved_quantity=$1 WHERE id=$2", 4, p.ID)
	requireRepoOK(t, err)
	id := v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, time.Now(), 20)
	deltas := []d.InventoryDelta{{ProductID: p.ID, Stock: -2, Reserved: -2}}

	var before d.Order
	requireRepoOK(t, r.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		before, err = r.GetOrder(txCtx, id, true)
		if err != nil {
			return err
		}

		var lockedID int64
		lockErr := testPool.QueryRow(ctx, "SELECT id FROM orders WHERE id=$1 FOR UPDATE NOWAIT", id).Scan(&lockedID)
		var pgErr *pgconn.PgError
		if !errors.As(lockErr, &pgErr) || pgErr.Code != pgerrcode.LockNotAvailable {
			t.Errorf("other transaction locking order = %v, want lock unavailable", lockErr)
		}

		after, err := r.TransitionOrder(txCtx, before, m.StatusShipped, deltas)
		if err == nil && after.Status != m.StatusShipped {
			t.Errorf("persisted status = %s, want shipped", after.Status)
		}
		return err
	}))

	err = r.WithinTx(ctx, func(txCtx context.Context) error {
		_, err := r.TransitionOrder(txCtx, before, m.StatusShipped, deltas)
		return err
	})
	if !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("transition with stale status = %v, want not found", err)
	}
	got, err := r.GetProduct(ctx, p.ID)
	requireRepoOK(t, err)
	if got.StockQuantity != 8 || got.ReservedQuantity != 2 {
		t.Fatalf("invalid transition did not roll back inventory: stock = %d, reserved = %d, want 8 and 2",
			got.StockQuantity, got.ReservedQuantity)
	}
}
