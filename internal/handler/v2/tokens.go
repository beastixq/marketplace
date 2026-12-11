package v2

import (
	"net/http"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	d "github.com/beastixq/marketplace/internal/model/v2"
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
	if result.ChallengeID != "" {
		writeJSON(w, http.StatusAccepted, dto.AuthChallenge{ChallengeID: result.ChallengeID, ExpiresAt: result.ExpiresAt})
		return
	}
	writeToken(w, r, result)
}

func writeToken(w http.ResponseWriter, r *http.Request, result d.Token) {
	w.Header().Set("Location", publicPath(r, "/api/v2/tokens/current"))
	writeJSON(w, http.StatusCreated, dto.Token{AccessToken: result.AccessToken, TokenType: "Bearer", ExpiresAt: result.ExpiresAt})
}

func (h *Handler) ConfirmToken(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeBody[dto.ChallengeConfirmation](h, w, r)
	if !ok {
		return
	}
	result, err := h.service.ConfirmToken(r.Context(), input.ChallengeID, input.Code)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeToken(w, r, result)
}

func (h *Handler) RequestAccountRecovery(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeBody[dto.AccountRecoveryRequest](h, w, r)
	if !ok {
		return
	}
	if err := h.service.RequestAccountRecovery(r.Context(), input.Email); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) ConfirmAccountRecovery(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeBody[dto.AccountRecoveryConfirmation](h, w, r)
	if !ok {
		return
	}
	h.noContent(w, r, h.service.ConfirmAccountRecovery(r.Context(), input.Email, input.Code))
}

func (h *Handler) RevokeCurrentToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	h.noContent(w, r, h.service.RevokeCurrentToken(ctx, claimsFromContext(r.Context())))
}
