package library

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Repo struct {
	pool DBTX
}

func NewRepo(pool DBTX) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) InitSchema(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS categories (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS books (
			id BIGSERIAL PRIMARY KEY,
			title TEXT NOT NULL UNIQUE,
			author TEXT NOT NULL,
			category_id TEXT NOT NULL REFERENCES categories(id)
		)`,
		`INSERT INTO categories (id, name) VALUES
			('classic', 'Классика'),
			('science', 'Наука'),
			('history', 'История'),
			('math', 'Математика')
		ON CONFLICT (id) DO NOTHING`,
		`INSERT INTO books (title, author, category_id) VALUES
			('Война и мир', 'Лев Толстой', 'classic'),
			('Преступление и наказание', 'Фёдор Достоевский', 'classic'),
			('Краткая история времени', 'Стивен Хокинг', 'science'),
			('История России', 'Николай Карамзин', 'history'),
			('Алгебра', 'И. М. Гельфанд', 'math'),
			('Начала', 'Евклид', 'math')
		ON CONFLICT (title) DO NOTHING`,
	}
	for _, q := range statements {
		if _, err := r.pool.Exec(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) GetBook(ctx context.Context, id int64) (*Book, error) {
	const q = `
SELECT b.id, b.title, b.author, b.category_id, c.name
FROM books b
JOIN categories c ON c.id = b.category_id
WHERE b.id = $1`

	var b Book
	err := r.pool.QueryRow(ctx, q, id).Scan(&b.ID, &b.Title, &b.Author, &b.CategoryID, &b.CategoryName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &b, nil
}
