package v2_test

import (
	"testing"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/stretchr/testify/require"
)

func TestProductReviewEligibility(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	const productID int64 = 2
	for _, tc := range []struct {
		name      string
		who       svc.Actor
		existing  bool
		purchased bool
		lookupErr error
		want      bool
		err       error
	}{
		{"delivered", buyer, false, true, nil, true, nil},
		{"not delivered", buyer, false, false, nil, false, nil},
		{"already reviewed", buyer, true, true, nil, false, nil},
		{"purchase lookup failure", buyer, false, false, errPersistence, false, errPersistence},
		{"guest", svc.Actor{}, false, false, nil, false, svc.ErrUnauthorized},
		{"seller", actor(1, m.RoleSeller), false, false, nil, false, svc.ErrForbidden},
		{"admin", actor(1, m.RoleAdmin), false, false, nil, false, svc.ErrForbidden},
		{"analyst", actor(1, m.RoleAnalyst), false, false, nil, false, svc.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			if tc.who == buyer {
				r.EXPECT().GetProduct(ctx, productID).Return(d.Product{Product: m.Product{ID: productID}}, nil)
				var result d.List[d.Review]
				if tc.existing {
					result.Items = []d.Review{{}}
				}
				r.EXPECT().ListReviews(ctx, d.ReviewFilter{Page: d.Page{Page: 1, Limit: 1}, ProductID: value(productID), UserID: value(buyer.UserID)}).Return(result, nil)
				if !tc.existing {
					r.EXPECT().HasDeliveredPurchase(ctx, buyer.UserID, productID).Return(tc.purchased, tc.lookupErr)
				}
			}
			got, err := s.GetProductReviewEligibility(ctx, tc.who, productID)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestCreateProductReview(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	const productID int64 = 2
	now := testTime()
	for _, tc := range []struct {
		name          string
		productErr    error
		deleted       bool
		alreadyExists bool
		listErr       error
		purchased     bool
		purchaseErr   error
		insertErr     error
		wantErr       error
	}{
		{name: "delivered purchase", purchased: true},
		{name: "product absent", productErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "lookup failure", productErr: errPersistence, wantErr: errPersistence},
		{name: "deleted product", deleted: true, wantErr: svc.ErrNotFound},
		{name: "duplicate", alreadyExists: true, wantErr: svc.ErrReviewAlreadyExists},
		{name: "duplicate check failed", listErr: errPersistence, wantErr: errPersistence},
		{name: "purchase not delivered", wantErr: svc.ErrReviewPurchaseRequired},
		{name: "purchase check failed", purchaseErr: errPersistence, wantErr: errPersistence},
		{name: "concurrent duplicate", purchased: true, insertErr: svc.ErrReviewAlreadyExists, wantErr: svc.ErrReviewAlreadyExists},
		{name: "insert failure", purchased: true, insertErr: errPersistence, wantErr: errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			product := d.Product{Product: m.Product{ID: productID}}
			if tc.deleted {
				product.DeletedAt = &now
			}
			cmd := d.ReviewCreate{Rating: 4, Comment: value("")}
			input := d.Review{Review: m.Review{UserID: buyer.UserID, ProductID: productID, Rating: cmd.Rating, Comment: cmd.Comment}}
			created := input
			created.ID = 3
			r.EXPECT().GetProduct(ctx, productID).Return(product, tc.productErr)
			if tc.productErr == nil && !tc.deleted {
				var result d.List[d.Review]
				if tc.alreadyExists {
					result.Items = []d.Review{created}
				}
				r.EXPECT().ListReviews(ctx, d.ReviewFilter{Page: d.Page{Page: 1, Limit: 1}, ProductID: value(productID), UserID: value(buyer.UserID)}).Return(result, tc.listErr)
				if tc.listErr == nil && !tc.alreadyExists {
					r.EXPECT().HasDeliveredPurchase(ctx, buyer.UserID, productID).Return(tc.purchased, tc.purchaseErr)
					if tc.purchased && tc.purchaseErr == nil {
						r.EXPECT().InsertReview(ctx, input).Return(created, tc.insertErr)
					}
				}
			}
			got, err := s.CreateProductReview(ctx, buyer, productID, cmd)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.Equal(t, created, got)
			}
		})
	}
	t.Run("seller cannot write", func(t *testing.T) {
		s, _ := useCase(t)
		_, err := s.CreateProductReview(t.Context(), actor(1, m.RoleSeller), productID, d.ReviewCreate{Rating: 4})
		require.ErrorIs(t, err, svc.ErrForbidden)
	})
}

func TestReviewReadAndOwnedMutations(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	review := d.Review{Review: m.Review{ID: 2, ProductID: 3, UserID: buyer.UserID, Rating: 4, Comment: value("")}}
	for _, tc := range []struct {
		name     string
		ownerID  int64
		readErr  error
		writeErr error
		wantErr  error
	}{
		{"success", 1, nil, nil, nil},
		{"missing review", 1, svc.ErrNotFound, nil, svc.ErrNotFound},
		{"lookup failure", 1, errPersistence, nil, errPersistence},
		{"foreign review", 2, nil, nil, svc.ErrForbidden},
		{"write failure", 1, nil, errPersistence, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, operation := range []string{"get", "patch", "delete"} {
				if operation == "get" && tc.writeErr != nil {
					continue
				}
				t.Run(operation, func(t *testing.T) {
					ctx := t.Context()
					s, r := useCase(t)
					old := review
					old.UserID = tc.ownerID
					r.EXPECT().GetReview(ctx, review.ID).Return(old, tc.readErr)
					updated := old
					updated.Rating, updated.Comment = 5, nil
					if tc.readErr == nil && tc.ownerID == buyer.UserID {
						switch operation {
						case "patch":
							r.EXPECT().SaveReview(ctx, updated).Return(updated, tc.writeErr)
						case "delete":
							r.EXPECT().DeleteReview(ctx, review.ID).Return(tc.writeErr)
						}
					}
					switch operation {
					case "get":
						got, err := s.GetReview(ctx, buyer, review.ID)
						require.ErrorIs(t, err, tc.wantErr)
						if err == nil {
							require.Equal(t, review, got)
						}
					case "patch":
						got, err := s.PatchReview(ctx, buyer, review.ID, d.ReviewPatch{Rating: field(int8(5)), Comment: d.Field[string]{Set: true, Null: true}})
						require.ErrorIs(t, err, tc.wantErr)
						if err == nil {
							require.Equal(t, updated, got)
						}
					case "delete":
						require.ErrorIs(t, s.DeleteReview(ctx, buyer, review.ID), tc.wantErr)
					}
				})
			}
		})
	}
	t.Run("admin cannot patch a buyer review", func(t *testing.T) {
		s, _ := useCase(t)
		_, err := s.PatchReview(t.Context(), actor(2, m.RoleAdmin), review.ID, d.ReviewPatch{Rating: field(int8(5))})
		require.ErrorIs(t, err, svc.ErrForbidden)
	})
}
