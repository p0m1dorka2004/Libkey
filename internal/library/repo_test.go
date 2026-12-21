package library

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func TestRepoInitSchema(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		mock.ExpectExec("CREATE TABLE IF NOT EXISTS categories").
			WillReturnResult(pgxmock.NewResult("CREATE", 0))
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS books").
			WillReturnResult(pgxmock.NewResult("CREATE", 0))
		mock.ExpectExec("INSERT INTO categories").
			WillReturnResult(pgxmock.NewResult("INSERT", 4))
		mock.ExpectExec("INSERT INTO books").
			WillReturnResult(pgxmock.NewResult("INSERT", 6))

		repo := NewRepo(mock)
		if err := repo.InitSchema(ctx); err != nil {
			t.Fatal(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("error", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		wantErr := errors.New("db down")
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS categories").WillReturnError(wantErr)

		repo := NewRepo(mock)
		if err := repo.InitSchema(ctx); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRepoGetBook(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		rows := pgxmock.NewRows([]string{"id", "title", "author", "category_id", "name"}).
			AddRow(int64(1), "Война и мир", "Лев Толстой", "classic", "Классика")
		mock.ExpectQuery("SELECT b.id").
			WithArgs(int64(1)).
			WillReturnRows(rows)

		repo := NewRepo(mock)
		book, err := repo.GetBook(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		if book.ID != 1 || book.Title != "Война и мир" || book.CategoryID != "classic" || book.CategoryName != "Классика" {
			t.Fatalf("unexpected book: %+v", book)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		mock.ExpectQuery("SELECT b.id").
			WithArgs(int64(99)).
			WillReturnError(pgx.ErrNoRows)

		repo := NewRepo(mock)
		if _, err := repo.GetBook(ctx, 99); !errors.Is(err, ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})

	t.Run("database error", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		wantErr := errors.New("connection lost")
		mock.ExpectQuery("SELECT b.id").
			WithArgs(int64(1)).
			WillReturnError(wantErr)

		repo := NewRepo(mock)
		if _, err := repo.GetBook(ctx, 1); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}
