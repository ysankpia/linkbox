package link

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "linkbox.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	return store
}

func create(t *testing.T, store *Store, l Link) *Link {
	t.Helper()
	if err := store.Create(context.Background(), &l); err != nil {
		t.Fatalf("create %q: %v", l.Title, err)
	}
	return &l
}

func TestCreateThenGetRoundTripsEveryField(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	created := create(t, store, Link{
		URL:   "  https://go.dev/doc  ",
		Title: "  Go documentation  ",
		Tag:   "  Docs  ",
	})
	if created.ID <= 0 {
		t.Fatalf("id = %d, want a positive id", created.ID)
	}
	if created.CreatedAt.IsZero() {
		t.Fatal("created_at is zero")
	}

	got, err := store.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ID != created.ID {
		t.Errorf("id = %d, want %d", got.ID, created.ID)
	}
	if got.URL != "https://go.dev/doc" {
		t.Errorf("url = %q, want %q", got.URL, "https://go.dev/doc")
	}
	if got.Title != "Go documentation" {
		t.Errorf("title = %q, want %q", got.Title, "Go documentation")
	}
	if got.Tag != "docs" {
		t.Errorf("tag = %q, want %q", got.Tag, "docs")
	}
	if !got.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("created_at = %v, want %v", got.CreatedAt, created.CreatedAt)
	}
}

func TestListReturnsNewestFirst(t *testing.T) {
	store := newTestStore(t)
	create(t, store, Link{URL: "https://go.dev/blog", Title: "Go blog", Tag: "go"})
	create(t, store, Link{URL: "https://rust-lang.org/blog", Title: "Rust blog", Tag: "rust"})
	create(t, store, Link{URL: "https://go.dev/doc", Title: "Go docs", Tag: "go"})

	links, total, err := store.List(context.Background(), Filter{Limit: 50})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 3 {
		t.Errorf("total = %d, want 3", total)
	}
	want := []string{"Go docs", "Rust blog", "Go blog"}
	if len(links) != len(want) {
		t.Fatalf("got %d links, want %d", len(links), len(want))
	}
	for i, title := range want {
		if links[i].Title != title {
			t.Errorf("links[%d].title = %q, want %q", i, links[i].Title, title)
		}
	}
}

func TestListFiltersByTextAndTag(t *testing.T) {
	store := newTestStore(t)
	create(t, store, Link{URL: "https://go.dev/blog", Title: "Go blog", Tag: "go"})
	create(t, store, Link{URL: "https://rust-lang.org/blog", Title: "Rust blog", Tag: "rust"})
	create(t, store, Link{URL: "https://go.dev/doc", Title: "Go docs", Tag: "go"})

	byText, total, err := store.List(context.Background(), Filter{Q: "blog", Limit: 50})
	if err != nil {
		t.Fatalf("list by text: %v", err)
	}
	if total != 2 {
		t.Errorf("text total = %d, want 2", total)
	}
	for _, l := range byText {
		if !strings.Contains(strings.ToLower(l.Title+l.URL), "blog") {
			t.Errorf("%q does not match q=blog", l.Title)
		}
	}

	byTag, total, err := store.List(context.Background(), Filter{Tag: "go", Limit: 50})
	if err != nil {
		t.Fatalf("list by tag: %v", err)
	}
	if total != 2 {
		t.Errorf("tag total = %d, want 2", total)
	}
	for _, l := range byTag {
		if l.Tag != "go" {
			t.Errorf("tag = %q, want %q", l.Tag, "go")
		}
	}

	none, total, err := store.List(context.Background(), Filter{Q: "python", Limit: 50})
	if err != nil {
		t.Fatalf("list miss: %v", err)
	}
	if total != 0 || len(none) != 0 {
		t.Errorf("got %d items and total %d, want none", len(none), total)
	}
}

func TestListAppliesLimitOffsetAndTotal(t *testing.T) {
	store := newTestStore(t)
	for i := 1; i <= 5; i++ {
		create(t, store, Link{
			URL:   fmt.Sprintf("https://example.com/%d", i),
			Title: fmt.Sprintf("Link %d", i),
		})
	}

	page, total, err := store.List(context.Background(), Filter{Limit: 2, Offset: 1})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 5 {
		t.Errorf("total = %d, want 5", total)
	}
	if len(page) != 2 {
		t.Fatalf("got %d items, want 2", len(page))
	}
	if page[0].Title != "Link 4" || page[1].Title != "Link 3" {
		t.Errorf("page = [%q %q], want [Link 4 Link 3]", page[0].Title, page[1].Title)
	}
}

func TestDeleteRemovesTheRow(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	created := create(t, store, Link{URL: "https://example.com", Title: "Example"})

	if err := store.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.Get(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get after delete = %v, want ErrNotFound", err)
	}
	if err := store.Delete(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete = %v, want ErrNotFound", err)
	}
	if _, total, err := store.List(ctx, Filter{Limit: 10}); err != nil || total != 0 {
		t.Errorf("list after delete = total %d, err %v, want 0 and nil", total, err)
	}
}

func TestCreateRejectsInvalidLinks(t *testing.T) {
	cases := []struct {
		name  string
		in    Link
		field string
	}{
		{"bad scheme", Link{URL: "ftp://example.com", Title: "FTP"}, "url"},
		{"missing host", Link{URL: "https://", Title: "No host"}, "url"},
		{"over-long url", Link{URL: "https://example.com/" + strings.Repeat("a", 2048), Title: "Long"}, "url"},
		{"empty title", Link{URL: "https://example.com", Title: "   "}, "title"},
		{"over-long title", Link{URL: "https://example.com", Title: strings.Repeat("a", 201)}, "title"},
		{"over-long tag", Link{URL: "https://example.com", Title: "Tag", Tag: strings.Repeat("a", 41)}, "tag"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore(t)
			ctx := context.Background()
			invalid := tc.in
			err := store.Create(ctx, &invalid)
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("create = %v, want *ValidationError", err)
			}
			if validation.Field != tc.field {
				t.Errorf("field = %q, want %q", validation.Field, tc.field)
			}
			if _, total, listErr := store.List(ctx, Filter{Limit: 10}); listErr != nil || total != 0 {
				t.Errorf("stored %d links after rejection, want 0 (err %v)", total, listErr)
			}
		})
	}
}
