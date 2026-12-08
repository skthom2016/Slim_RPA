// Package pgdb opens the proof of concept's own PostgreSQL database, creating it on first use.
package pgdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

var identRE = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Open connects to url. When the database it names does not exist yet, it is created first
// through the server's postgres database with the same user.
func Open(ctx context.Context, url string) (*sql.DB, error) {
	if url == "" {
		return nil, fmt.Errorf("DATABASE_URL is not set")
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL is not a valid PostgreSQL address")
	}
	db := stdlib.OpenDB(*cfg)
	err = db.PingContext(ctx)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "3D000" { // invalid_catalog_name: no such database
		db.Close()
		if err := create(ctx, *cfg); err != nil {
			return nil, err
		}
		db = stdlib.OpenDB(*cfg)
		err = db.PingContext(ctx)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to database %s on %s: %v", cfg.Database, cfg.Host, safe(err))
	}
	db.SetMaxOpenConns(8)
	db.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}

func create(ctx context.Context, cfg pgx.ConnConfig) error {
	name := cfg.Database
	if !identRE.MatchString(name) {
		return fmt.Errorf("database name %q: use small letters, digits and _", name)
	}
	admin := cfg
	admin.Database = "postgres"
	adb := stdlib.OpenDB(admin)
	defer adb.Close()
	if _, err := adb.ExecContext(ctx, `CREATE DATABASE `+name); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P04" { // created meanwhile by another service
			return nil
		}
		return fmt.Errorf("create database %s: %v", name, safe(err))
	}
	return nil
}

// safe keeps only the server's message, so a password in the address never reaches a log.
func safe(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Message
	}
	var ce *pgconn.ConnectError
	if errors.As(err, &ce) {
		return "the database server cannot be reached"
	}
	return err.Error()
}
