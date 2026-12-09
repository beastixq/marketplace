package v2

import (
	"net/http"
	"strconv"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	model "github.com/beastixq/marketplace/internal/model/v2"
)

func (h *Handler) ListProductReviews(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "product_id")
	if !ok {
		return
	}
	ctx := r.Context()
	result, err := h.service.ListProductReviews(ctx, id, pagination(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapReview))
}

func (h *Handler) GetProductReviewEligibility(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "product_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetProductReviewEligibility(ctx, actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, dto.ReviewEligibility{CanReview: result})
}

func (h *Handler) CreateProductReview(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "product_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.ReviewCreate](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.CreateProductReview(ctx, actor, id, model.ReviewCreate{Rating: int8(input.Rating), Comment: input.Comment})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", publicPath(r, "/api/v2/reviews/"+strconv.FormatInt(result.ID, 10)))
	writeJSON(w, http.StatusCreated, mapReview(result))
}

func (h *Handler) ListReviews(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	values := r.URL.Query()
	filter := model.ReviewFilter{Page: pagination(r)}
	if raw := values.Get("product_id"); raw != "" {
		i, _ := strconv.ParseInt(raw, 10, 64)
		filter.ProductID = &i
	}
	result, err := h.service.ListReviews(ctx, actor, filter)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapReview))
}

func (h *Handler) GetReview(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "review_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetReview(ctx, actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapReview(result))
}

func (h *Handler) PatchReview(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "review_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.ReviewPatch](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.PatchReview(ctx, actor, id, model.ReviewPatch{Rating: ratingField(input.Rating), Comment: field(input.Comment)})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapReview(result))
}

func (h *Handler) DeleteReview(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "review_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	h.noContent(w, r, h.service.DeleteReview(ctx, actor, id))
}
