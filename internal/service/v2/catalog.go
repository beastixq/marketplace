package v2

import (
	"context"
	"errors"
	"fmt"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/shopspring/decimal"
)

func (s *Service) ListCategories(ctx context.Context, f d.CategoryFilter) (d.List[d.Category], error) {
	f.Page = page(f.Page)
	if !pageValid(f.Page) {
		return d.List[d.Category]{}, ErrValidation
	}
	return s.repo.ListCategories(ctx, f)
}
func (s *Service) GetCategory(ctx context.Context, id int64) (d.Category, error) {
	return s.repo.GetCategory(ctx, id)
}
func (s *Service) CreateCategory(ctx context.Context, a Actor, c d.CategoryCreate) (d.Category, error) {
	if e := require(a, m.RoleAdmin); e != nil {
		return d.Category{}, e
	}
	if !textValid(c.Name, 255) || !nullableValid(c.Description, 5000) {
		return d.Category{}, ErrValidation
	}
	if c.ParentID != nil {
		if _, e := s.repo.GetCategory(ctx, *c.ParentID); e != nil {
			if errors.Is(e, ErrNotFound) {
				return d.Category{}, ErrValidation
			}
			return d.Category{}, e
		}
	}
	return s.repo.InsertCategory(ctx, d.Category{Name: c.Name, Description: c.Description, ParentID: c.ParentID})
}
func (s *Service) PatchCategory(ctx context.Context, a Actor, id int64, p d.CategoryPatch) (d.Category, error) {
	if e := require(a, m.RoleAdmin); e != nil {
		return d.Category{}, e
	}
	if !p.Name.Set && !p.Description.Set && !p.ParentID.Set || p.Name.Set && (p.Name.Null || !textValid(p.Name.Value, 255)) || p.Description.Set && !p.Description.Null && !nullableValid(&p.Description.Value, 5000) {
		return d.Category{}, ErrValidation
	}
	c, e := s.repo.GetCategory(ctx, id)
	if e != nil {
		return c, e
	}
	if p.Name.Set {
		c.Name = p.Name.Value
	}
	if p.ParentID.Set && !p.ParentID.Null {
		if _, e = s.repo.GetCategory(ctx, p.ParentID.Value); e != nil {
			if errors.Is(e, ErrNotFound) {
				return d.Category{}, ErrValidation
			}
			return c, e
		}
	}
	applyNullable(p.ParentID, &c.ParentID)
	applyNullable(p.Description, &c.Description)
	return s.repo.SaveCategory(ctx, c)
}
func (s *Service) DeleteCategory(ctx context.Context, a Actor, id int64) error {
	if e := require(a, m.RoleAdmin); e != nil {
		return e
	}
	return s.repo.DeleteCategory(ctx, id)
}
func (s *Service) CreateSellerProfile(ctx context.Context, a Actor, c d.SellerCreate) (d.Seller, error) {
	if e := require(a, m.RoleSeller); e != nil {
		return d.Seller{}, e
	}
	if !textValid(c.CompanyName, 255) || !nullableValid(c.Description, 5000) {
		return d.Seller{}, ErrValidation
	}
	return s.repo.InsertSeller(ctx, d.Seller{UserID: a.UserID, CompanyName: c.CompanyName, Description: c.Description})
}
func (s *Service) GetCurrentSeller(ctx context.Context, a Actor) (d.Seller, error) {
	if e := require(a, m.RoleSeller); e != nil {
		return d.Seller{}, e
	}
	return s.repo.FindSellerByUser(ctx, a.UserID)
}
func (s *Service) GetSeller(ctx context.Context, id int64) (d.Seller, error) {
	return s.repo.GetSeller(ctx, id)
}
func (s *Service) PatchSeller(ctx context.Context, a Actor, id int64, p d.SellerPatch) (d.Seller, error) {
	if e := require(a, m.RoleSeller, m.RoleAdmin); e != nil {
		return d.Seller{}, e
	}
	if !p.CompanyName.Set && !p.Description.Set || p.CompanyName.Set && (p.CompanyName.Null || !textValid(p.CompanyName.Value, 255)) || p.Description.Set && !p.Description.Null && !nullableValid(&p.Description.Value, 5000) {
		return d.Seller{}, ErrValidation
	}
	v, e := s.repo.GetSeller(ctx, id)
	if e != nil {
		return v, e
	}
	if e = owner(a, v.UserID); e != nil {
		return d.Seller{}, e
	}
	if p.CompanyName.Set {
		v.CompanyName = p.CompanyName.Value
	}
	applyNullable(p.Description, &v.Description)
	return s.repo.SaveSeller(ctx, v)
}
func (s *Service) DeleteSeller(ctx context.Context, a Actor, id int64) error {
	if e := require(a, m.RoleSeller, m.RoleAdmin); e != nil {
		return e
	}
	v, e := s.repo.GetSeller(ctx, id)
	if e != nil {
		return e
	}
	if e = owner(a, v.UserID); e != nil {
		return e
	}
	return s.repo.DeleteSeller(ctx, id)
}
func (s *Service) productView(ctx context.Context, a Actor, p d.Product) (d.ProductView, error) {
	managed := a.IsAdmin()
	if a.Role == m.RoleSeller {
		v, e := s.repo.FindSellerByUser(ctx, a.UserID)
		if e != nil && !errors.Is(e, ErrNotFound) {
			return d.ProductView{}, e
		}
		managed = e == nil && v.ID == p.SellerID
	}
	prefix := "public-"
	if managed {
		prefix = ""
	}
	return d.ProductView{Product: p, Managed: managed, ETag: fmt.Sprintf("\"%sproduct-%d-v%d\"", prefix, p.ID, p.Revision)}, nil
}
func (s *Service) GetProduct(ctx context.Context, a Actor, id int64) (d.ProductView, error) {
	p, e := s.cachedProduct(ctx, id)
	if e != nil {
		return d.ProductView{}, e
	}
	return s.productView(ctx, a, p)
}
func (s *Service) getProduct(ctx context.Context, a Actor, id int64) (d.ProductView, error) {
	p, e := s.repo.GetProduct(ctx, id)
	if e != nil {
		return d.ProductView{}, e
	}
	if p.DeletedAt != nil {
		return d.ProductView{}, ErrNotFound
	}
	return s.productView(ctx, a, p)
}
func (s *Service) ListProducts(ctx context.Context, a Actor, f d.ProductFilter) (d.List[d.ProductView], error) {
	f.Page = page(f.Page)
	if !pageValid(f.Page) || f.MinPrice != nil && f.MaxPrice != nil && f.MinPrice.GreaterThan(*f.MaxPrice) {
		return d.List[d.ProductView]{}, ErrValidation
	}
	f.IncludeDeleted = false
	r, e := s.repo.ListProducts(ctx, f)
	if e != nil {
		return d.List[d.ProductView]{}, e
	}
	out := d.List[d.ProductView]{Page: r.Page, Limit: r.Limit, Total: r.Total, HasMore: r.HasMore, Items: []d.ProductView{}}
	for _, p := range r.Items {
		v, e := s.productView(ctx, a, p)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	return out, nil
}
func priceValid(p decimal.Decimal) bool {
	return p.GreaterThan(decimal.Zero) && p.LessThanOrEqual(decimal.RequireFromString("9999999999.99")) && p.Equal(p.Round(2))
}
func (s *Service) categoriesValid(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return ErrValidation
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return ErrValidation
		}
		seen[id] = true
		if _, e := s.repo.GetCategory(ctx, id); e != nil {
			return e
		}
	}
	return nil
}
func (s *Service) CreateProduct(ctx context.Context, a Actor, c d.ProductCreate) (d.ProductView, error) {
	if e := require(a, m.RoleSeller, m.RoleAdmin); e != nil {
		return d.ProductView{}, e
	}
	if !textValid(c.Name, 200) || !nullableValid(c.Description, 5000) || !priceValid(c.Price) || c.StockQuantity < 0 || c.StockQuantity > 2147483647 {
		return d.ProductView{}, ErrValidation
	}
	sellerID := int64(0)
	if a.IsAdmin() {
		if c.SellerID == nil {
			return d.ProductView{}, ErrValidation
		}
		v, e := s.repo.GetSeller(ctx, *c.SellerID)
		if e != nil {
			return d.ProductView{}, e
		}
		sellerID = v.ID
	} else {
		if c.SellerID != nil {
			return d.ProductView{}, ErrValidation
		}
		v, e := s.repo.FindSellerByUser(ctx, a.UserID)
		if e != nil {
			return d.ProductView{}, e
		}
		sellerID = v.ID
	}
	if e := s.categoriesValid(ctx, c.CategoryIDs); e != nil {
		return d.ProductView{}, e
	}
	p, e := s.repo.InsertProduct(ctx, d.Product{Product: m.Product{SellerID: sellerID, Name: c.Name, Description: c.Description, Price: c.Price, StockQuantity: c.StockQuantity}, CategoryIDs: c.CategoryIDs})
	if e != nil {
		return d.ProductView{}, e
	}
	return s.productView(ctx, a, p)
}

