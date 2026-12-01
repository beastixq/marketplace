//go:build integration

package repository_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
)

func TestV2Repository_ProductPersistence_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	seller := v2FixtureSeller(t)
	c1, c2 := v2FixtureCategory(t, nil), v2FixtureCategory(t, nil)
	input := d.Product{Product: m.Product{
		SellerID: seller.ID, Name: "p1", Price: decimal.NewFromInt(10), StockQuantity: 6,
	}, CategoryIDs: []int64{c2.ID, c1.ID, c2.ID}}
	p, err := r.InsertProduct(ctx, input)
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM products WHERE id=$1", p.ID) })
	if p.ID <= 0 || p.SellerID != seller.ID || p.Name != input.Name || !p.Price.Equal(input.Price) ||
		p.StockQuantity != input.StockQuantity || !slices.Equal(p.CategoryIDs, []int64{c1.ID, c2.ID}) {
		t.Fatalf("inserted product = %+v, input = %+v", p, input)
	}

	change := p
	change.Name, change.Price, change.StockQuantity = "p2", decimal.NewFromInt(20), 8
	change.CategoryIDs = []int64{c2.ID}
	saved, err := r.SaveProduct(ctx, change, p.Revision)
	requireRepoOK(t, err)
	got, err := r.GetProduct(ctx, p.ID)
	requireRepoOK(t, err)
	if got.Name != change.Name || !got.Price.Equal(change.Price) || got.StockQuantity != change.StockQuantity ||
		!slices.Equal(got.CategoryIDs, change.CategoryIDs) || got.Revision != saved.Revision || got.Revision <= p.Revision {
		t.Fatalf("persisted product = %+v, want %+v with later revision", got, change)
	}
	if _, err := r.SaveProduct(ctx, change, p.Revision); !errors.Is(err, s.ErrStaleProduct) {
		t.Fatalf("stale save error = %v, want stale product", err)
	}

	// An invalid category must not commit the changed price, revision, or link deletion.
	bad := saved
	bad.Price, bad.CategoryIDs = decimal.NewFromInt(30), []int64{-1}
	if _, err := r.SaveProduct(ctx, bad, saved.Revision); !errors.Is(err, s.ErrConflict) {
		t.Fatalf("missing category error = %v, want conflict", err)
	}
	got, err = r.GetProduct(ctx, p.ID)
	requireRepoOK(t, err)
	if !got.Price.Equal(saved.Price) || got.Revision != saved.Revision || !slices.Equal(got.CategoryIDs, saved.CategoryIDs) {
		t.Fatalf("failed save changed persisted product: %+v", got)
	}
	history, err := r.ListProductPriceHistory(ctx, p.ID, d.HistoryFilter{})
	requireRepoOK(t, err)
	if len(history.Items) != 1 || history.Items[0].ProductID != p.ID || history.Items[0].ChangedBy == "" ||
		!history.Items[0].OldPrice.Equal(p.Price) || !history.Items[0].NewPrice.Equal(saved.Price) {
		t.Fatalf("price history = %+v, want only %v -> %v", history.Items, p.Price, saved.Price)
	}
	cutoff := history.Items[0].ChangedAt
	excluded, err := r.ListProductPriceHistory(ctx, p.ID, d.HistoryFilter{To: &cutoff})
	requireRepoOK(t, err)
	if len(excluded.Items) != 0 {
		t.Fatalf("exclusive history cutoff included a boundary change: %+v", excluded)
	}

	_, err = testPool.Exec(ctx, "UPDATE products SET reserved_quantity=$1 WHERE id=$2", 4, p.ID)
	requireRepoOK(t, err)
	got, err = r.GetProduct(ctx, p.ID)
	requireRepoOK(t, err)
	if got.ReservedQuantity != 4 {
		t.Fatalf("reserved quantity = %d, want 4", got.ReservedQuantity)
	}
	change = got
	change.StockQuantity = 3
	if _, err := r.SaveProduct(ctx, change, got.Revision); !errors.Is(err, s.ErrStockBelowReserved) {
		t.Fatalf("stock below reservation error = %v, want stock-below-reserved", err)
	}

	got.CategoryIDs = nil
	saved, err = r.SaveProduct(ctx, got, got.Revision)
	requireRepoOK(t, err)
	if len(saved.CategoryIDs) != 0 || saved.ReservedQuantity != 4 || saved.StockQuantity != 8 {
		t.Fatalf("clearing categories changed inventory or left links: %+v", saved)
	}

	requireRepoOK(t, r.DeleteProduct(ctx, p.ID, saved.Revision))
	deleted, err := r.GetProduct(ctx, p.ID)
	requireRepoOK(t, err)
	if deleted.DeletedAt == nil || deleted.Revision <= saved.Revision {
		t.Fatalf("soft-deleted product = %+v", deleted)
	}
	if err := r.DeleteProduct(ctx, p.ID, saved.Revision); !errors.Is(err, s.ErrStaleProduct) {
		t.Fatalf("second deletion error = %v, want stale product", err)
	}
}

