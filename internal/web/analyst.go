package web

import (
	"net/http"
	"strconv"
	"time"

	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/beastixq/marketplace/internal/model"
)

// --- Analyst Dashboard ---

type analystReportFilter struct {
	DateFrom string
	DateTo   string
	Period   string
	Limit    string
}

func (wh *WebHandler) AnalystDashboard(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "analyst", "admin")
	if user == nil {
		return
	}

	stats, err := wh.api(r).GetPlatformReport(r.Context())
	if err != nil {
		apiError(w, err)
		return
	}
	filter, opts, errorMsg := parseAnalystReportOptions(r)
	var orderDynamics []api.OrderDynamicsPoint
	var salesByCategory []api.CategorySales
	from, to := time.Time{}, time.Time{}
	if opts.DateFrom != nil {
		from = *opts.DateFrom
	}
	if opts.DateTo != nil {
		to = *opts.DateTo
	}
	if errorMsg == "" {
		for page := 1; ; page++ {
			p, err := wh.api(r).GetOrderDynamicsReport(r.Context(), client.GetOrderDynamicsReportParams{Page: page, Limit: 100, DateFrom: from, DateTo: to, Period: string(opts.Period)})
			if err != nil {
				errorMsg = err.Error()
				break
			}
			orderDynamics = append(orderDynamics, p.Items...)
			if !p.HasMore {
				break
			}
		}
	}
	if errorMsg == "" {
		p, err := wh.api(r).GetCategorySalesReport(r.Context(), client.GetCategorySalesReportParams{Page: 1, Limit: opts.Limit, DateFrom: from, DateTo: to})
		if err != nil {
			errorMsg = err.Error()
		} else {
			salesByCategory = p.Items
		}
	}

	wh.render(w, "analyst", map[string]any{
		"User":            user,
		"Stats":           stats,
		"Filter":          filter,
		"OrderDynamics":   orderDynamics,
		"SalesByCategory": salesByCategory,
		"Error":           errorMsg,
	})
}

func parseAnalystReportOptions(r *http.Request) (analystReportFilter, model.ReportOptions, string) {
	q := r.URL.Query()
	filter := analystReportFilter{
		DateFrom: q.Get("date_from"),
		DateTo:   q.Get("date_to"),
		Period:   q.Get("period"),
		Limit:    q.Get("limit"),
	}
	if filter.Period == "" {
		filter.Period = string(model.ReportPeriodDay)
	}
	if filter.Limit == "" {
		filter.Limit = "10"
	}

	opts := model.ReportOptions{
		Period: model.ReportPeriod(filter.Period),
	}

	if filter.DateFrom != "" {
		dateFrom, err := time.ParseInLocation("2006-01-02", filter.DateFrom, time.Local)
		if err != nil {
			return filter, model.ReportOptions{}, "Invalid start date"
		}
		opts.DateFrom = &dateFrom
	}
	if filter.DateTo != "" {
		dateTo, err := time.ParseInLocation("2006-01-02", filter.DateTo, time.Local)
		if err != nil {
			return filter, model.ReportOptions{}, "Invalid end date"
		}
		dateTo = dateTo.AddDate(0, 0, 1)
		opts.DateTo = &dateTo
	}
	if filter.Limit != "" {
		limit, err := strconv.Atoi(filter.Limit)
		if err != nil || limit < 1 || limit > 50 {
			return filter, model.ReportOptions{}, "Category limit must be between 1 and 50"
		}
		opts.Limit = limit
	}

	return filter, opts, ""
}
