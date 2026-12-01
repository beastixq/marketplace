package web

import (
	"fmt"
	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/beastixq/marketplace/internal/model"
	"net/http"
	"strconv"
)

func userModel(u api.User) model.User {
	return model.User{ID: u.ID, Email: u.Email, FullName: u.FullName, Phone: u.Phone, Role: model.UserRole(u.Role), CreatedAt: u.CreatedAt}
}
func (wh *WebHandler) AdminUsers(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "admin")
	if user == nil {
		return
	}
	q := r.URL.Query()
	p, err := wh.api(r).ListUsers(r.Context(), client.ListUsersParams{Page: pageNumber(r), Limit: 50, Search: q.Get("search"), Role: q.Get("role")})
	if err != nil {
		apiError(w, err)
		return
	}
	users := make([]model.User, 0, len(p.Items))
	for _, v := range p.Items {
		users = append(users, userModel(v))
	}
	wh.render(w, "admin-users", map[string]any{"User": user, "Users": users, "Pagination": map[string]int{"Page": p.Page}, "HasMore": p.HasMore, "Search": q.Get("search"), "Role": q.Get("role"), "Success": q.Get("success"), "Error": q.Get("error")})
}
func (wh *WebHandler) AdminUserEdit(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "admin")
	if user == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	u, err := wh.api(r).GetUser(r.Context(), id)
	if err != nil {
		apiError(w, err)
		return
	}
	wh.render(w, "admin-user-edit", map[string]any{"User": user, "EditUser": userModel(*u), "Success": r.URL.Query().Get("success"), "Error": r.URL.Query().Get("error")})
}
func (wh *WebHandler) AdminUserEditSubmit(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "admin")
	if user == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	body := api.UserPatch{Email: api.Set(r.FormValue("email")), FullName: api.Set(r.FormValue("full_name")), Phone: nullableField(r.FormValue("phone")), Role: api.Set(r.FormValue("role"))}
	if _, err := wh.api(r).PatchUser(r.Context(), id, body); err != nil {
		wh.render(w, "admin-user-edit", map[string]any{"User": user, "EditUser": model.User{ID: id, Email: r.FormValue("email"), FullName: r.FormValue("full_name"), Phone: optionalString(r.FormValue("phone")), Role: model.UserRole(r.FormValue("role"))}, "Error": err.Error()})
		return
	}
	wh.redirectMessage(w, r, fmt.Sprintf("/admin/users/%d", id), "success", "User updated")
}
func (wh *WebHandler) AdminUserDelete(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "admin") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if err := wh.api(r).DeleteUser(r.Context(), id); err != nil {
		wh.redirectMessage(w, r, "/admin/users", "error", err.Error())
		return
	}
	wh.redirectMessage(w, r, "/admin/users", "success", "User deleted")
}

type adminCategoriesPageData struct {
	User                         *userInfo
	Categories, ParentCategories []model.Category
	Filter                       categoryFilter
	HasMore                      bool
	Success, Error               string
}

