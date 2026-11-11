package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/beastixq/marketplace/internal/model"
)

// --- Catalog ---

type catalogData struct {
	Products         []productView
	Categories       []model.Category
	FilterName       string
	MinPrice         string
	MaxPrice         string
	SelectedCategory string
	SortingOrder     string
	Page             int
	TotalPages       int
	Error            string
	User             *userInfo
}

func (cd catalogData) PaginationURL(page int) string {
	v := url.Values{}
	if cd.FilterName != "" {
		v.Set("filter_name", cd.FilterName)
	}
	if cd.MinPrice != "" {
		v.Set("min_price", cd.MinPrice)
	}
	if cd.MaxPrice != "" {
		v.Set("max_price", cd.MaxPrice)
	}
	if cd.SelectedCategory != "" {
		v.Set("category", cd.SelectedCategory)
	}
	if cd.SortingOrder != "" {
		v.Set("sorting_order", cd.SortingOrder)
	}
	v.Set("page", strconv.Itoa(page))
	return "/?" + v.Encode()
}

func (cd catalogData) PageRange() []int {
	pages := make([]int, 0, cd.TotalPages)
	for i := 1; i <= cd.TotalPages; i++ {
		pages = append(pages, i)
	}
	return pages
}

func (wh *WebHandler) Catalog(w http.ResponseWriter, r *http.Request) {
	user, sessionErr := wh.userFromCookie(r)
	if sessionErr != nil {
		apiError(w, sessionErr)
		return
	}

	q := r.URL.Query()
	page := pageNumber(r)
	params := client.ListProductsParams{Page: page, Limit: 12, Name: q.Get("filter_name"), MinPrice: q.Get("min_price"), MaxPrice: q.Get("max_price"), SortingOrder: q.Get("sorting_order")}
	if raw := q.Get("category"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			http.Error(w, "Invalid category", http.StatusBadRequest)
			return
		}
		params.CategoryIDs = []int64{id}
	}
	p, err := wh.api(r).ListProducts(r.Context(), params)
	if err != nil {
		apiError(w, err)
		return
	}
	products := make([]productView, 0, len(p.Items))
	for _, v := range p.Items {
		products = append(products, productModel(v))
	}
	categories, _, err := wh.categories(r, model.CategoryListOptions{Pagination: model.PaginationOpts{Page: 1, Limit: categorySelectPageSize}})
	if err != nil {
		apiError(w, err)
		return
	}
	totalPages := page
	if p.HasMore {
		totalPages++
	}
	wh.render(w, "catalog", catalogData{Products: products, Categories: categories, FilterName: params.Name, MinPrice: params.MinPrice, MaxPrice: params.MaxPrice, SelectedCategory: q.Get("category"), SortingOrder: params.SortingOrder, Page: page, TotalPages: totalPages, User: user, Error: q.Get("error")})
}
func (wh *WebHandler) ProductDetail(w http.ResponseWriter, r *http.Request) {
	user, sessionErr := wh.userFromCookie(r)
	if sessionErr != nil {
		apiError(w, sessionErr)
		return
	}

	id, ok := routeID(w, r)
	if !ok {
		return
	}
	response, err := wh.api(r).GetProduct(r.Context(), id)
	if err != nil {
		apiError(w, err)
		return
	}
	product := productModel(response.Product)
	product.ETag = response.ETag
	dateTo := time.Now()
	rangeParam := r.URL.Query().Get("range")
	if rangeParam == "" {
		rangeParam = "3m"
	}
	dateFrom := dateTo.AddDate(0, -3, 0)
	switch rangeParam {
	case "1w":
		dateFrom = dateTo.AddDate(0, 0, -7)
	case "1m":
		dateFrom = dateTo.AddDate(0, -1, 0)
	case "6m":
		dateFrom = dateTo.AddDate(0, -6, 0)
	case "1y":
		dateFrom = dateTo.AddDate(-1, 0, 0)
	case "all":
		dateFrom = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	var priceHistory []model.ProductPriceHistory
	for page := 1; ; page++ {
		history, err := wh.api(r).ListProductPriceHistory(r.Context(), id, client.ListProductPriceHistoryParams{Page: page, Limit: 100, DateFrom: dateFrom, DateTo: dateTo})
		if err != nil {
			apiError(w, err)
			return
		}
		for _, v := range history.Items {
			priceHistory = append(priceHistory, model.ProductPriceHistory{ID: v.ID, ProductID: id, OldPrice: money(v.OldPrice), NewPrice: money(v.NewPrice), ChangedAt: v.ChangedAt})
		}
		if !history.HasMore {
			break
		}
	}

	reviewsPage, err := wh.api(r).ListProductReviews(r.Context(), id, client.ListProductReviewsParams{Page: 1, Limit: 50})
	if err != nil {
		apiError(w, err)
		return
	}
	reviews := make([]model.Review, 0, len(reviewsPage.Items))
	reviewNames := make(map[int64]string)
	for _, v := range reviewsPage.Items {
		reviews = append(reviews, reviewModel(v))
		reviewNames[v.AuthorID] = v.AuthorName
	}
	var currentReview *model.Review
	canReview := false
	if user != nil && user.Role == "buyer" {
		own, err := wh.api(r).ListReviews(r.Context(), client.ListReviewsParams{Page: 1, Limit: 1, ProductID: id})
		if err != nil {
			apiError(w, err)
			return
		}
		if len(own.Items) > 0 {
			v := reviewModel(own.Items[0])
			currentReview = &v
		}
		eligibility, err := wh.api(r).GetProductReviewEligibility(r.Context(), id)
		if err != nil {
			apiError(w, err)
			return
		}
		canReview = eligibility.CanReview
	}
	categories := wh.productCategories(r, product.CategoryIDs)
	var picker categoryPickerData
	if user != nil && user.Role == "admin" {
		picker = wh.categoryPickerData(r, fmt.Sprintf("/products/%d", id), categories)
	}
	seller, err := wh.api(r).GetSeller(r.Context(), product.SellerID)
	if err != nil {
		apiError(w, err)
		return
	}
	wh.render(w, "product", map[string]any{"Product": product, "ETag": product.ETag, "Seller": sellerModel(*seller), "PriceHistory": priceHistory, "PriceRange": rangeParam, "Reviews": reviews, "ReviewUserNames": reviewNames, "CurrentUserReview": currentReview, "CanReview": canReview, "ProductCategories": categories, "CategoryPicker": picker, "User": user, "Notice": r.URL.Query().Get("notice"), "ReviewError": r.URL.Query().Get("review_error"), "CategoryError": r.URL.Query().Get("category_error")})
}

type categoriesPageData struct {
	Categories, ParentCategories []model.Category
	User                         *userInfo
	Filter                       categoryFilter
	HasMore                      bool
	Error                        string
}

func (d categoriesPageData) PageURL(page int) string {
	return d.Filter.paginationURL("/categories", page)
}
func (wh *WebHandler) Categories(w http.ResponseWriter, r *http.Request) {
	user, sessionErr := wh.userFromCookie(r)
	if sessionErr != nil {
		apiError(w, sessionErr)
		return
	}

	filter := parseCategoryFilter(r)
	opts, msg := filter.listOptions(publicCategoryPageSize)
	var categories []model.Category
	var more bool
	if msg == "" {
		var err error
		categories, more, err = wh.categories(r, opts)
		if err != nil {
			msg = err.Error()
		}
	}
	parents, _, err := wh.categories(r, model.CategoryListOptions{Pagination: model.PaginationOpts{Page: 1, Limit: categorySelectPageSize}, OnlyRoot: true})
	if err != nil {
		msg = err.Error()
	}
	wh.render(w, "categories", categoriesPageData{Categories: categories, ParentCategories: parents, User: user, Filter: filter, HasMore: more, Error: msg})
}
func (wh *WebHandler) SellerProfile(w http.ResponseWriter, r *http.Request) {
	user, sessionErr := wh.userFromCookie(r)
	if sessionErr != nil {
		apiError(w, sessionErr)
		return
	}

	id, ok := routeID(w, r)
	if !ok {
		return
	}
	seller, err := wh.api(r).GetSeller(r.Context(), id)
	if err != nil {
		apiError(w, err)
		return
	}
	products, err := wh.api(r).ListProducts(r.Context(), client.ListProductsParams{Page: pageNumber(r), Limit: 100, SellerID: id})
	if err != nil {
		apiError(w, err)
		return
	}
	var views []productView
	for _, v := range products.Items {
		views = append(views, productModel(v))
	}
	var stats *model.SellerStats
	// The backend alone decides whether statistics are available to this actor.
	if user != nil && (user.Role == "admin" || user.Role == "analyst" || user.Role == "seller") {
		s, err := wh.api(r).GetSellerStatistics(r.Context(), id, client.GetSellerStatisticsParams{DateFrom: time.Now().AddDate(-1, 0, 0), DateTo: time.Now()})
		if err == nil {
			v := statsModel(*s)
			stats = &v
		}
	}
	wh.render(w, "seller-profile", map[string]any{"Seller": sellerModel(*seller), "Products": views, "Stats": stats, "User": user, "Page": products.Page, "HasMore": products.HasMore})
}
