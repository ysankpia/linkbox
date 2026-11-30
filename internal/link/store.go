package link

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store keeps links in a SQLite database.
type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS links (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    url        TEXT NOT NULL,
    title      TEXT NOT NULL,
    tag        TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_links_created_at ON links(created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_links_tag ON links(tag);
`

// Open opens the database at path, creating it and its schema when missing.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Ping reports whether the database answers.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// Create validates l, assigns its id and created_at, and inserts it.
func (s *Store) Create(ctx context.Context, l *Link) error {
	if err := normalize(l); err != nil {
		return err
	}
	l.CreatedAt = time.Now().UTC()
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO links (url, title, tag, created_at) VALUES (?, ?, ?, ?)`,
		l.URL, l.Title, l.Tag, l.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("create link: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("create link: %w", err)
	}
	l.ID = id
	return nil
}

// Get returns the link with the given id, or ErrNotFound.
func (s *Store) Get(ctx context.Context, id int64) (*Link, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, url, title, tag, created_at FROM links WHERE id = ?`, id)
	l, err := scanLink(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get link: %w", err)
	}
	return l, nil
}

// Delete removes the link with the given id, or reports ErrNotFound.
func (s *Store) Delete(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM links WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete link: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete link: %w", err)
	}
	if removed == 0 {
		return ErrNotFound
	}
	return nil
}

// Filter narrows a List call. Limit is the page size and Offset skips that many rows.
type Filter struct {
	Q      string
	Tag    string
	Limit  int
	Offset int
}

// List returns one page of matching links, newest first, and the total number of matches.
func (s *Store) List(ctx context.Context, f Filter) ([]Link, int, error) {
	where, whereArgs := f.conditions()

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM links`+where, whereArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count links: %w", err)
	}

	pageArgs := append(append([]any{}, whereArgs...), f.Limit, f.Offset)
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, url, title, tag, created_at FROM links`+where+
			` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list links: %w", err)
	}
	defer rows.Close()

	var links []Link
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("list links: %w", err)
		}
		links = append(links, *l)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("list links: %w", err)
	}
	return links, total, nil
}

// conditions turns the filter into a WHERE clause and its arguments.
func (f Filter) conditions() (string, []any) {
	var clauses []string
	var args []any
	if f.Q != "" {
		pattern := "%" + escapeLike(f.Q) + "%"
		clauses = append(clauses, `(title LIKE ? ESCAPE '\' OR url LIKE ? ESCAPE '\')`)
		args = append(args, pattern, pattern)
	}
	if f.Tag != "" {
		clauses = append(clauses, `tag = ?`)
		args = append(args, f.Tag)
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

// escapeLike makes the LIKE wildcards in s match themselves.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func scanLink(row interface{ Scan(dest ...any) error }) (*Link, error) {
	var l Link
	var createdAt string
	if err := row.Scan(&l.ID, &l.URL, &l.Title, &l.Tag, &createdAt); err != nil {
		return nil, err
	}
	parsed, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	l.CreatedAt = parsed
	return &l, nil
}
