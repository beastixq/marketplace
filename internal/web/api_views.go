package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/beastixq/marketplace/internal/model"
	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"
)

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
func nullableField(s string) api.Field[string] {
	if s == "" {
		return api.Clear[string]()
	}
	return api.Set(s)
}
func (wh *WebHandler) redirectMessage(w http.ResponseWriter, r *http.Request, path, key, msg string) {
	http.Redirect(w, r, wh.webPath(path)+"?"+url.Values{key: []string{msg}}.Encode(), http.StatusSeeOther)
}
func apiError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	var p *client.Error
	if errors.As(err, &p) {
		status = p.Status
	}
	http.Error(w, err.Error(), status)
}
func routeID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}
func pageNumber(r *http.Request) int {
	p, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if p < 1 {
		return 1
	}
	return p
}
func money(s string) decimal.Decimal { v, _ := decimal.NewFromString(s); return v }
func rating(v *float64) *float32 {
	if v == nil {
		return nil
	}
	f := float32(*v)
	return &f
}

// The models below retain the established template shapes. Every value comes
// from the HTTP contract; no persistence lookup or business decision is made here.
type productView struct {
	model.Product
	CategoryIDs []int64
	ETag        string
	Managed     bool
	available   int
}

func (p productView) AvailableQuantity() int { return p.available }

func productModel(p api.ProductRead) productView {
	v := productView{Product: model.Product{ID: p.ID, SellerID: p.SellerID, Name: p.Name, Description: p.Description, Price: money(p.Price), StockQuantity: int(p.AvailableQuantity), Rating: rating(p.Rating), CreatedAt: p.CreatedAt}, CategoryIDs: p.CategoryIDs, Managed: p.StockQuantity != nil, available: int(p.AvailableQuantity)}
	if p.StockQuantity != nil {
		v.StockQuantity = int(*p.StockQuantity)
	}
	if p.ReservedQuantity != nil {
		v.ReservedQuantity = int(*p.ReservedQuantity)
	}
	return v
}
func categoryModel(c api.Category) model.Category {
	return model.Category{ID: c.ID, ParentID: c.ParentID, Name: c.Name, Description: c.Description}
}
func sellerModel(s api.Seller) model.Seller {
	return model.Seller{ID: s.ID, CompanyName: s.CompanyName, Description: s.Description, Rating: rating(s.Rating), CreatedAt: s.CreatedAt}
}
func reviewModel(v api.Review) model.Review {
	return model.Review{ID: v.ID, UserID: v.AuthorID, ProductID: v.ProductID, Rating: int8(v.Rating), Comment: v.Comment, CreatedAt: v.CreatedAt}
}
func statsModel(s api.SellerStatistics) model.SellerStats {
	v := model.SellerStats{TotalOrders: s.TotalOrders, TotalRevenue: money(s.TotalRevenue), AvgOrderValue: money(s.AvgOrderValue)}
	if s.TopProductName != nil {
		v.TopProductName = *s.TopProductName
	}
	return v
}

func (wh *WebHandler) categories(r *http.Request, opts model.CategoryListOptions) ([]model.Category, bool, error) {
	limit := opts.Pagination.Limit
	if limit < 1 {
		limit = 20
	}
	page := opts.Pagination.Page
	if page < 1 {
		page = 1
	}
	parent := ""
	if opts.OnlyRoot {
		parent = "root"
	} else if opts.ParentID != nil {
		parent = strconv.FormatInt(*opts.ParentID, 10)
	}
	params := client.ListCategoriesParams{Page: page, Limit: min(limit, 100), Parent: parent}
	if opts.Search != nil {
		params.Search = *opts.Search
	}
	var out []model.Category
	for {
		p, err := wh.api(r).ListCategories(r.Context(), params)
		if err != nil {
			return nil, false, err
		}
		for _, v := range p.Items {
			out = append(out, categoryModel(v))
		}
		if !p.HasMore || len(out) >= limit {
			return out, p.HasMore, nil
		}
		params.Page++
	}
}
func (wh *WebHandler) productCategories(r *http.Request, ids []int64) []model.Category {
	out := make([]model.Category, 0, len(ids))
	for _, id := range ids {
		c, err := wh.api(r).GetCategory(r.Context(), id)
		if err == nil {
			out = append(out, categoryModel(*c))
		} else {
			out = append(out, model.Category{ID: id, Name: fmt.Sprintf("Category #%d", id)})
		}
	}
	return out
}

func isAPIError(err error, status int, out **client.Error) bool {
	return errors.As(err, out) && (*out).Status == status
}
