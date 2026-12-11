package web

import (
	"embed"
	"fmt"
	"html/template"
	"net/http"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

var funcMap = template.FuncMap{
	"idEquals": func(id int64, other *int64) bool { return other != nil && id == *other },
	"sub":      func(a, b int) int { return a - b },
	"add":      func(a, b int) int { return a + b },
	"starRange": func(n int8) []struct{} {
		return make([]struct{}, n)
	},
	"emptyStarRange": func(n int8) []struct{} {
		return make([]struct{}, 5-n)
	},
	"ratingValue": func(rating *float32) string {
		if rating == nil {
			return ""
		}
		return fmt.Sprintf("%.1f", *rating)
	},
}

type WebHandler struct {
	client     *client.Client
	templates  map[string]*template.Template
	basePath   string
	cookieName string
}

func NewWebHandler(apiClient *client.Client, basePath string) *WebHandler {
	pages := []string{"catalog", "product", "login", "register", "auth-code", "recover", "categories", "profile", "orders", "cart", "addresses", "seller", "product-edit", "seller-profile", "order-detail", "seller-orders", "seller-products", "admin-users", "admin-user-edit", "admin-categories", "admin-orders", "analyst", "payment"}
	wh := &WebHandler{
		client:     apiClient,
		templates:  make(map[string]*template.Template, len(pages)),
		basePath:   basePath,
		cookieName: "token",
	}
	if basePath != "" {
		wh.cookieName = "legacy_token"
	}
	paths := template.FuncMap{"webPath": wh.webPath}
	for _, page := range pages {
		wh.templates[page] = template.Must(
			template.New("").Funcs(funcMap).Funcs(paths).ParseFS(
				templateFS,
				"templates/layout.html",
				"templates/"+page+".html",
			),
		)
	}
	return wh
}

func (wh *WebHandler) webPath(path string) string {
	return wh.basePath + path
}

func (wh *WebHandler) render(w http.ResponseWriter, page string, data any) {
	tmpl, ok := wh.templates[page]
	if !ok {
		http.Error(w, "Page not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, "Template error: "+err.Error(), http.StatusInternalServerError)
	}
}

// api returns a request-scoped copy; no user's bearer token is shared with another request.
func (wh *WebHandler) api(r *http.Request) *client.Client {
	if cookie, err := r.Cookie(wh.cookieName); err == nil {
		return wh.client.WithToken(cookie.Value)
	}
	return wh.client.WithToken("")
}

// userFromCookie uses v2 session resolution, including current role and revocation checks.
func (wh *WebHandler) userFromCookie(r *http.Request) (*userInfo, error) {
	session := wh.resolveSession(r)
	if session.err != nil {
		return nil, session.err
	}
	if session.user == nil {
		return nil, nil
	}
	u := session.user
	return &userInfo{UserID: u.ID, Role: u.Role, FullName: u.FullName}, nil
}

type userInfo struct {
	UserID         int64
	Role, FullName string
}

func (wh *WebHandler) requireRole(w http.ResponseWriter, r *http.Request, roles ...string) *userInfo {
	user, err := wh.userFromCookie(r)
	if err != nil {
		apiError(w, err)
		return nil
	}
	if user == nil {
		http.Redirect(w, r, wh.webPath("/login"), http.StatusSeeOther)
		return nil
	}
	for _, role := range roles {
		if user.Role == role {
			return user
		}
	}
	http.Error(w, "Forbidden", http.StatusForbidden)
	return nil
}
