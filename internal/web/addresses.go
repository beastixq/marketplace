package web

import (
	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"net/http"
)

func (wh *WebHandler) Addresses(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "buyer")
	if user == nil {
		return
	}
	p, err := wh.api(r).ListCurrentAddresses(r.Context(), client.ListCurrentAddressesParams{Page: pageNumber(r), Limit: 100})
	if err != nil {
		apiError(w, err)
		return
	}
	wh.render(w, "addresses", map[string]any{"User": user, "Addresses": p.Items, "Error": r.URL.Query().Get("error"), "Success": r.URL.Query().Get("success"), "Page": p.Page, "HasMore": p.HasMore})
}
func (wh *WebHandler) AddressCreate(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "buyer")
	if user == nil {
		return
	}
	body := api.AddressCreate{City: r.FormValue("city"), Street: r.FormValue("street"), House: r.FormValue("house"), ZipCode: r.FormValue("zip_code"), IsDefault: r.FormValue("is_default") == "on"}
	if _, err := wh.api(r).CreateCurrentAddress(r.Context(), body); err != nil {
		wh.redirectMessage(w, r, "/addresses", "error", err.Error())
		return
	}
	wh.redirectMessage(w, r, "/addresses", "success", "Address added")
}
func (wh *WebHandler) AddressSetDefault(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if _, err := wh.api(r).PatchCurrentAddress(r.Context(), id, api.AddressPatch{IsDefault: api.Set(true)}); err != nil {
		wh.redirectMessage(w, r, "/addresses", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/addresses"), http.StatusSeeOther)
}
func (wh *WebHandler) AddressDelete(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if err := wh.api(r).DeleteCurrentAddress(r.Context(), id); err != nil {
		wh.redirectMessage(w, r, "/addresses", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/addresses"), http.StatusSeeOther)
}
