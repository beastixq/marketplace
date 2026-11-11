package v2

import (
	"net/http"
	"time"

	legacyModel "github.com/beastixq/marketplace/internal/model"
	model "github.com/beastixq/marketplace/internal/model/v2"
)

func (h *Handler) GetPlatformReport(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.GetPlatformReport(r.Context(), actorFromContext(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPlatform(result))
}

func (h *Handler) GetOrderDynamicsReport(w http.ResponseWriter, r *http.Request) {
	filter, ok := reportFilter(w, r)
	if !ok {
		return
	}
	result, err := h.service.GetOrderDynamicsReport(r.Context(), actorFromContext(r.Context()), filter)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapDynamics))
}

func (h *Handler) GetCategorySalesReport(w http.ResponseWriter, r *http.Request) {
	filter, ok := reportFilter(w, r)
	if !ok {
		return
	}
	result, err := h.service.GetCategorySalesReport(r.Context(), actorFromContext(r.Context()), filter)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapSales))
}

func dateRange(w http.ResponseWriter, r *http.Request) (model.DateRange, bool) {
	values := r.URL.Query()
	from, fromErr := time.Parse(time.RFC3339, values.Get("date_from"))
	to, toErr := time.Parse(time.RFC3339, values.Get("date_to"))
	if fromErr != nil || toErr != nil || !from.Before(to) {
		problem(w, r, http.StatusBadRequest, "invalid_request", "date_from must precede date_to")
		return model.DateRange{}, false
	}
	return model.DateRange{From: from, To: to}, true
}

func reportFilter(w http.ResponseWriter, r *http.Request) (model.ReportFilter, bool) {
	dates, ok := dateRange(w, r)
	if !ok {
		return model.ReportFilter{}, false
	}
	period := legacyModel.ReportPeriod(r.URL.Query().Get("period"))
	if period == "" {
		period = legacyModel.ReportPeriodDay
	}
	return model.ReportFilter{Page: pagination(r), DateRange: dates, Period: period}, true
}
