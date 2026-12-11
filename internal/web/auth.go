package web

import (
	"errors"
	"net/http"

	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

func signInError(err error) string {
	var problem *client.Error
	if errors.As(err, &problem) {
		switch problem.Status {
		case http.StatusUnauthorized, http.StatusBadRequest, http.StatusUnprocessableEntity:
			return "Sign-in failed. Check your email and password or recover access."
		case http.StatusServiceUnavailable:
			return "Email confirmation is temporarily unavailable. Try again later."
		}
	}
	return "Sign-in is temporarily unavailable. Try again later."
}

func registrationError(err error) string {
	var problem *client.Error
	if errors.As(err, &problem) {
		switch problem.Status {
		case http.StatusConflict:
			return "This email is already registered. Sign in or recover access."
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			return "Check your registration details and password requirements."
		}
	}
	return "Unable to register right now. Try again later."
}

func passwordChangeError(err error) string {
	var problem *client.Error
	if errors.As(err, &problem) {
		switch problem.Status {
		case http.StatusUnauthorized:
			return "Current password is incorrect."
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			return "The new password must contain 8–72 printable ASCII characters."
		}
	}
	return "Unable to change your password right now. Try again later."
}

func (wh *WebHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	user, err := wh.userFromCookie(r)
	if err != nil {
		apiError(w, err)
		return
	}
	wh.render(w, "login", map[string]any{"User": user, "Email": "", "Error": "", "Recovered": r.URL.Query().Get("recovered") == "1"})
}
func (wh *WebHandler) setTokenCookie(w http.ResponseWriter, r *http.Request, token *api.Token) {
	cookie := wh.sessionCookie(r)
	cookie.Value = token.AccessToken
	cookie.Expires = token.ExpiresAt
	http.SetCookie(w, &cookie)
}
func (wh *WebHandler) LoginSubmit(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	token, err := wh.client.IssueToken(r.Context(), api.Credentials{Email: email, Password: r.FormValue("password")})
	if err != nil {
		wh.render(w, "login", map[string]any{"Email": email, "Error": signInError(err), "User": nil})
		return
	}
	wh.finishLogin(w, r, token)
}
func (wh *WebHandler) RegisterPage(w http.ResponseWriter, r *http.Request) {
	user, err := wh.userFromCookie(r)
	if err != nil {
		apiError(w, err)
		return
	}
	wh.render(w, "register", map[string]any{"Email": "", "FullName": "", "Phone": "", "Role": "buyer", "Error": "", "User": user})
}
func (wh *WebHandler) RegisterSubmit(w http.ResponseWriter, r *http.Request) {
	email, name, phone, role := r.FormValue("email"), r.FormValue("full_name"), r.FormValue("phone"), r.FormValue("role")
	body := api.UserRegistration{Email: email, FullName: name, Role: role, Password: r.FormValue("password"), Phone: optionalString(phone)}
	renderErr := func(err error) {
		wh.render(w, "register", map[string]any{"Email": email, "FullName": name, "Phone": phone, "Role": role, "Error": registrationError(err), "User": nil})
	}
	if _, err := wh.client.RegisterUser(r.Context(), body); err != nil {
		renderErr(err)
		return
	}
	token, err := wh.client.IssueToken(r.Context(), api.Credentials{Email: email, Password: body.Password})
	if err != nil {
		wh.render(w, "login", map[string]any{"Email": email, "Error": "Account created. " + signInError(err), "User": nil})
		return
	}
	wh.finishLogin(w, r, token)
}

func (wh *WebHandler) finishLogin(w http.ResponseWriter, r *http.Request, result *client.LoginResult) {
	if result.ChallengeID != "" {
		wh.codePage(w, result.ChallengeID, false, "")
		return
	}
	if result.AccessToken == "" {
		http.Error(w, "Sign-in unavailable", http.StatusBadGateway)
		return
	}
	wh.setTokenCookie(w, r, &result.Token)
	http.Redirect(w, r, wh.webPath("/"), http.StatusSeeOther)
}

func (wh *WebHandler) codePage(w http.ResponseWriter, reference string, recovery bool, message string) {
	w.Header().Set("Cache-Control", "no-store")
	data := map[string]any{"Recovery": recovery, "Error": message, "User": nil}
	if recovery {
		data["Email"] = reference
	} else {
		data["ChallengeID"] = reference
	}
	wh.render(w, "auth-code", data)
}

func (wh *WebHandler) LoginConfirm(w http.ResponseWriter, r *http.Request) {
	input := api.ChallengeConfirmation{ChallengeID: r.FormValue("challenge_id"), Code: r.FormValue("code")}
	token, err := wh.client.ConfirmToken(r.Context(), input)
	if err != nil || token.AccessToken == "" {
		wh.codePage(w, input.ChallengeID, false, "Code not accepted. Check the latest email or start again.")
		return
	}
	wh.setTokenCookie(w, r, token)
	http.Redirect(w, r, wh.webPath("/"), http.StatusSeeOther)
}

func (wh *WebHandler) RecoveryPage(w http.ResponseWriter, r *http.Request) {
	wh.render(w, "recover", map[string]any{"Email": "", "Error": "", "User": nil})
}

func (wh *WebHandler) RecoverySubmit(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	if err := wh.client.RequestAccountRecovery(r.Context(), api.AccountRecoveryRequest{Email: email}); err != nil {
		wh.render(w, "recover", map[string]any{"Email": email, "Error": "Email recovery is unavailable. Try again later.", "User": nil})
		return
	}
	wh.codePage(w, email, true, "")
}

func (wh *WebHandler) RecoveryConfirm(w http.ResponseWriter, r *http.Request) {
	input := api.AccountRecoveryConfirmation{Email: r.FormValue("email"), Code: r.FormValue("code")}
	if err := wh.client.ConfirmAccountRecovery(r.Context(), input); err != nil {
		wh.codePage(w, input.Email, true, "Code not accepted. Check the latest email or start again.")
		return
	}
	http.Redirect(w, r, wh.webPath("/login")+"?recovered=1", http.StatusSeeOther)
}
func (wh *WebHandler) Logout(w http.ResponseWriter, r *http.Request) {
	user, err := wh.userFromCookie(r)
	if err != nil {
		apiError(w, err)
		return
	}
	if user == nil {
		wh.clearTokenCookie(w, r)
		http.Redirect(w, r, wh.webPath("/"), http.StatusSeeOther)
		return
	}
	err = wh.api(r).RevokeCurrentToken(r.Context())
	wh.clearTokenCookie(w, r)
	if err != nil {
		apiError(w, err)
		return
	}
	http.Redirect(w, r, wh.webPath("/"), http.StatusSeeOther)
}
