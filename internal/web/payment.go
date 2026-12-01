package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	api "github.com/beastixq/marketplace/internal/api/v2"
)

type mockPaymentPayload = api.MockBankResult

func decodeMockPaymentToken(token string) (mockPaymentPayload, error) {
	raw, err := base64.URLEncoding.DecodeString(token)
	if err != nil {
		return mockPaymentPayload{}, err
	}
	var payload mockPaymentPayload
	if err = json.Unmarshal(raw, &payload); err != nil {
		return mockPaymentPayload{}, err
	}
	return payload, nil
}

func encodeMockPaymentToken(payload mockPaymentPayload) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(raw), nil
}

func (wh *WebHandler) MockBankPaymentPage(w http.ResponseWriter, r *http.Request) {
	user, sessionErr := wh.userFromCookie(r)
	if sessionErr != nil {
		apiError(w, sessionErr)
		return
	}
	token := r.URL.Query().Get("token")
	payload, err := decodeMockPaymentToken(token)
	if token == "" || err != nil {
		wh.render(w, "payment", map[string]any{
			"User":  user,
			"Error": "Invalid payment token",
		})
		return
	}

	wh.render(w, "payment", map[string]any{
		"User":    user,
		"Token":   token,
		"OrderID": payload.OrderID,
		"Amount":  payload.Amount,
	})
}

func (wh *WebHandler) MockBankPaymentSubmit(w http.ResponseWriter, r *http.Request) {
	token := r.FormValue("token")
	payload, err := decodeMockPaymentToken(token)
	if err != nil {
		redirectURL := wh.webPath("/orders") + "?payment=failed&payment_error=" + url.QueryEscape("Invalid payment token")
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
		return
	}

	orderURL := wh.webPath(fmt.Sprintf("/orders/%d", payload.OrderID))
	if r.FormValue("result") == "declined" {
		payload.Success = false
		token, err = encodeMockPaymentToken(payload)
		if err != nil {
			http.Redirect(w, r, orderURL+"?payment=failed&payment_error="+url.QueryEscape(err.Error()), http.StatusSeeOther)
			return
		}
	}

	if err = wh.api(r).ProcessMockBankCallback(r.Context(), api.PaymentCallback{Token: token}); err != nil {
		http.Redirect(w, r, orderURL+"?payment=failed&payment_error="+url.QueryEscape(err.Error()), http.StatusSeeOther)
		return
	}
	order, err := wh.api(r).GetOrder(r.Context(), payload.OrderID)
	if err != nil {
		http.Redirect(w, r, orderURL+"?payment_error="+url.QueryEscape("Callback accepted; failed to read order: "+err.Error()), http.StatusSeeOther)
		return
	}
	result := "failed"
	if order.Status == "paid" || order.Status == "shipped" || order.Status == "delivered" {
		result = "success"
	}
	http.Redirect(w, r, orderURL+"?payment="+result, http.StatusSeeOther)
}
