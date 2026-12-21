package subscription

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Repo struct {
	pool DBTX
}

func NewRepo(pool DBTX) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) InitSchema(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS subscriptions (
			id UUID PRIMARY KEY,
			user_id TEXT NOT NULL,
			category_id TEXT NOT NULL,
			starts_at TIMESTAMPTZ NOT NULL,
			expires_at TIMESTAMPTZ NOT NULL,
			status TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_subs_user_cat
			ON subscriptions (user_id, category_id, expires_at)`,
		`CREATE TABLE IF NOT EXISTS category_reads (
			category_id TEXT PRIMARY KEY,
			reads BIGINT NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS processed_events (
			event_id UUID PRIMARY KEY
		)`,
	}
	for _, q := range statements {
		if _, err := r.pool.Exec(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) Create(ctx context.Context, sub Subscription) error {
	const q = `
INSERT INTO subscriptions (id, user_id, category_id, starts_at, expires_at, status)
VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := r.pool.Exec(ctx, q,
		sub.ID, sub.UserID, sub.CategoryID, sub.StartsAt, sub.ExpiresAt, sub.Status)
	return err
}

func (r *Repo) GetLatest(ctx context.Context, userID, categoryID string) (*Subscription, error) {
	const q = `
SELECT id, user_id, category_id, starts_at, expires_at, status
FROM subscriptions
WHERE user_id = $1 AND category_id = $2
ORDER BY expires_at DESC
LIMIT 1`

	var s Subscription
	err := r.pool.QueryRow(ctx, q, userID, categoryID).
		Scan(&s.ID, &s.UserID, &s.CategoryID, &s.StartsAt, &s.ExpiresAt, &s.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repo) AddRead(ctx context.Context, eventID, categoryID string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`INSERT INTO processed_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`,
		eventID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		if err := tx.Commit(ctx); err != nil {
			return false, err
		}
		return false, nil
	}

	_, err = tx.Exec(ctx, `
INSERT INTO category_reads (category_id, reads)
VALUES ($1, 1)
ON CONFLICT (category_id) DO UPDATE SET reads = category_reads.reads + 1`,
		categoryID)
	if err != nil {
		return false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repo) Stats(ctx context.Context) ([]CategoryCount, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT category_id, reads FROM category_reads ORDER BY category_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CategoryCount
	for rows.Next() {
		var c CategoryCount
		if err := rows.Scan(&c.CategoryID, &c.Reads); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
