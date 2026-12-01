package web

import (
	"net/http"

	api "github.com/beastixq/marketplace/internal/api/v2"
)

func (wh *WebHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	user, err := wh.userFromCookie(r)
	if err != nil {
		apiError(w, err)
		return
	}
	wh.render(w, "login", map[string]any{"User": user, "Email": "", "Error": ""})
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
		wh.render(w, "login", map[string]any{"Email": email, "Error": err.Error(), "User": nil})
		return
	}
	wh.setTokenCookie(w, r, token)
	http.Redirect(w, r, wh.webPath("/"), http.StatusSeeOther)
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
		wh.render(w, "register", map[string]any{"Email": email, "FullName": name, "Phone": phone, "Role": role, "Error": err.Error(), "User": nil})
	}
	if _, err := wh.client.RegisterUser(r.Context(), body); err != nil {
		renderErr(err)
		return
	}
	token, err := wh.client.IssueToken(r.Context(), api.Credentials{Email: email, Password: body.Password})
	if err != nil {
		wh.render(w, "login", map[string]any{"Email": email, "Error": "Account created. Sign in: " + err.Error(), "User": nil})
		return
	}
	wh.setTokenCookie(w, r, token)
	http.Redirect(w, r, wh.webPath("/"), http.StatusSeeOther)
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
