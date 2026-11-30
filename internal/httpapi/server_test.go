package httpapi_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysankpia/linkbox/internal/httpapi"
	"github.com/ysankpia/linkbox/internal/link"
	"github.com/ysankpia/linkbox/web"
)

type reply struct {
	status int
	body   string
	header http.Header
}

type listResponse struct {
	Items  []link.Link `json:"items"`
	Total  int         `json:"total"`
	Limit  int         `json:"limit"`
	Offset int         `json:"offset"`
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := link.Open(filepath.Join(t.TempDir(), "linkbox.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	srv := httptest.NewServer(httpapi.New(store, web.Files))
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path, body string) reply {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return reply{status: resp.StatusCode, body: string(data), header: resp.Header}
}

func createLink(t *testing.T, srv *httptest.Server, url, title, tag string) link.Link {
	t.Helper()
	body := fmt.Sprintf(`{"url":%q,"title":%q,"tag":%q}`, url, title, tag)
	got := call(t, srv, http.MethodPost, "/api/links", body)
	if got.status != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", got.status, got.body)
	}
	var created link.Link
	if err := json.Unmarshal([]byte(got.body), &created); err != nil {
		t.Fatalf("decode created link: %v", err)
	}
	return created
}

func decode(t *testing.T, body string, dst any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), dst); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
}

func requireError(t *testing.T, got reply, wantStatus int) {
	t.Helper()
	if got.status != wantStatus {
		t.Fatalf("status = %d, want %d (body %s)", got.status, wantStatus, got.body)
	}
	var body map[string]any
	decode(t, got.body, &body)
	message, ok := body["error"].(string)
	if !ok || message == "" {
		t.Errorf("body = %s, want a non-empty error field", got.body)
	}
}

func TestCreateReturnsTheStoredLink(t *testing.T) {
	srv := newTestServer(t)

	got := call(t, srv, http.MethodPost, "/api/links", `{"url":"https://go.dev","title":"Go","tag":"Docs"}`)
	if got.status != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", got.status, got.body)
	}
	var created link.Link
	decode(t, got.body, &created)
	if created.ID <= 0 {
		t.Errorf("id = %d, want a positive id", created.ID)
	}
	if created.URL != "https://go.dev" {
		t.Errorf("url = %q, want %q", created.URL, "https://go.dev")
	}
	if created.Title != "Go" {
		t.Errorf("title = %q, want %q", created.Title, "Go")
	}
	if created.Tag != "docs" {
		t.Errorf("tag = %q, want %q", created.Tag, "docs")
	}
	if created.CreatedAt.IsZero() {
		t.Error("created_at is zero")
	}

	read := call(t, srv, http.MethodGet, fmt.Sprintf("/api/links/%d", created.ID), "")
	if read.status != http.StatusOK {
		t.Fatalf("get = %d, want 200 (body %s)", read.status, read.body)
	}
	var fetched link.Link
	decode(t, read.body, &fetched)
	if fetched.ID != created.ID || fetched.URL != created.URL || fetched.Title != created.Title || fetched.Tag != created.Tag {
		t.Errorf("fetched %+v, want %+v", fetched, created)
	}
	if !fetched.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("created_at = %v, want %v", fetched.CreatedAt, created.CreatedAt)
	}
}

