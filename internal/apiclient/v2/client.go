// Package v2 implements the typed HTTP transport for the marketplace v2 contract.
package v2

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	api "github.com/beastixq/marketplace/internal/api/v2"
)

type Client struct {
	baseURL string
	http    *http.Client
	token   string
}

// New uses a 15-second timeout unless the supplied client has its own timeout.
// baseURL is the server origin, optionally including a deployment prefix.
func New(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	} else if httpClient.Timeout == 0 {
		cp := *httpClient
		cp.Timeout = 15 * time.Second
		httpClient = &cp
	}
	// Never forward bearer credentials to a redirect target.
	cp := *httpClient
	cp.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: &cp}
}

// WithToken returns an independent session; it does not mutate c.
func (c *Client) WithToken(token string) *Client { cp := *c; cp.token = token; return &cp }

type ResponseMetadata struct {
	StatusCode int
	Header     http.Header
}
type metadataKey struct{}

// WithResponseMetadata captures Location, ETag and other response headers when needed.
// The destination belongs to this request and must not be shared across concurrent calls.
func WithResponseMetadata(ctx context.Context, dst *ResponseMetadata) context.Context {
	return context.WithValue(ctx, metadataKey{}, dst)
}

// Error retains the HTTP status even when an upstream error body is malformed.
type Error struct {
	Status  int
	Code    string
	Detail  string
	Problem api.Problem
	Header  http.Header
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("HTTP %d %s: %s", e.Status, e.Code, e.Detail)
	}
	return fmt.Sprintf("HTTP %d: %s", e.Status, e.Detail)
}

func (c *Client) do(ctx context.Context, method, path string, q url.Values, body any, headers http.Header, out any) (http.Header, error) {
	rawURL := c.baseURL + path
	if len(q) > 0 {
		rawURL += "?" + q.Encode()
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("invalid API URL %q", c.baseURL)
	}
	var input io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return nil, fmt.Errorf("encode request: %w", e)
		}
		input = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), input)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json, application/problem+json")
	if body != nil {
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		} else {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for k, vs := range headers {
		req.Header[k] = append([]string(nil), vs...)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if dst, ok := ctx.Value(metadataKey{}).(*ResponseMetadata); ok && dst != nil {
		dst.StatusCode = resp.StatusCode
		dst.Header = resp.Header.Clone()
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		e := &Error{Status: resp.StatusCode, Header: resp.Header.Clone(), Detail: http.StatusText(resp.StatusCode)}
		b, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if readErr != nil {
			return resp.Header, fmt.Errorf("read API error: %w", readErr)
		}
		// Decode the standardized fields independently to preserve their exact values.
		var p struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
		}
		if json.Unmarshal(b, &p) == nil {
			e.Code = p.Code
			if p.Detail != "" {
				e.Detail = p.Detail
			}
			_ = json.Unmarshal(b, &e.Problem)
		}
		return resp.Header, e
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.Header, fmt.Errorf("decode %s %s: %w", method, path, err)
		}
	}
	return resp.Header, nil
}
