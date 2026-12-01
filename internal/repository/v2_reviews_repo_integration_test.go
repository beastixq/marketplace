//go:build integration

package repository_test

import (
	"errors"
	"testing"
	"time"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
)

func TestV2Repository_ReviewPersistence_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	u1, u2 := v2FixtureUser(t, m.RoleBuyer), v2FixtureUser(t, m.RoleBuyer)
	seller := v2FixtureSeller(t)
	p := v2FixtureProduct(t, seller.ID, "p1", 10)
	otherProduct := v2FixtureProduct(t, seller.ID, "p2", 20)
	blank := ""
	create := func(userID, productID int64, rating int8) d.Review {
		t.Helper()
		v, err := r.InsertReview(ctx, d.Review{Review: m.Review{UserID: userID, ProductID: productID, Rating: rating, Comment: &blank}})
		requireRepoOK(t, err)
		t.Cleanup(func() { cleanupExec(t, "DELETE FROM reviews WHERE id=$1", v.ID) })
		return v
	}
	v := create(u1.ID, p.ID, 4)
	other := create(u2.ID, p.ID, 3)
	create(u1.ID, otherProduct.ID, 2)
	if v.ID <= 0 || v.AuthorName != u1.FullName || v.UserID != u1.ID || v.ProductID != p.ID ||
		v.CreatedAt.IsZero() || v.Rating != 4 || v.Comment == nil || *v.Comment != "" {
		t.Fatalf("inserted review = %+v", v)
	}
	if _, err := r.InsertReview(ctx, v); !errors.Is(err, s.ErrReviewAlreadyExists) {
		t.Fatalf("duplicate review error = %v, want review already exists", err)
	}

	v.Rating, v.Comment = 5, nil
	_, err := r.SaveReview(ctx, v)
	requireRepoOK(t, err)
	got, err := r.GetReview(ctx, v.ID)
	requireRepoOK(t, err)
	if got.ID != v.ID || got.Rating != 5 || got.Comment != nil || got.AuthorName != u1.FullName {
		t.Fatalf("persisted review = %+v, want %+v", got, v)
	}

	f := d.ReviewFilter{Page: d.Page{Page: 1, Limit: 1}, ProductID: &p.ID}
	list, err := r.ListReviews(ctx, f)
	requireRepoOK(t, err)
	if len(list.Items) != 1 || list.Items[0].ID != other.ID || !list.HasMore {
		t.Fatalf("newest review page = %+v, want %d and another page", list, other.ID)
	}
	f.UserID = &u1.ID
	list, err = r.ListReviews(ctx, f)
	requireRepoOK(t, err)
	if len(list.Items) != 1 || list.Items[0].ID != v.ID || list.HasMore {
		t.Fatalf("author-filtered reviews = %+v, want %d only", list, v.ID)
	}

	requireRepoOK(t, r.DeleteReview(ctx, v.ID))
	if _, err := r.GetReview(ctx, v.ID); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("get removed review error = %v, want not found", err)
	}
	if _, err := r.SaveReview(ctx, v); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("save removed review error = %v, want not found", err)
	}
}

func TestV2Repository_HasDeliveredPurchase_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	buyer, other := v2FixtureUser(t, m.RoleBuyer), v2FixtureUser(t, m.RoleBuyer)
	seller := v2FixtureSeller(t)
	p1 := v2FixtureProduct(t, seller.ID, "p1", 10)
	p2 := v2FixtureProduct(t, seller.ID, "p2", 20)
	// A delivered order for another buyer or another product does not qualify.
	v2FixtureOrderItem(t, v2FixtureOrder(t, other.ID, seller.ID, m.StatusDelivered, time.Now(), 10), p1.ID, 1, 10)
	v2FixtureOrderItem(t, v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusDelivered, time.Now(), 20), p2.ID, 1, 20)
	id := v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPending, time.Now(), 10)
	v2FixtureOrderItem(t, id, p1.ID, 1, 10)

	for _, status := range []m.OrderStatus{m.StatusDraft, m.StatusPending, m.StatusPaid, m.StatusShipped, m.StatusCancelled, m.StatusDelivered} {
		t.Run(string(status), func(t *testing.T) {
			_, err := testPool.Exec(ctx, "UPDATE orders SET status=$1 WHERE id=$2", status, id)
			requireRepoOK(t, err)

			got, err := r.HasDeliveredPurchase(ctx, buyer.ID, p1.ID)
			requireRepoOK(t, err)
			if want := status == m.StatusDelivered; got != want {
				t.Fatalf("qualifies for order status %s = %v, want %v", status, got, want)
			}
		})
	}
}