func (d adminCategoriesPageData) PageURL(page int) string {
	return d.Filter.paginationURL("/admin/categories", page)
}
func (wh *WebHandler) AdminCategories(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "admin")
	if user == nil {
		return
	}
	filter := parseCategoryFilter(r)
	opts, msg := filter.listOptions(adminCategoryPageSize)
	var categories []model.Category
	var more bool
	if msg == "" {
		var err error
		categories, more, err = wh.categories(r, opts)
		if err != nil {
			msg = err.Error()
		}
	}
	parents, _, err := wh.categories(r, model.CategoryListOptions{Pagination: model.PaginationOpts{Page: 1, Limit: categorySelectPageSize}})
	if err != nil {
		msg = err.Error()
	}
	if queryError := r.URL.Query().Get("error"); queryError != "" {
		msg = queryError
	}
	wh.render(w, "admin-categories", adminCategoriesPageData{User: user, Categories: categories, ParentCategories: parents, Filter: filter, HasMore: more, Error: msg, Success: r.URL.Query().Get("success")})
}
func categoryParent(r *http.Request) (*int64, error) {
	raw := r.FormValue("parent_id")
	if raw == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return nil, fmt.Errorf("Invalid parent category")
	}
	return &id, nil
}
func (wh *WebHandler) AdminCategoryCreate(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "admin") == nil {
		return
	}
	parent, err := categoryParent(r)
	if err != nil {
		wh.redirectMessage(w, r, "/admin/categories", "error", err.Error())
		return
	}
	if _, err := wh.api(r).CreateCategory(r.Context(), api.CategoryCreate{Name: r.FormValue("name"), Description: optionalString(r.FormValue("description")), ParentID: parent}); err != nil {
		wh.redirectMessage(w, r, "/admin/categories", "error", err.Error())
		return
	}
	wh.redirectMessage(w, r, "/admin/categories", "success", "Category created")
}
func (wh *WebHandler) AdminCategoryUpdate(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "admin") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	parent, err := categoryParent(r)
	if err != nil {
		wh.redirectMessage(w, r, "/admin/categories", "error", err.Error())
		return
	}
	parentField := api.Clear[int64]()
	if parent != nil {
		parentField = api.Set(*parent)
	}
	if _, err := wh.api(r).PatchCategory(r.Context(), id, api.CategoryPatch{Name: api.Set(r.FormValue("name")), Description: nullableField(r.FormValue("description")), ParentID: parentField}); err != nil {
		wh.redirectMessage(w, r, "/admin/categories", "error", err.Error())
		return
	}
	wh.redirectMessage(w, r, "/admin/categories", "success", "Category updated")
}
func (wh *WebHandler) AdminCategoryDelete(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "admin") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if err := wh.api(r).DeleteCategory(r.Context(), id); err != nil {
		wh.redirectMessage(w, r, "/admin/categories", "error", err.Error())
		return
	}
	wh.redirectMessage(w, r, "/admin/categories", "success", "Category deleted")
}
func (wh *WebHandler) AdminOrders(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "admin")
	if user == nil {
		return
	}
	q := r.URL.Query()
	status := q.Get("status")
	var orders []api.OrderRead
	more := false
	msg := ""
	if raw := q.Get("order_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			msg = "Invalid order ID"
		} else {
			v, err := wh.api(r).GetOrder(r.Context(), id)
			if err != nil {
				msg = err.Error()
			} else if status == "" || v.Status == status {
				orders = append(orders, *v)
			}
		}
	} else {
		p, err := wh.api(r).ListOrders(r.Context(), client.ListOrdersParams{Page: pageNumber(r), Limit: 50, Status: status})
		if err != nil {
			msg = err.Error()
		} else {
			orders = p.Items
			more = p.HasMore
		}
	}
	wh.render(w, "admin-orders", map[string]any{"User": user, "Orders": orders, "Page": pageNumber(r), "HasMore": more, "Status": status, "OrderID": q.Get("order_id"), "Success": q.Get("success"), "Error": msg})
}
func (wh *WebHandler) AdminProductDelete(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "admin") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if err := wh.api(r).DeleteProduct(r.Context(), id, r.FormValue("etag")); err != nil {
		wh.redirectMessage(w, r, reviewURL(id), "category_error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/"), http.StatusSeeOther)
}
func (wh *WebHandler) AdminProductCategoriesUpdate(w http.ResponseWriter, r *http.Request) {
	user := wh.requireRole(w, r, "admin")
	if user == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	ids, msg := parseRequiredCategoryIDs(r)
	if msg != "" {
		wh.redirectMessage(w, r, reviewURL(id), "category_error", msg)
		return
	}
	if _, err := wh.api(r).PatchProduct(r.Context(), id, r.FormValue("etag"), api.ProductPatch{CategoryIDs: api.Set(ids)}); err != nil {
		// Keep the submitted selection and its validator even if the product changed.
		wh.render(w, "product-edit", map[string]any{"User": user, "CategoryOnly": true, "Product": productForm{ID: id}, "ETag": r.FormValue("etag"), "CategoryPicker": wh.categoryPickerData(r, reviewURL(id), wh.productCategories(r, ids)), "Error": err.Error()})
		return
	}
	wh.redirectMessage(w, r, reviewURL(id), "notice", "categories-updated")
}
func (wh *WebHandler) AdminSellerDelete(w http.ResponseWriter, r *http.Request) {
	if wh.requireRole(w, r, "admin") == nil {
		return
	}
	id, ok := routeID(w, r)
	if !ok {
		return
	}
	if err := wh.api(r).DeleteSeller(r.Context(), id); err != nil {
		wh.redirectMessage(w, r, "/", "error", err.Error())
		return
	}
	http.Redirect(w, r, wh.webPath("/"), http.StatusSeeOther)
}
func (wh *WebHandler) AdminReviewDelete(w http.ResponseWriter, r *http.Request) {
	wh.ReviewDelete(w, r)
}
