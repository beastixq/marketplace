package v2

import (
	"net/http"
	"strconv"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	model "github.com/beastixq/marketplace/internal/model/v2"
)

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	values := r.URL.Query()
	filter := model.CategoryFilter{Page: pagination(r), Search: values.Get("search")}
	if parent := values.Get("parent"); parent != "" {
		if parent == "root" {
			filter.Root = true
		} else {
			result, _ := strconv.ParseInt(parent, 10, 64)
			filter.ParentID = &result
		}
	}
	result, err := h.service.ListCategories(ctx, filter)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapCategory))
}

func (h *Handler) GetCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "category_id")
	if !ok {
		return
	}
	ctx := r.Context()
	result, err := h.service.GetCategory(ctx, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapCategory(result))
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.CategoryCreate](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.CreateCategory(ctx, actor, model.CategoryCreate{Name: input.Name, ParentID: input.ParentID, Description: input.Description})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", publicPath(r, "/api/v2/categories/"+strconv.FormatInt(result.ID, 10)))
	writeJSON(w, http.StatusCreated, mapCategory(result))
}

func (h *Handler) PatchCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "category_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.CategoryPatch](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.PatchCategory(ctx, actor, id, model.CategoryPatch{Name: field(input.Name), ParentID: field(input.ParentID), Description: field(input.Description)})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapCategory(result))
}

func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "category_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	h.noContent(w, r, h.service.DeleteCategory(ctx, actor, id))
}
