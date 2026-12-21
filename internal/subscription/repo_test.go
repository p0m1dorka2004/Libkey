package subscription

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func TestSubscriptionRepoInitSchema(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		mock.ExpectExec("CREATE TABLE IF NOT EXISTS subscriptions").
			WillReturnResult(pgxmock.NewResult("CREATE", 0))
		mock.ExpectExec("CREATE INDEX IF NOT EXISTS idx_subs_user_cat").
			WillReturnResult(pgxmock.NewResult("CREATE", 0))
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS category_reads").
			WillReturnResult(pgxmock.NewResult("CREATE", 0))
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS processed_events").
			WillReturnResult(pgxmock.NewResult("CREATE", 0))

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
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS subscriptions").WillReturnError(wantErr)

		repo := NewRepo(mock)
		if err := repo.InitSchema(ctx); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}

func TestSubscriptionRepoCreate(t *testing.T) {
	ctx := context.Background()
	starts := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	expires := starts.Add(30 * 24 * time.Hour)
	sub := Subscription{
		ID:         "11111111-1111-1111-1111-111111111111",
		UserID:     "42",
		CategoryID: "classic",
		StartsAt:   starts,
		ExpiresAt:  expires,
		Status:     "active",
	}

	t.Run("success", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		mock.ExpectExec("INSERT INTO subscriptions").
			WithArgs(sub.ID, sub.UserID, sub.CategoryID, sub.StartsAt, sub.ExpiresAt, sub.Status).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))

		if err := NewRepo(mock).Create(ctx, sub); err != nil {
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

		wantErr := errors.New("insert failed")
		mock.ExpectExec("INSERT INTO subscriptions").
			WithArgs(sub.ID, sub.UserID, sub.CategoryID, sub.StartsAt, sub.ExpiresAt, sub.Status).
			WillReturnError(wantErr)

		if err := NewRepo(mock).Create(ctx, sub); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}

func TestSubscriptionRepoGetLatest(t *testing.T) {
	ctx := context.Background()
	starts := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	expires := starts.Add(30 * 24 * time.Hour)

	t.Run("success", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		rows := pgxmock.NewRows([]string{"id", "user_id", "category_id", "starts_at", "expires_at", "status"}).
			AddRow("sub-1", "42", "classic", starts, expires, "active")
		mock.ExpectQuery("SELECT id, user_id, category_id").
			WithArgs("42", "classic").
			WillReturnRows(rows)

		sub, err := NewRepo(mock).GetLatest(ctx, "42", "classic")
		if err != nil {
			t.Fatal(err)
		}
		if sub.ID != "sub-1" || sub.UserID != "42" || sub.Status != "active" || !sub.ExpiresAt.Equal(expires) {
			t.Fatalf("unexpected subscription: %+v", sub)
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

		mock.ExpectQuery("SELECT id, user_id, category_id").
			WithArgs("42", "classic").
			WillReturnError(pgx.ErrNoRows)

		if _, err := NewRepo(mock).GetLatest(ctx, "42", "classic"); !errors.Is(err, ErrNotFound) {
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
		mock.ExpectQuery("SELECT id, user_id, category_id").
			WithArgs("42", "classic").
			WillReturnError(wantErr)

		if _, err := NewRepo(mock).GetLatest(ctx, "42", "classic"); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}

func TestSubscriptionRepoAddRead(t *testing.T) {
	ctx := context.Background()

	t.Run("duplicate event", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO processed_events").
			WithArgs("evt-1").
			WillReturnResult(pgxmock.NewResult("INSERT", 0))
		mock.ExpectCommit()

		inserted, err := NewRepo(mock).AddRead(ctx, "evt-1", "classic")
		if err != nil {
			t.Fatal(err)
		}
		if inserted {
			t.Fatal("duplicate event must not be inserted")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("new event", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO processed_events").
			WithArgs("evt-2").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mock.ExpectExec("INSERT INTO category_reads").
			WithArgs("classic").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mock.ExpectCommit()

		inserted, err := NewRepo(mock).AddRead(ctx, "evt-2", "classic")
		if err != nil {
			t.Fatal(err)
		}
		if !inserted {
			t.Fatal("new event must be inserted")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("begin error", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		wantErr := errors.New("begin failed")
		mock.ExpectBegin().WillReturnError(wantErr)

		if _, err := NewRepo(mock).AddRead(ctx, "evt-3", "classic"); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})

	t.Run("processed events insert error", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		wantErr := errors.New("insert failed")
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO processed_events").
			WithArgs("evt-4").
			WillReturnError(wantErr)
		mock.ExpectRollback()

		if _, err := NewRepo(mock).AddRead(ctx, "evt-4", "classic"); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})

	t.Run("category reads insert error", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		wantErr := errors.New("upsert failed")
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO processed_events").
			WithArgs("evt-5").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mock.ExpectExec("INSERT INTO category_reads").
			WithArgs("classic").
			WillReturnError(wantErr)
		mock.ExpectRollback()

		if _, err := NewRepo(mock).AddRead(ctx, "evt-5", "classic"); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})

	t.Run("commit error on new event", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		wantErr := errors.New("commit failed")
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO processed_events").
			WithArgs("evt-6").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mock.ExpectExec("INSERT INTO category_reads").
			WithArgs("classic").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mock.ExpectCommit().WillReturnError(wantErr)
		mock.ExpectRollback()

		if _, err := NewRepo(mock).AddRead(ctx, "evt-6", "classic"); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})

	t.Run("commit error on duplicate event", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		wantErr := errors.New("commit failed")
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO processed_events").
			WithArgs("evt-7").
			WillReturnResult(pgxmock.NewResult("INSERT", 0))
		mock.ExpectCommit().WillReturnError(wantErr)
		mock.ExpectRollback()

		if _, err := NewRepo(mock).AddRead(ctx, "evt-7", "classic"); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}

func TestSubscriptionRepoStats(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		rows := pgxmock.NewRows([]string{"category_id", "reads"}).
			AddRow("classic", int64(2)).
			AddRow("math", int64(1))
		mock.ExpectQuery("SELECT category_id, reads FROM category_reads").WillReturnRows(rows)

		got, err := NewRepo(mock).Stats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].CategoryID != "classic" || got[0].Reads != 2 || got[1].CategoryID != "math" || got[1].Reads != 1 {
			t.Fatalf("unexpected stats: %+v", got)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("query error", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		wantErr := errors.New("query failed")
		mock.ExpectQuery("SELECT category_id, reads FROM category_reads").WillReturnError(wantErr)

		if _, err := NewRepo(mock).Stats(ctx); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})

	t.Run("scan error", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer mock.Close()

		rows := pgxmock.NewRows([]string{"category_id", "reads"}).
			AddRow("classic", "not-a-number")
		mock.ExpectQuery("SELECT category_id, reads FROM category_reads").WillReturnRows(rows)

		if _, err := NewRepo(mock).Stats(ctx); err == nil {
			t.Fatal("want scan error")
		}
	})
}
