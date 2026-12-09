package v2

import (
	"net/http"
	"strconv"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	model "github.com/beastixq/marketplace/internal/model/v2"
)

func (h *Handler) ListCurrentAddresses(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.ListCurrentAddresses(ctx, actor, pagination(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapAddress))
}

func (h *Handler) GetCurrentAddress(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "address_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetCurrentAddress(ctx, actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapAddress(result))
}

func (h *Handler) CreateCurrentAddress(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.AddressCreate](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.CreateCurrentAddress(ctx, actor, model.AddressCreate{City: input.City, Street: input.Street, House: input.House, ZipCode: input.ZipCode, IsDefault: input.IsDefault})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", publicPath(r, "/api/v2/users/me/addresses/"+strconv.FormatInt(result.ID, 10)))
	writeJSON(w, http.StatusCreated, mapAddress(result))
}

func (h *Handler) PatchCurrentAddress(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "address_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.AddressPatch](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.PatchCurrentAddress(ctx, actor, id, model.AddressPatch{City: field(input.City), Street: field(input.Street), House: field(input.House), ZipCode: field(input.ZipCode), IsDefault: field(input.IsDefault)})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapAddress(result))
}

func (h *Handler) DeleteCurrentAddress(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "address_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	h.noContent(w, r, h.service.DeleteCurrentAddress(ctx, actor, id))
}
