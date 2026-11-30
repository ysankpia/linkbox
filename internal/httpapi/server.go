// Package httpapi serves the Linkbox JSON API and the embedded user interface.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/ysankpia/linkbox/internal/link"
)

const (
	maxBodyBytes = 1 << 20
	defaultLimit = 50
	maxLimit     = 200
)

type server struct {
	store *link.Store
	index []byte
}

type listResponse struct {
	Items  []link.Link `json:"items"`
	Total  int         `json:"total"`
	Limit  int         `json:"limit"`
	Offset int         `json:"offset"`
}

// New returns the handler for the API and for the assets in assets.
// It panics when assets has no index.html.
func New(store *link.Store, assets fs.FS) http.Handler {
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		panic("httpapi: assets must contain index.html: " + err.Error())
	}
	s := &server{store: store, index: index}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/links", s.list)
	mux.HandleFunc("POST /api/links", s.create)
	mux.HandleFunc("GET /api/links/{id}", s.get)
	mux.HandleFunc("DELETE /api/links/{id}", s.remove)
	mux.Handle("GET /static/", http.StripPrefix("/static/", staticOnly(http.FileServerFS(assets))))
	mux.HandleFunc("GET /{$}", s.home)

	return securityHeaders(mux)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		slog.Error("ping database", "error", err)
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	filter, err := parseFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	items, total, err := s.store.List(r.Context(), filter)
	if err != nil {
		s.fail(w, "list links", err)
		return
	}
	if items == nil {
		items = []link.Link{}
	}
	writeJSON(w, http.StatusOK, listResponse{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	})
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL   string `json:"url"`
		Title string `json:"title"`
		Tag   string `json:"tag"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	l := &link.Link{URL: body.URL, Title: body.Title, Tag: body.Tag}
	if err := s.store.Create(r.Context(), l); err != nil {
		s.fail(w, "create link", err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *server) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	l, err := s.store.Get(r.Context(), id)
	if err != nil {
		s.fail(w, "get link", err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *server) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.Delete(r.Context(), id); err != nil {
		s.fail(w, "delete link", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(s.index); err != nil {
		slog.Error("write index", "error", err)
	}
}

// fail maps a store error to the status and message the client sees.
func (s *server) fail(w http.ResponseWriter, action string, err error) {
	var invalid *link.ValidationError
	if errors.As(err, &invalid) {
		writeError(w, http.StatusBadRequest, invalid.Error())
		return
	}
	if errors.Is(err, link.ErrNotFound) {
		writeError(w, http.StatusNotFound, "link not found")
		return
	}
	slog.Error(action, "error", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func parseFilter(r *http.Request) (link.Filter, error) {
	query := r.URL.Query()
	filter := link.Filter{
		Q:     strings.TrimSpace(query.Get("q")),
		Tag:   strings.ToLower(strings.TrimSpace(query.Get("tag"))),
		Limit: defaultLimit,
	}

	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 {
			return filter, errors.New("limit must be a positive integer")
		}
		filter.Limit = min(limit, maxLimit)
	}
	if raw := query.Get("offset"); raw != "" {
		offset, err := strconv.Atoi(raw)
		if err != nil || offset < 0 {
			return filter, errors.New("offset must be a non-negative integer")
		}
		filter.Offset = offset
	}
	return filter, nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid JSON body: unexpected data after the object")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return id, true
}

// staticOnly keeps the asset routes from serving a directory index or the
// page itself; those belong to GET /.
func staticOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" || r.URL.Path == "index.html" || strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("encode response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
