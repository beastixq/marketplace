package v2

import (
	"net/http"

	dto "github.com/beastixq/marketplace/internal/api/v2"
)

func (h *Handler) IssueToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	input, ok := decodeBody[dto.Credentials](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.IssueToken(ctx, input.Email, input.Password)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", publicPath(r, "/api/v2/tokens/current"))
	writeJSON(w, http.StatusCreated, dto.Token{AccessToken: result.AccessToken, TokenType: "Bearer", ExpiresAt: result.ExpiresAt})
}

func (h *Handler) RevokeCurrentToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	h.noContent(w, r, h.service.RevokeCurrentToken(ctx, claimsFromContext(r.Context())))
}