func TestV2Repository_ListProducts_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	seller, other := v2FixtureSeller(t), v2FixtureSeller(t)
	c := v2FixtureCategory(t, nil)
	low := v2FixtureProduct(t, seller.ID, "p1", 10)
	high := v2FixtureProduct(t, seller.ID, "p2", 20)
	deleted := v2FixtureProduct(t, seller.ID, "p3", 15)
	wrongCategory := v2FixtureProduct(t, seller.ID, "p4", 12)
	wrongSeller := v2FixtureProduct(t, other.ID, "p5", 15)
	for _, id := range []int64{low.ID, high.ID, deleted.ID, wrongSeller.ID} {
		_, err := testPool.Exec(ctx, "INSERT INTO product_categories (product_id, category_id) VALUES ($1,$2)", id, c.ID)
		requireRepoOK(t, err)
	}
	deleted, err := r.GetProduct(ctx, deleted.ID)
	requireRepoOK(t, err)
	requireRepoOK(t, r.DeleteProduct(ctx, deleted.ID, deleted.Revision))

	minPrice, maxPrice := decimal.NewFromInt(10), decimal.NewFromInt(20)
	f := d.ProductFilter{Page: d.Page{Page: 1, Limit: 1}, SellerID: &seller.ID, CategoryIDs: []int64{c.ID},
		MinPrice: &minPrice, MaxPrice: &maxPrice, Search: "P", SortingOrder: "desc"}
	first, err := r.ListProducts(ctx, f)
	requireRepoOK(t, err)
	if len(first.Items) != 1 || first.Items[0].ID != high.ID || !first.HasMore {
		t.Fatalf("first page = %+v, want %d and another page", first, high.ID)
	}
	f.Page.Page = 2
	second, err := r.ListProducts(ctx, f)
	requireRepoOK(t, err)
	if len(second.Items) != 1 || second.Items[0].ID != low.ID || second.HasMore {
		t.Fatalf("last page = %+v, want %d only", second, low.ID)
	}

	f.Page = d.Page{Page: 1, Limit: 10}
	f.IncludeDeleted = true
	managed, err := r.ListProducts(ctx, f)
	requireRepoOK(t, err)
	if len(managed.Items) != 3 || managed.Items[1].ID != deleted.ID || managed.Items[1].DeletedAt == nil {
		t.Fatalf("including deleted products = %+v; want %d, %d, %d", managed, high.ID, deleted.ID, low.ID)
	}

	f.CategoryIDs = nil
	f.Search = wrongCategory.Name
	exactName, err := r.ListProducts(ctx, f)
	requireRepoOK(t, err)
	if len(exactName.Items) != 1 || exactName.Items[0].ID != wrongCategory.ID {
		t.Fatalf("search result = %+v, want %d only", exactName, wrongCategory.ID)
	}
	maxPrice = decimal.NewFromInt(11)
	outOfRange, err := r.ListProducts(ctx, f)
	requireRepoOK(t, err)
	if len(outOfRange.Items) != 0 {
		t.Fatalf("price filter included %d: %+v", wrongCategory.ID, outOfRange)
	}
}

func TestV2Repository_LockProducts_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	seller := v2FixtureSeller(t)
	p1 := v2FixtureProduct(t, seller.ID, "p1", 10)
	p2 := v2FixtureProduct(t, seller.ID, "p2", 20)
	if _, err := r.LockProducts(ctx, []int64{p1.ID}); err == nil {
		t.Fatal("locking without a transaction succeeded")
	}

	requireRepoOK(t, r.WithinTx(ctx, func(txCtx context.Context) error {
		got, err := r.LockProducts(txCtx, []int64{p2.ID, -1, p1.ID})
		if err != nil {
			return err
		}
		if len(got) != 2 || got[0].ID != p1.ID || got[1].ID != p2.ID || !got[1].Price.Equal(p2.Price) {
			t.Errorf("locked products = %+v, want %d then %d", got, p1.ID, p2.ID)
		}
		var lockedID int64
		err = testPool.QueryRow(ctx, "SELECT id FROM products WHERE id=$1 FOR UPDATE NOWAIT", p1.ID).Scan(&lockedID)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != pgerrcode.LockNotAvailable {
			t.Errorf("other transaction locking product = %v, want lock unavailable", err)
		}
		return nil
	}))
}
