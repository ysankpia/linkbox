// Package link stores bookmarks in SQLite and validates their fields.
package link

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Link is one saved bookmark.
type Link struct {
	ID        int64     `json:"id"`
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	Tag       string    `json:"tag"`
	CreatedAt time.Time `json:"created_at"`
}

// ErrNotFound reports an id that no row holds.
var ErrNotFound = errors.New("link not found")

// ValidationError names the field a caller has to fix.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

const (
	maxURLLength   = 2048
	maxTitleLength = 200
	maxTagLength   = 40
)

// normalize trims the fields in place and reports the first one that breaks a rule.
func normalize(l *Link) error {
	l.URL = strings.TrimSpace(l.URL)
	l.Title = strings.TrimSpace(l.Title)
	l.Tag = strings.ToLower(strings.TrimSpace(l.Tag))

	if l.URL == "" {
		return &ValidationError{Field: "url", Message: "required"}
	}
	if utf8.RuneCountInString(l.URL) > maxURLLength {
		return &ValidationError{Field: "url", Message: fmt.Sprintf("must be at most %d characters", maxURLLength)}
	}
	parsed, err := url.Parse(l.URL)
	if err != nil {
		return &ValidationError{Field: "url", Message: "must be a valid URL"}
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return &ValidationError{Field: "url", Message: "must start with http:// or https://"}
	}
	if parsed.Host == "" {
		return &ValidationError{Field: "url", Message: "must include a host"}
	}

	if l.Title == "" {
		return &ValidationError{Field: "title", Message: "required"}
	}
	if utf8.RuneCountInString(l.Title) > maxTitleLength {
		return &ValidationError{Field: "title", Message: fmt.Sprintf("must be at most %d characters", maxTitleLength)}
	}

	if utf8.RuneCountInString(l.Tag) > maxTagLength {
		return &ValidationError{Field: "tag", Message: fmt.Sprintf("must be at most %d characters", maxTagLength)}
	}
	return nil
}