func TestCreateRejectsInvalidPayload(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"malformed json", `{"url":`},
		{"bad url scheme", `{"url":"ftp://example.com","title":"FTP"}`},
		{"empty title", `{"url":"https://example.com","title":"  "}`},
		{"trailing data", `{"url":"https://example.com","title":"A"}{"url":"https://example.com","title":"B"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTestServer(t)
			requireError(t, call(t, srv, http.MethodPost, "/api/links", tc.body), http.StatusBadRequest)

			list := call(t, srv, http.MethodGet, "/api/links", "")
			var page listResponse
			decode(t, list.body, &page)
			if page.Total != 0 || len(page.Items) != 0 {
				t.Errorf("stored %d links after a rejected create, want 0", page.Total)
			}
		})
	}
}

func TestCreateRejectsUnknownFields(t *testing.T) {
	srv := newTestServer(t)
	got := call(t, srv, http.MethodPost, "/api/links",
		`{"url":"https://go.dev","title":"Go","colour":"red"}`)
	requireError(t, got, http.StatusBadRequest)
}

func TestListReturnsCreatedLinksNewestFirst(t *testing.T) {
	srv := newTestServer(t)
	first := createLink(t, srv, "https://go.dev/blog", "Go blog", "go")
	second := createLink(t, srv, "https://rust-lang.org/blog", "Rust blog", "rust")

	got := call(t, srv, http.MethodGet, "/api/links", "")
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", got.status, got.body)
	}
	var page listResponse
	decode(t, got.body, &page)
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("total = %d, items = %d, want 2 and 2", page.Total, len(page.Items))
	}
	if page.Limit != 50 || page.Offset != 0 {
		t.Errorf("limit = %d, offset = %d, want 50 and 0", page.Limit, page.Offset)
	}
	if page.Items[0].ID != second.ID || page.Items[1].ID != first.ID {
		t.Errorf("items = [%d %d], want [%d %d]", page.Items[0].ID, page.Items[1].ID, second.ID, first.ID)
	}

	filtered := call(t, srv, http.MethodGet, "/api/links?q=rust&limit=1", "")
	var filteredPage listResponse
	decode(t, filtered.body, &filteredPage)
	if filteredPage.Total != 1 || len(filteredPage.Items) != 1 || filteredPage.Items[0].Title != "Rust blog" {
		t.Errorf("q=rust returned total %d and items %+v", filteredPage.Total, filteredPage.Items)
	}
	if filteredPage.Limit != 1 {
		t.Errorf("limit = %d, want 1", filteredPage.Limit)
	}

	byTag := call(t, srv, http.MethodGet, "/api/links?tag=go", "")
	var tagPage listResponse
	decode(t, byTag.body, &tagPage)
	if tagPage.Total != 1 || len(tagPage.Items) != 1 || tagPage.Items[0].Title != "Go blog" {
		t.Errorf("tag=go returned total %d and items %+v", tagPage.Total, tagPage.Items)
	}
}

func TestDeleteThenGetReturnsNotFound(t *testing.T) {
	srv := newTestServer(t)
	created := createLink(t, srv, "https://example.com", "Example", "")

	deleted := call(t, srv, http.MethodDelete, fmt.Sprintf("/api/links/%d", created.ID), "")
	if deleted.status != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204 (body %s)", deleted.status, deleted.body)
	}
	if deleted.body != "" {
		t.Errorf("delete body = %q, want empty", deleted.body)
	}

	requireError(t, call(t, srv, http.MethodGet, fmt.Sprintf("/api/links/%d", created.ID), ""), http.StatusNotFound)
}

func TestHealthzReportsDatabaseStatus(t *testing.T) {
	srv := newTestServer(t)

	got := call(t, srv, http.MethodGet, "/healthz", "")
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", got.status, got.body)
	}
	var body map[string]string
	decode(t, got.body, &body)
	if body["status"] != "ok" {
		t.Errorf("body = %s, want status ok", got.body)
	}

	if wrongMethod := call(t, srv, http.MethodPost, "/healthz", ""); wrongMethod.status != http.StatusMethodNotAllowed {
		t.Errorf("POST /healthz = %d, want 405", wrongMethod.status)
	}
}

func TestIndexServesHTML(t *testing.T) {
	srv := newTestServer(t)

	got := call(t, srv, http.MethodGet, "/", "")
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", got.status)
	}
	if contentType := got.header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/html") {
		t.Errorf("content type = %q, want text/html", contentType)
	}
	if !strings.Contains(got.body, "Linkbox") {
		t.Errorf("body does not mention Linkbox")
	}
	if got.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff header")
	}
	if got.header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("missing referrer policy header")
	}
}

func TestStaticAssetsAreServed(t *testing.T) {
	srv := newTestServer(t)

	got := call(t, srv, http.MethodGet, "/static/app.js", "")
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", got.status)
	}
	if contentType := got.header.Get("Content-Type"); !strings.Contains(contentType, "javascript") {
		t.Errorf("content type = %q, want javascript", contentType)
	}
	if !strings.Contains(got.body, "addEventListener") {
		t.Errorf("app.js body does not look like the script")
	}
}

func TestStaticDirectoryDoesNotServeTheIndex(t *testing.T) {
	srv := newTestServer(t)

	for _, path := range []string{"/static/", "/static/index.html"} {
		if got := call(t, srv, http.MethodGet, path, ""); got.status != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, got.status)
		}
	}
}

func TestInvalidIDReturnsBadRequest(t *testing.T) {
	srv := newTestServer(t)

	for _, path := range []string{"/api/links/abc", "/api/links/0", "/api/links/-3"} {
		requireError(t, call(t, srv, http.MethodGet, path, ""), http.StatusBadRequest)
	}
	requireError(t, call(t, srv, http.MethodGet, "/api/links/999", ""), http.StatusNotFound)
}
