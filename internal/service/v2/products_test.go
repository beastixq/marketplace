package v2_test

import (
	"testing"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func sampleProduct() d.Product {
	return d.Product{Product: m.Product{
		ID: 2, SellerID: 3, Name: "p1", Price: decimal.RequireFromString("3.25"), StockQuantity: 5, ReservedQuantity: 2,
	}, CategoryIDs: []int64{4}, Revision: 6}
}

func TestProductReads(t *testing.T) {
	p := sampleProduct()
	for _, tc := range []struct {
		name      string
		deleted   bool
		err       error
		wantError error
	}{
		{"active", false, nil, nil},
		{"deleted", true, nil, svc.ErrNotFound},
		{"missing", false, svc.ErrNotFound, svc.ErrNotFound},
		{"lookup failed", false, errPersistence, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			stored := p
			if tc.deleted {
				stored.DeletedAt = value(testTime())
			}
			r.EXPECT().GetProduct(ctx, p.ID).Return(stored, tc.err)
			got, err := s.GetProduct(ctx, svc.Actor{}, p.ID)
			require.ErrorIs(t, err, tc.wantError)
			if err == nil {
				require.Equal(t, d.ProductView{Product: p, ETag: `"public-product-2-v6"`}, got)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		items []d.Product
		err   error
	}{
		{"catalog", []d.Product{p}, nil},
		{"empty catalog", []d.Product{}, nil},
		{"list failed", nil, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			f := d.ProductFilter{Page: d.Page{Page: 2, Limit: 5}, CategoryIDs: p.CategoryIDs, Search: "p1", IncludeDeleted: true}
			wantFilter := f
			wantFilter.IncludeDeleted = false
			r.EXPECT().ListProducts(ctx, wantFilter).Return(d.List[d.Product]{Page: 2, Limit: 5, Items: tc.items}, tc.err)
			got, err := s.ListProducts(ctx, svc.Actor{}, f)
			require.ErrorIs(t, err, tc.err)
			if err == nil {
				want := d.List[d.ProductView]{Page: 2, Limit: 5, Items: []d.ProductView{}}
				if len(tc.items) > 0 {
					want.Items = []d.ProductView{{Product: p, ETag: `"public-product-2-v6"`}}
				}
				require.Equal(t, want, got)
			}
		})
	}
}

func TestProductHistoryAndReviews(t *testing.T) {
	p := sampleProduct()
	for _, tc := range []struct {
		name    string
		readErr error
		listErr error
		wantErr error
	}{
		{"populated", nil, nil, nil},
		{"no such product", svc.ErrNotFound, nil, svc.ErrNotFound},
		{"product read failed", errPersistence, nil, errPersistence},
		{"list failed", nil, errPersistence, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("price history", func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				f := d.HistoryFilter{Page: d.Page{Page: 2, Limit: 5}, From: value(testTime())}
				list := d.List[d.PriceHistory]{Items: []d.PriceHistory{{ID: 7, ProductID: p.ID, OldPrice: decimal.NewFromInt(3), NewPrice: p.Price}}, Page: 2, Limit: 5}
				r.EXPECT().GetProduct(ctx, p.ID).Return(p, tc.readErr)
				if tc.readErr == nil {
					r.EXPECT().ListProductPriceHistory(ctx, p.ID, f).Return(list, tc.listErr)
				}
				got, err := s.ListProductPriceHistory(ctx, p.ID, f)
				require.ErrorIs(t, err, tc.wantErr)
				if err == nil {
					require.Equal(t, list, got)
				}
			})
			t.Run("public reviews", func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				page := d.Page{Page: 2, Limit: 5}
				list := d.List[d.Review]{Items: []d.Review{{Review: m.Review{ID: 7, ProductID: p.ID, Rating: 5}, AuthorName: "u1"}}, Page: 2, Limit: 5}
				r.EXPECT().GetProduct(ctx, p.ID).Return(p, tc.readErr)
				if tc.readErr == nil {
					r.EXPECT().ListReviews(ctx, d.ReviewFilter{Page: page, ProductID: &p.ID}).Return(list, tc.listErr)
				}
				got, err := s.ListProductReviews(ctx, p.ID, page)
				require.ErrorIs(t, err, tc.wantErr)
				if err == nil {
					require.Equal(t, list, got)
				}
			})
		})
	}
}

