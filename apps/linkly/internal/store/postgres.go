package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE TABLE IF NOT EXISTS links (
    code       text        PRIMARY KEY,
    url        text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
)`

// migrationLockID serializes schema setup when several replicas start at once;
// concurrent CREATE TABLE IF NOT EXISTS can otherwise fail on the catalog.
const migrationLockID = 7_271_771

const maxCodeAttempts = 5

type Postgres struct {
	pool *pgxpool.Pool
}

// NewPostgres connects and applies the schema. It fails fast; the caller
// decides how long to keep retrying while the database comes up.
func NewPostgres(ctx context.Context, dsn string) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", err)
	}
	if err := migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return &Postgres{pool: pool}, nil
}

func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("take migration lock: %w", err)
	}
	if _, err := tx.Exec(ctx, schema); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return tx.Commit(ctx)
}

func (p *Postgres) Create(ctx context.Context, url string) (string, error) {
	for range maxCodeAttempts {
		code, err := randomCode()
		if err != nil {
			return "", err
		}
		tag, err := p.pool.Exec(ctx,
			`INSERT INTO links (code, url) VALUES ($1, $2) ON CONFLICT (code) DO NOTHING`, code, url)
		if err != nil {
			return "", fmt.Errorf("insert link: %w", err)
		}
		if tag.RowsAffected() == 1 {
			return code, nil
		}
	}
	return "", errors.New("could not allocate a unique code")
}

func (p *Postgres) Resolve(ctx context.Context, code string) (string, error) {
	var url string
	err := p.pool.QueryRow(ctx, `SELECT url FROM links WHERE code = $1`, code).Scan(&url)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("select link: %w", err)
	}
	return url, nil
}

func (p *Postgres) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

func (p *Postgres) Close() {
	p.pool.Close()
}
