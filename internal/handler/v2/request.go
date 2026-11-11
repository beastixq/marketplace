package v2

import (
	"net/http"
	"strconv"
	"strings"

	model "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/go-chi/chi/v5"
)

func resourceID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id < 1 {
		problem(w, r, http.StatusBadRequest, "invalid_request", "Invalid resource ID")
		return 0, false
	}
	return id, true
}

// Query validation runs before resource handlers, including numeric bounds.
func pagination(r *http.Request) model.Page {
	page := model.Page{Page: 1, Limit: 20}
	query := r.URL.Query()
	if query.Has("page") {
		page.Page, _ = strconv.Atoi(query.Get("page"))
	}
	if query.Has("limit") {
		page.Limit, _ = strconv.Atoi(query.Get("limit"))
	}
	return page
}

func decodeBody[T any](h *Handler, w http.ResponseWriter, r *http.Request) (T, bool) {
	var input T
	ok := h.validator.decodeBody(w, r, &input)
	return input, ok
}

func ifMatch(r *http.Request) (model.ProductPrecondition, error) {
	values := r.Header.Values("If-Match")
	if len(values) == 0 {
		return model.ProductPrecondition{}, svc.ErrMissingIfMatch
	}
	raw := strings.Join(values, ",")
	if strings.Trim(raw, " \t") == "" {
		return model.ProductPrecondition{}, svc.ErrInvalidIfMatch
	}
	tags := []string{}
	for {
		raw = strings.Trim(raw, " \t")
		weak := strings.HasPrefix(raw, "W/")
		if weak {
			raw = raw[2:]
		}
		if len(raw) == 0 || raw[0] != '"' {
			return model.ProductPrecondition{}, svc.ErrInvalidIfMatch
		}
		end := strings.IndexByte(raw[1:], '"')
		if end < 0 {
			return model.ProductPrecondition{}, svc.ErrInvalidIfMatch
		}
		end++
		tag := raw[:end+1]
		for _, c := range tag[1 : len(tag)-1] {
			if c < 0x21 || c == 0x7f {
				return model.ProductPrecondition{}, svc.ErrInvalidIfMatch
			}
		}
		if !weak {
			tags = append(tags, tag)
		}
		raw = strings.Trim(raw[end+1:], " \t")
		if raw == "" {
			break
		}
		if raw[0] != ',' || strings.Trim(raw[1:], " \t") == "" {
			return model.ProductPrecondition{}, svc.ErrInvalidIfMatch
		}
		raw = raw[1:]
	}
	return model.ProductPrecondition{Tags: tags}, nil
}