// MatchProduct compares already parsed strong representation tags.
func MatchProduct(p d.ProductPrecondition, etag string) error {
	if len(p.Tags) == 0 {
		return ErrStaleProduct
	}
	for _, tag := range p.Tags {
		if tag == etag {
			return nil
		}
	}
	return ErrStaleProduct
}
func (s *Service) managedProduct(ctx context.Context, a Actor, id int64) (d.ProductView, error) {
	if e := require(a, m.RoleAdmin, m.RoleSeller); e != nil {
		return d.ProductView{}, e
	}
	v, e := s.getProduct(ctx, a, id)
	if e != nil {
		return v, e
	}
	if !v.Managed {
		return d.ProductView{}, ErrForbidden
	}
	return v, nil
}
func (s *Service) PatchProduct(ctx context.Context, a Actor, id int64, ifMatch d.ProductPrecondition, c d.ProductPatch) (d.ProductView, error) {
	v, e := s.managedProduct(ctx, a, id)
	if e != nil {
		return v, e
	}
	if e = MatchProduct(ifMatch, v.ETag); e != nil {
		return d.ProductView{}, e
	}
	if !c.Name.Set && !c.Description.Set && !c.Price.Set && !c.StockQuantity.Set && !c.CategoryIDs.Set || c.Name.Set && (c.Name.Null || !textValid(c.Name.Value, 200)) || c.Description.Set && !c.Description.Null && !nullableValid(&c.Description.Value, 5000) || c.Price.Set && (c.Price.Null || !priceValid(c.Price.Value)) || c.StockQuantity.Set && (c.StockQuantity.Null || c.StockQuantity.Value < 0 || c.StockQuantity.Value > 2147483647) || c.CategoryIDs.Null {
		return d.ProductView{}, ErrValidation
	}
	p := v.Product
	if c.Name.Set {
		p.Name = c.Name.Value
	}
	applyNullable(c.Description, &p.Description)
	if c.Price.Set {
		p.Price = c.Price.Value
	}
	if c.StockQuantity.Set {
		if c.StockQuantity.Value < p.ReservedQuantity {
			return d.ProductView{}, ErrStockBelowReserved
		}
		p.StockQuantity = c.StockQuantity.Value
	}
	if c.CategoryIDs.Set {
		if e = s.categoriesValid(ctx, c.CategoryIDs.Value); e != nil {
			return d.ProductView{}, e
		}
		p.CategoryIDs = c.CategoryIDs.Value
	}
	p, e = s.repo.SaveProduct(ctx, p, p.Revision)
	if e != nil {
		return d.ProductView{}, e
	}
	return s.productView(ctx, a, p)
}
func (s *Service) DeleteProduct(ctx context.Context, a Actor, id int64, ifMatch d.ProductPrecondition) error {
	v, e := s.managedProduct(ctx, a, id)
	if e != nil {
		return e
	}
	if e = MatchProduct(ifMatch, v.ETag); e != nil {
		return e
	}
	return s.repo.DeleteProduct(ctx, id, v.Product.Revision)
}
func (s *Service) ListProductPriceHistory(ctx context.Context, id int64, f d.HistoryFilter) (d.List[d.PriceHistory], error) {
	if _, e := s.getProduct(ctx, Actor{}, id); e != nil {
		return d.List[d.PriceHistory]{}, e
	}
	f.Page = page(f.Page)
	if !pageValid(f.Page) || f.From != nil && f.To != nil && !f.From.Before(*f.To) {
		return d.List[d.PriceHistory]{}, ErrValidation
	}
	return s.repo.ListProductPriceHistory(ctx, id, f)
}
