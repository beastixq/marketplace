package web

import (
	api "github.com/beastixq/marketplace/internal/api/v2"
	"net/http"
	"strconv"
)

func reviewURL(id int64) string { return "/products/" + strconv.FormatInt(id, 10) }
func (wh *WebHandler) ReviewSubmit(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	rating, err := strconv.Atoi(r.FormValue("rating"))
	if err != nil {
		wh.redirectMessage(w, r, reviewURL(id), "review_error", "Invalid rating")
		return
	}
	if _, err := wh.api(r).CreateProductReview(r.Context(), id, api.ReviewCreate{Rating: rating, Comment: optionalString(r.FormValue("comment"))}); err != nil {
		wh.redirectMessage(w, r, reviewURL(id), "review_error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath(reviewURL(id)), http.StatusSeeOther)
}
func (wh *WebHandler) ReviewUpdate(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	review, err := wh.api(r).GetReview(r.Context(), id)
	if err != nil {
		apiError(w, err)
		return
	}
	rating, err := strconv.Atoi(r.FormValue("rating"))
	if err != nil {
		wh.redirectMessage(w, r, reviewURL(review.ProductID), "review_error", "Invalid rating")
		return
	}
	if _, err := wh.api(r).PatchReview(r.Context(), id, api.ReviewPatch{Rating: api.Set(rating), Comment: nullableField(r.FormValue("comment"))}); err != nil {
		wh.redirectMessage(w, r, reviewURL(review.ProductID), "review_error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath(reviewURL(review.ProductID)), http.StatusSeeOther)
}
func (wh *WebHandler) ReviewDelete(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "buyer", "admin") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	review, err := wh.api(r).GetReview(r.Context(), id)
	if err != nil {
		apiError(w, err)
		return
	}
	if err := wh.api(r).DeleteReview(r.Context(), id); err != nil {
		wh.redirectMessage(w, r, reviewURL(review.ProductID), "review_error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath(reviewURL(review.ProductID)), http.StatusSeeOther)
}
