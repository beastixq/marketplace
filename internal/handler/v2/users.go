package v2

import (
	"net/http"
	"strconv"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	legacyModel "github.com/beastixq/marketplace/internal/model"
	model "github.com/beastixq/marketplace/internal/model/v2"
)

func (h *Handler) RegisterUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	input, ok := decodeBody[dto.UserRegistration](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.RegisterUser(ctx, model.UserRegistration{Email: input.Email, Password: input.Password, FullName: input.FullName, Phone: input.Phone, Role: legacyModel.UserRole(input.Role)})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", publicPath(r, "/api/v2/users/"+strconv.FormatInt(result.ID, 10)))
	writeJSON(w, http.StatusCreated, mapUser(result))
}

func (h *Handler) GetCurrentUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetCurrentUser(ctx, actor)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapUser(result))
}

func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "user_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	result, err := h.service.GetUser(ctx, actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapUser(result))
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	filter := model.UserFilter{Page: pagination(r), Search: r.URL.Query().Get("search")}
	if role := r.URL.Query().Get("role"); role != "" {
		r := legacyModel.UserRole(role)
		filter.Role = &r
	}
	result, err := h.service.ListUsers(ctx, actor, filter)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapPage(result, mapUser))
}

func (h *Handler) PatchUser(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "user_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.UserPatch](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.PatchUser(ctx, actor, id, model.UserPatch{Email: field(input.Email), FullName: field(input.FullName), Phone: field(input.Phone), Role: roleField(input.Role)})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapUser(result))
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := resourceID(w, r, "user_id")
	if !ok {
		return
	}
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	h.noContent(w, r, h.service.DeleteUser(ctx, actor, id))
}

func (h *Handler) ChangeCurrentPassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := actorFromContext(r.Context())
	input, ok := decodeBody[dto.PasswordPatch](h, w, r)
	if !ok {
		return
	}
	h.noContent(w, r, h.service.ChangeCurrentPassword(ctx, actor, input.CurrentPassword, input.NewPassword))
}
