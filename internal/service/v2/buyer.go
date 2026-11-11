package v2

import (
	"context"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
)

func (s *Service) ListCurrentAddresses(ctx context.Context, a Actor, p d.Page) (d.List[d.Address], error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return d.List[d.Address]{}, e
	}
	p = page(p)
	if !pageValid(p) {
		return d.List[d.Address]{}, ErrValidation
	}
	return s.repo.ListAddresses(ctx, a.UserID, p)
}
func (s *Service) GetCurrentAddress(ctx context.Context, a Actor, id int64) (d.Address, error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return d.Address{}, e
	}
	v, e := s.repo.GetAddress(ctx, id)
	if e != nil {
		return v, e
	}
	if v.UserID != a.UserID {
		return d.Address{}, ErrForbidden
	}
	return v, nil
}
func validAddress(c d.AddressCreate) bool {
	return textValid(c.City, 100) && textValid(c.Street, 100) && textValid(c.House, 20) && textValid(c.ZipCode, 20)
}
func (s *Service) CreateCurrentAddress(ctx context.Context, a Actor, c d.AddressCreate) (d.Address, error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return d.Address{}, e
	}
	if !validAddress(c) {
		return d.Address{}, ErrValidation
	}
	return s.repo.InsertAddress(ctx, d.Address{UserID: a.UserID, City: c.City, Street: c.Street, House: c.House, ZipCode: c.ZipCode, IsDefault: c.IsDefault})
}
func (s *Service) PatchCurrentAddress(ctx context.Context, a Actor, id int64, p d.AddressPatch) (d.Address, error) {
	v, e := s.GetCurrentAddress(ctx, a, id)
	if e != nil {
		return v, e
	}
	if !p.City.Set && !p.Street.Set && !p.House.Set && !p.ZipCode.Set && !p.IsDefault.Set || p.City.Null || p.Street.Null || p.House.Null || p.ZipCode.Null || p.IsDefault.Null {
		return d.Address{}, ErrValidation
	}
	if p.City.Set {
		if !textValid(p.City.Value, 100) {
			return d.Address{}, ErrValidation
		}
		v.City = p.City.Value
	}
	if p.Street.Set {
		if !textValid(p.Street.Value, 100) {
			return d.Address{}, ErrValidation
		}
		v.Street = p.Street.Value
	}
	if p.House.Set {
		if !textValid(p.House.Value, 20) {
			return d.Address{}, ErrValidation
		}
		v.House = p.House.Value
	}
	if p.ZipCode.Set {
		if !textValid(p.ZipCode.Value, 20) {
			return d.Address{}, ErrValidation
		}
		v.ZipCode = p.ZipCode.Value
	}
	if p.IsDefault.Set {
		v.IsDefault = p.IsDefault.Value
	}
	return s.repo.SaveAddress(ctx, v)
}
func (s *Service) DeleteCurrentAddress(ctx context.Context, a Actor, id int64) error {
	if _, e := s.GetCurrentAddress(ctx, a, id); e != nil {
		return e
	}
	return s.repo.DeleteAddress(ctx, id)
}
func (s *Service) ListProductReviews(ctx context.Context, id int64, p d.Page) (d.List[d.Review], error) {
	if _, e := s.getProduct(ctx, Actor{}, id); e != nil {
		return d.List[d.Review]{}, e
	}
	p = page(p)
	if !pageValid(p) {
		return d.List[d.Review]{}, ErrValidation
	}
	return s.repo.ListReviews(ctx, d.ReviewFilter{Page: p, ProductID: ptr(id)})
}
func (s *Service) GetProductReviewEligibility(ctx context.Context, a Actor, id int64) (bool, error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return false, e
	}
	if _, e := s.getProduct(ctx, a, id); e != nil {
		return false, e
	}
	r, e := s.repo.ListReviews(ctx, d.ReviewFilter{Page: d.Page{Page: 1, Limit: 1}, ProductID: ptr(id), UserID: ptr(a.UserID)})
	if e != nil {
		return false, e
	}
	if len(r.Items) > 0 {
		return false, nil
	}
	return s.repo.HasDeliveredPurchase(ctx, a.UserID, id)
}
func (s *Service) CreateProductReview(ctx context.Context, a Actor, id int64, c d.ReviewCreate) (d.Review, error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return d.Review{}, e
	}
	if c.Rating < 1 || c.Rating > 5 || !nullableValid(c.Comment, 5000) {
		return d.Review{}, ErrValidation
	}
	if _, e := s.getProduct(ctx, a, id); e != nil {
		return d.Review{}, e
	}
	r, e := s.repo.ListReviews(ctx, d.ReviewFilter{Page: d.Page{Page: 1, Limit: 1}, ProductID: ptr(id), UserID: ptr(a.UserID)})
	if e != nil {
		return d.Review{}, e
	}
	if len(r.Items) > 0 {
		return d.Review{}, ErrReviewAlreadyExists
	}
	ok, e := s.repo.HasDeliveredPurchase(ctx, a.UserID, id)
	if e != nil {
		return d.Review{}, e
	}
	if !ok {
		return d.Review{}, ErrReviewPurchaseRequired
	}
	return s.repo.InsertReview(ctx, d.Review{Review: m.Review{UserID: a.UserID, ProductID: id, Rating: c.Rating, Comment: c.Comment}})
}
func (s *Service) ListReviews(ctx context.Context, a Actor, f d.ReviewFilter) (d.List[d.Review], error) {
	if e := require(a, m.RoleBuyer, m.RoleAdmin); e != nil {
		return d.List[d.Review]{}, e
	}
	f.Page = page(f.Page)
	if !pageValid(f.Page) {
		return d.List[d.Review]{}, ErrValidation
	}
	f.UserID = nil
	if !a.IsAdmin() {
		f.UserID = ptr(a.UserID)
	}
	return s.repo.ListReviews(ctx, f)
}
func (s *Service) GetReview(ctx context.Context, a Actor, id int64) (d.Review, error) {
	if e := require(a, m.RoleBuyer, m.RoleAdmin); e != nil {
		return d.Review{}, e
	}
	r, e := s.repo.GetReview(ctx, id)
	if e != nil {
		return r, e
	}
	if e = owner(a, r.UserID); e != nil {
		return d.Review{}, e
	}
	return r, nil
}
func (s *Service) PatchReview(ctx context.Context, a Actor, id int64, p d.ReviewPatch) (d.Review, error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return d.Review{}, e
	}
	r, e := s.GetReview(ctx, a, id)
	if e != nil {
		return r, e
	}
	if !p.Rating.Set && !p.Comment.Set || p.Rating.Set && (p.Rating.Null || p.Rating.Value < 1 || p.Rating.Value > 5) || p.Comment.Set && !p.Comment.Null && !nullableValid(&p.Comment.Value, 5000) {
		return d.Review{}, ErrValidation
	}
	if p.Rating.Set {
		r.Rating = p.Rating.Value
	}
	applyNullable(p.Comment, &r.Comment)
	return s.repo.SaveReview(ctx, r)
}
func (s *Service) DeleteReview(ctx context.Context, a Actor, id int64) error {
	if _, e := s.GetReview(ctx, a, id); e != nil {
		return e
	}
	return s.repo.DeleteReview(ctx, id)
}
func (s *Service) GetSellerStatistics(ctx context.Context, a Actor, id int64, r d.DateRange) (d.SellerStatistics, error) {
	if e := require(a, m.RoleSeller, m.RoleAdmin, m.RoleAnalyst); e != nil {
		return d.SellerStatistics{}, e
	}
	if !r.From.Before(r.To) {
		return d.SellerStatistics{}, ErrValidation
	}
	v, e := s.repo.GetSeller(ctx, id)
	if e != nil {
		return d.SellerStatistics{}, e
	}
	if a.Role == m.RoleSeller && v.UserID != a.UserID {
		return d.SellerStatistics{}, ErrForbidden
	}
	out, e := s.repo.SellerStatistics(ctx, id, r)
	out.AvgOrderValue = out.AvgOrderValue.Round(2)
	return out, e
}
func (s *Service) GetPlatformReport(ctx context.Context, a Actor) (d.PlatformReport, error) {
	if e := require(a, m.RoleAdmin, m.RoleAnalyst); e != nil {
		return d.PlatformReport{}, e
	}
	return s.repo.PlatformReport(ctx)
}
func reportValid(f d.ReportFilter) bool {
	return pageValid(f.Page) && f.From.Before(f.To) && (f.Period == m.ReportPeriodDay || f.Period == m.ReportPeriodWeek || f.Period == m.ReportPeriodMonth)
}
func (s *Service) GetOrderDynamicsReport(ctx context.Context, a Actor, f d.ReportFilter) (d.List[d.DynamicsPoint], error) {
	if e := require(a, m.RoleAdmin, m.RoleAnalyst); e != nil {
		return d.List[d.DynamicsPoint]{}, e
	}
	f.Page = page(f.Page)
	if f.Period == "" {
		f.Period = m.ReportPeriodDay
	}
	if !reportValid(f) {
		return d.List[d.DynamicsPoint]{}, ErrValidation
	}
	f.From = f.From.UTC()
	f.To = f.To.UTC()
	return s.repo.OrderDynamics(ctx, f)
}
func (s *Service) GetCategorySalesReport(ctx context.Context, a Actor, f d.ReportFilter) (d.List[d.CategorySales], error) {
	if e := require(a, m.RoleAdmin, m.RoleAnalyst); e != nil {
		return d.List[d.CategorySales]{}, e
	}
	f.Page = page(f.Page)
	if f.Period == "" {
		f.Period = m.ReportPeriodDay
	}
	if !reportValid(f) {
		return d.List[d.CategorySales]{}, ErrValidation
	}
	return s.repo.CategorySales(ctx, f)
}
