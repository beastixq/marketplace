package v2

import (
	"net/http"
	"strconv"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	model "github.com/beastixq/marketplace/internal/model/v2"
)

func (h *Handler) CreateSellerProfile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.SellerCreate](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.CreateSellerProfile(ctx, actor, model.SellerCreate{CompanyName: input.CompanyName, Description: input.Description})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", publicPath(r, "/api/v2/sellers/"+strconv.FormatInt(result.ID, 10)))
	writeJSON(w, http.StatusCreated, mapSeller(result))
}

func (h *Handler) GetCurrentSeller(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetCurrentSeller(ctx, actor)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapSeller(result))
}

func (h *Handler) GetSeller(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "seller_id")
	if !ok {
		return
	}
	ctx := r.Context()
	result, err := h.service.GetSeller(ctx, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapSeller(result))
}

func (h *Handler) PatchSeller(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "seller_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.SellerPatch](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.PatchSeller(ctx, actor, id, model.SellerPatch{CompanyName: field(input.CompanyName), Description: field(input.Description)})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapSeller(result))
}

func (h *Handler) DeleteSeller(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "seller_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	h.noContent(w, r, h.service.DeleteSeller(ctx, actor, id))
}

func (h *Handler) GetSellerStatistics(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "seller_id")
	if !ok {
		return
	}
	dates, ok := dateRange(w, r)
	if !ok {
		return
	}
	result, err := h.service.GetSellerStatistics(r.Context(), actorFromContext(r.Context()), id, dates)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapStats(result))
}