func TestCreateProduct(t *testing.T) {
	p := sampleProduct()
	seller, admin := actor(1, m.RoleSeller), actor(2, m.RoleAdmin)
	for _, tc := range []struct {
		name          string
		who           svc.Actor
		explicitOwner bool
		sellerErr     error
		categoryErr   error
		insertErr     error
		wantErr       error
	}{
		{name: "seller's own profile", who: seller},
		{name: "admin selects existing seller", who: admin, explicitOwner: true},
		{name: "buyer forbidden", who: actor(4, m.RoleBuyer), wantErr: svc.ErrForbidden},
		{name: "seller cannot supply foreign profile", who: seller, explicitOwner: true, wantErr: svc.ErrValidation},
		{name: "admin must select profile", who: admin, wantErr: svc.ErrValidation},
		{name: "owner missing", who: seller, sellerErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "seller lookup failed", who: admin, explicitOwner: true, sellerErr: errPersistence, wantErr: errPersistence},
		{name: "category missing", who: seller, categoryErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "insert failed", who: seller, insertErr: errPersistence, wantErr: errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			f := d.ProductCreate{Name: p.Name, Price: p.Price, StockQuantity: p.StockQuantity, CategoryIDs: p.CategoryIDs}
			if tc.explicitOwner {
				f.SellerID = value(p.SellerID)
			}
			if tc.wantErr != svc.ErrForbidden && tc.wantErr != svc.ErrValidation {
				profile := d.Seller{ID: p.SellerID, UserID: seller.UserID}
				if tc.who == seller {
					r.EXPECT().FindSellerByUser(ctx, seller.UserID).Return(profile, tc.sellerErr)
				} else {
					r.EXPECT().GetSeller(ctx, p.SellerID).Return(profile, tc.sellerErr)
				}
				if tc.sellerErr == nil {
					r.EXPECT().GetCategory(ctx, p.CategoryIDs[0]).Return(d.Category{ID: p.CategoryIDs[0]}, tc.categoryErr)
					if tc.categoryErr == nil {
						input := p
						input.ID, input.Revision, input.ReservedQuantity = 0, 0, 0
						r.EXPECT().InsertProduct(ctx, input).Return(p, tc.insertErr)
						if tc.insertErr == nil && tc.who == seller {
							r.EXPECT().FindSellerByUser(ctx, seller.UserID).Return(profile, nil)
						}
					}
				}
			}
			got, err := s.CreateProduct(ctx, tc.who, f)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.Equal(t, d.ProductView{Product: p, Managed: true, ETag: `"product-2-v6"`}, got)
			}
		})
	}
}

func TestManagedProductMutations(t *testing.T) {
	p := sampleProduct()
	seller, admin := actor(1, m.RoleSeller), actor(2, m.RoleAdmin)
	for _, tc := range []struct {
		name      string
		who       svc.Actor
		readErr   error
		deleted   bool
		sellerErr error
		foreign   bool
		stale     bool
		writeErr  error
		wantErr   error
	}{
		{name: "owner", who: seller},
		{name: "admin", who: admin},
		{name: "buyer forbidden", who: actor(4, m.RoleBuyer), wantErr: svc.ErrForbidden},
		{name: "another seller", who: seller, foreign: true, wantErr: svc.ErrForbidden},
		{name: "no seller profile", who: seller, sellerErr: svc.ErrNotFound, wantErr: svc.ErrForbidden},
		{name: "seller lookup failed", who: seller, sellerErr: errPersistence, wantErr: errPersistence},
		{name: "missing product", who: seller, readErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "lookup failure", who: seller, readErr: errPersistence, wantErr: errPersistence},
		{name: "deleted product", who: seller, deleted: true, wantErr: svc.ErrNotFound},
		{name: "stale ETag", who: seller, stale: true, wantErr: svc.ErrStaleProduct},
		{name: "persistence failure", who: seller, writeErr: errPersistence, wantErr: errPersistence},
		{name: "revision race", who: seller, writeErr: svc.ErrStaleProduct, wantErr: svc.ErrStaleProduct},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, operation := range []string{"patch", "delete"} {
				t.Run(operation, func(t *testing.T) {
					ctx := t.Context()
					s, r := useCase(t)
					tag := `"product-2-v6"`
					if tc.stale {
						tag = `"product-2-v5"`
					}
					match := d.ProductPrecondition{Tags: []string{tag}}
					updated := p
					updated.Name, updated.CategoryIDs = "p2", []int64{5}
					saved := updated
					saved.Revision++
					if tc.who.Role != m.RoleBuyer {
						stored := p
						if tc.deleted {
							stored.DeletedAt = value(testTime())
						}
						r.EXPECT().GetProduct(ctx, p.ID).Return(stored, tc.readErr)
						profile := d.Seller{ID: p.SellerID, UserID: seller.UserID}
						if tc.foreign {
							profile.ID++
						}
						if tc.who == seller && !tc.deleted && tc.readErr == nil {
							r.EXPECT().FindSellerByUser(ctx, seller.UserID).Return(profile, tc.sellerErr)
						}
						if !tc.deleted && tc.readErr == nil && tc.sellerErr == nil && !tc.foreign && !tc.stale {
							if operation == "patch" {
								r.EXPECT().GetCategory(ctx, updated.CategoryIDs[0]).Return(d.Category{ID: updated.CategoryIDs[0]}, nil)
								r.EXPECT().SaveProduct(ctx, updated, p.Revision).Return(saved, tc.writeErr)
								if tc.who == seller && tc.writeErr == nil {
									r.EXPECT().FindSellerByUser(ctx, seller.UserID).Return(profile, nil)
								}
							} else {
								r.EXPECT().DeleteProduct(ctx, p.ID, p.Revision).Return(tc.writeErr)
							}
						}
					}
					if operation == "delete" {
						require.ErrorIs(t, s.DeleteProduct(ctx, tc.who, p.ID, match), tc.wantErr)
					} else {
						got, err := s.PatchProduct(ctx, tc.who, p.ID, match, d.ProductPatch{Name: field(updated.Name), CategoryIDs: field(updated.CategoryIDs)})
						require.ErrorIs(t, err, tc.wantErr)
						if err == nil {
							require.Equal(t, d.ProductView{Product: saved, Managed: true, ETag: `"product-2-v7"`}, got)
						}
					}
				})
			}
		})
	}
}
