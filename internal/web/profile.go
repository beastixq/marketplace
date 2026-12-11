package web

import (
	api "github.com/beastixq/marketplace/internal/api/v2"
	"net/http"
)

func (wh *WebHandler) Profile(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "buyer", "seller", "admin", "analyst")
	if user == nil {
		return
	}
	session := wh.resolveSession(r)
	p, err := session.user, session.err
	if err != nil {
		apiError(w, err)
		return
	}
	wh.render(w, "profile", map[string]any{"User": user, "Profile": p, "Error": r.URL.Query().Get("error"), "Success": r.URL.Query().Get("success")})
}
func (wh *WebHandler) ProfileUpdate(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "buyer", "seller", "admin", "analyst")
	if user == nil {
		return
	}
	body := api.UserPatch{FullName: api.Set(r.FormValue("full_name")), Email: api.Set(r.FormValue("email")), Phone: nullableField(r.FormValue("phone"))}
	if _, err := wh.api(r).PatchUser(r.Context(), user.UserID, body); err != nil {
		wh.render(w, "profile", map[string]any{"User": user, "Profile": api.User{ID: user.UserID, Email: r.FormValue("email"), FullName: r.FormValue("full_name"), Phone: optionalString(r.FormValue("phone")), Role: user.Role}, "Error": err.Error()})
		return
	}
	wh.redirectMessage(w, r, "/profile", "success", "Profile updated")
}
func (wh *WebHandler) ProfilePasswordUpdate(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer", "seller", "admin", "analyst") == nil {
		return
	}
	if r.FormValue("new_password") != r.FormValue("confirm_password") {
		wh.redirectMessage(w, r, "/profile", "error", "New password confirmation does not match")
		return
	}
	err := wh.api(r).ChangeCurrentPassword(r.Context(), api.PasswordPatch{CurrentPassword: r.FormValue("old_password"), NewPassword: r.FormValue("new_password")})
	if err != nil {
		wh.redirectMessage(w, r, "/profile", "error", passwordChangeError(err))
		return
	}
	wh.redirectMessage(w, r, "/profile", "success", "Password changed")
}
