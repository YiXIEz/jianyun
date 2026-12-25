package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"jianyun/backend/internal/model"
)

type Store struct {
	db     *sql.DB
	driver string // "sqlite" | "postgres"
}

type ListFilter struct {
	Query      string
	Type       string
	PinnedOnly bool
	Limit      int
	Before     int64
}

func Open(driver, dsn string) (*Store, error) {
	var sqlDriver string
	switch driver {
	case "sqlite", "":
		driver = "sqlite"
		sqlDriver = "sqlite"
		if dsn != ":memory:" && !strings.HasPrefix(dsn, "file:") {
			if err := os.MkdirAll(filepath.Dir(dsn), 0o755); err != nil {
				return nil, fmt.Errorf("create sqlite dir: %w", err)
			}
		}
	case "postgres", "postgresql":
		driver = "postgres"
		sqlDriver = "pgx"
	default:
		return nil, fmt.Errorf("unsupported DB_DRIVER: %s", driver)
	}

	db, err := sql.Open(sqlDriver, dsn)
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;`); err != nil {
			_ = db.Close()
			return nil, err
		}
	}

	s := &Store{db: db, driver: driver}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Driver() string {
	return s.driver
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS items (
			id TEXT PRIMARY KEY,
			type TEXT NOT NULL,
			content TEXT NOT NULL DEFAULT '',
			file_key TEXT NOT NULL DEFAULT '',
			file_name TEXT NOT NULL DEFAULT '',
			mime_type TEXT NOT NULL DEFAULT '',
			file_size BIGINT NOT NULL DEFAULT 0,
			device TEXT NOT NULL DEFAULT '',
			pinned INTEGER NOT NULL DEFAULT 0,
			created_at BIGINT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_items_created_at ON items(created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_items_pinned_created ON items(pinned DESC, created_at DESC);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

// rebind turns '?' placeholders into '$1, $2, ...' for PostgreSQL.
func (s *Store) rebind(query string) string {
	if s.driver != "postgres" {
		return query
	}
	var b strings.Builder
	idx := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			b.WriteString(fmt.Sprintf("$%d", idx))
			idx++
		} else {
			b.WriteByte(query[i])
		}
	}
	return b.String()
}

func (s *Store) Create(ctx context.Context, item *model.Item) error {
	pinned := 0
	if item.Pinned {
		pinned = 1
	}
	q := s.rebind(`INSERT INTO items (id, type, content, file_key, file_name, mime_type, file_size, device, pinned, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	_, err := s.db.ExecContext(ctx, q,
		item.ID, string(item.Type), item.Content, item.FileKey, item.FileName,
		item.MimeType, item.FileSize, item.Device, pinned, item.CreatedAt,
	)
	return err
}

func (s *Store) Get(ctx context.Context, id string) (*model.Item, error) {
	q := s.rebind(`SELECT id, type, content, file_key, file_name, mime_type, file_size, device, pinned, created_at
		FROM items WHERE id = ?`)
	row := s.db.QueryRowContext(ctx, q, id)
	var item model.Item
	var itemType string
	var pinned int
	if err := row.Scan(
		&item.ID, &itemType, &item.Content, &item.FileKey, &item.FileName,
		&item.MimeType, &item.FileSize, &item.Device, &pinned, &item.CreatedAt,
	); err != nil {
		return nil, err
	}
	item.Type = model.ItemType(itemType)
	item.Pinned = pinned == 1
	return &item, nil
}

func (s *Store) List(ctx context.Context, f ListFilter) ([]model.Item, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}

	var where []string
	var args []any

	if f.Type != "" && f.Type != "all" {
		where = append(where, "type = ?")
		args = append(args, f.Type)
	}
	if f.PinnedOnly {
		where = append(where, "pinned = 1")
	}
	if f.Before > 0 {
		where = append(where, "created_at < ?")
		args = append(args, f.Before)
	}
	if qStr := strings.TrimSpace(f.Query); qStr != "" {
		like := "%" + strings.ToLower(qStr) + "%"
		where = append(where, "(LOWER(content) LIKE ? OR LOWER(file_name) LIKE ? OR LOWER(device) LIKE ?)")
		args = append(args, like, like, like)
	}

	sqlStr := `SELECT id, type, content, file_key, file_name, mime_type, file_size, device, pinned, created_at FROM items`
	if len(where) > 0 {
		sqlStr += " WHERE " + strings.Join(where, " AND ")
	}
	sqlStr += " ORDER BY pinned DESC, created_at DESC LIMIT ?"
	args = append(args, f.Limit)

	rows, err := s.db.QueryContext(ctx, s.rebind(sqlStr), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]model.Item, 0)
	for rows.Next() {
		var item model.Item
		var itemType string
		var pinned int
		if err := rows.Scan(
			&item.ID, &itemType, &item.Content, &item.FileKey, &item.FileName,
			&item.MimeType, &item.FileSize, &item.Device, &pinned, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Type = model.ItemType(itemType)
		item.Pinned = pinned == 1
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) SetPinned(ctx context.Context, id string, pinned bool) error {
	val := 0
	if pinned {
		val = 1
	}
	q := s.rebind(`UPDATE items SET pinned = ? WHERE id = ?`)
	res, err := s.db.ExecContext(ctx, q, val, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) Delete(ctx context.Context, id string) error {
	q := s.rebind(`DELETE FROM items WHERE id = ?`)
	res, err := s.db.ExecContext(ctx, q, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
