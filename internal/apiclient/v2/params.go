package v2

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Pagination omits zero values so the server applies its contract defaults.
type Pagination struct {
	Page  int
	Limit int
}
type ListUsersParams struct {
	Page   int
	Limit  int
	Search string
	Role   string
}
type ListCategoriesParams struct {
	Page   int
	Limit  int
	Search string
	Parent string
}
type ListProductsParams struct {
	Page         int
	Limit        int
	Name         string
	CategoryIDs  []int64
	SellerID     int64
	MinPrice     string
	MaxPrice     string
	SortingOrder string
}
type ListProductPriceHistoryParams struct {
	Page     int
	Limit    int
	DateFrom time.Time
	DateTo   time.Time
}
type ListProductReviewsParams = Pagination
type ListCurrentAddressesParams = Pagination
type ListOrdersParams struct {
	Page   int
	Limit  int
	Status string
}
type ListReviewsParams struct {
	Page      int
	Limit     int
	ProductID int64
}
type GetSellerStatisticsParams struct {
	DateFrom time.Time
	DateTo   time.Time
}
type GetOrderDynamicsReportParams struct {
	Page     int
	Limit    int
	DateFrom time.Time
	DateTo   time.Time
	Period   string
}
type GetCategorySalesReportParams struct {
	Page     int
	Limit    int
	DateFrom time.Time
	DateTo   time.Time
}

func pageQuery(page, limit int) url.Values {
	q := url.Values{}
	if page != 0 {
		q.Set("page", strconv.Itoa(page))
	}
	if limit != 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	return q
}
func set(q url.Values, k, v string) {
	if v != "" {
		q.Set(k, v)
	}
}
func dateQuery(q url.Values, from, to time.Time) {
	if !from.IsZero() {
		q.Set("date_from", from.Format(time.RFC3339Nano))
	}
	if !to.IsZero() {
		q.Set("date_to", to.Format(time.RFC3339Nano))
	}
}
func (p ListUsersParams) query() url.Values {
	q := pageQuery(p.Page, p.Limit)
	set(q, "search", p.Search)
	set(q, "role", p.Role)
	return q
}
func (p ListCategoriesParams) query() url.Values {
	q := pageQuery(p.Page, p.Limit)
	set(q, "search", p.Search)
	set(q, "parent", p.Parent)
	return q
}
func (p ListProductsParams) query() url.Values {
	q := pageQuery(p.Page, p.Limit)
	set(q, "name", p.Name)
	set(q, "min_price", p.MinPrice)
	set(q, "max_price", p.MaxPrice)
	set(q, "sorting_order", p.SortingOrder)
	if p.SellerID != 0 {
		q.Set("seller_id", strconv.FormatInt(p.SellerID, 10))
	}
	if len(p.CategoryIDs) > 0 {
		ids := make([]string, len(p.CategoryIDs))
		for i, id := range p.CategoryIDs {
			ids[i] = strconv.FormatInt(id, 10)
		}
		q.Set("category_ids", strings.Join(ids, ","))
	}
	return q
}
func (p Pagination) query() url.Values { return pageQuery(p.Page, p.Limit) }
func (p ListProductPriceHistoryParams) query() url.Values {
	q := pageQuery(p.Page, p.Limit)
	dateQuery(q, p.DateFrom, p.DateTo)
	return q
}
func (p ListOrdersParams) query() url.Values {
	q := pageQuery(p.Page, p.Limit)
	set(q, "status", p.Status)
	return q
}
func (p ListReviewsParams) query() url.Values {
	q := pageQuery(p.Page, p.Limit)
	if p.ProductID != 0 {
		q.Set("product_id", strconv.FormatInt(p.ProductID, 10))
	}
	return q
}
func (p GetSellerStatisticsParams) query() url.Values {
	q := url.Values{}
	dateQuery(q, p.DateFrom, p.DateTo)
	return q
}
func (p GetOrderDynamicsReportParams) query() url.Values {
	q := pageQuery(p.Page, p.Limit)
	dateQuery(q, p.DateFrom, p.DateTo)
	set(q, "period", p.Period)
	return q
}
func (p GetCategorySalesReportParams) query() url.Values {
	q := pageQuery(p.Page, p.Limit)
	dateQuery(q, p.DateFrom, p.DateTo)
	return q
}
