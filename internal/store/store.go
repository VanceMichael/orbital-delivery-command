package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Store struct { db *sql.DB; now func() time.Time }
type Querier interface { ExecContext(context.Context,string,...any)(sql.Result,error); QueryContext(context.Context,string,...any)(*sql.Rows,error); QueryRowContext(context.Context,string,...any)*sql.Row }

func Open(ctx context.Context, path string) (*Store, error) {
	if path == "" { return nil, platform.Wrap(platform.ErrInvalid, "store.open", "database", "", "path required", nil) }
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil { return nil, platform.Wrap(platform.ErrUnavailable, "store.open", "database", path, "create database directory", err) }
	}
	dsn := path
	if path == ":memory:" { dsn = "file:orbital?mode=memory&cache=shared" }
	db, err := sql.Open("sqlite", dsn)
	if err != nil { return nil, platform.Wrap(platform.ErrUnavailable, "store.open", "database", path, "open database", err) }
	db.SetMaxOpenConns(1)
	store := &Store{db:db, now:time.Now}
	if err := store.initialize(ctx); err != nil { db.Close(); return nil, err }
	return store, nil
}

func (s *Store) initialize(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil { return platform.Wrap(platform.ErrUnavailable, "store.initialize", "database", "", "enable foreign keys", err) }
	if _, err := s.db.ExecContext(ctx, "PRAGMA busy_timeout = 5000"); err != nil { return platform.Wrap(platform.ErrUnavailable, "store.initialize", "database", "", "set busy timeout", err) }
	if _, err := s.db.ExecContext(ctx, schema); err != nil { return platform.Wrap(platform.ErrUnavailable, "store.initialize", "database", "", "apply schema", err) }
	if _, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES(1, ?)", formatTime(s.now())); err != nil { return platform.Wrap(platform.ErrUnavailable, "store.initialize", "migration", "1", "record migration", err) }
	return nil
}

func (s *Store) Close() error { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { if err := s.db.PingContext(ctx); err != nil { return platform.Wrap(platform.ErrUnavailable,"store.ping","database","","database unavailable",err) }; return nil }
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Transact(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil { return platform.Wrap(platform.ErrUnavailable, "store.tx", "database", "", "begin transaction", err) }
	defer func(){ _ = tx.Rollback() }()
	if err := fn(tx); err != nil { return err }
	if err := tx.Commit(); err != nil { return platform.Wrap(platform.ErrUnavailable, "store.tx", "database", "", "commit transaction", err) }
	return nil
}

func mapError(op, entity, id string, err error) error {
	if errors.Is(err, sql.ErrNoRows) { return platform.Wrap(platform.ErrNotFound, op, entity, id, "record not found", err) }
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "unique constraint") { return platform.Wrap(platform.ErrConflict, op, entity, id, "unique constraint violated", err) }
	if strings.Contains(message, "foreign key constraint") { return platform.Wrap(platform.ErrConflict, op, entity, id, "related record missing", err) }
	if strings.Contains(message, "database is locked") { return platform.Wrap(platform.ErrUnavailable, op, entity, id, "database busy", err) }
	return platform.Wrap(platform.ErrUnavailable, op, entity, id, "database operation failed", err)
}

func formatTime(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }
func nullableTime(value *time.Time) any { if value == nil { return nil }; return formatTime(*value) }
func parseTime(value string) (time.Time,error) { parsed,err:=time.Parse(time.RFC3339Nano,value); if err!=nil{return time.Time{},fmt.Errorf("parse time %q: %w",value,err)}; return parsed,nil }
func parseNullable(value sql.NullString) (*time.Time,error) { if !value.Valid{return nil,nil}; parsed,err:=parseTime(value.String); if err!=nil{return nil,err}; return &parsed,nil }

func NewID(prefix string) string {
	now := time.Now().UTC()
	return fmt.Sprintf("%s_%d", prefix, now.UnixNano())
}
