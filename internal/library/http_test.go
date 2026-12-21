package library

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type stubService struct {
	book      *Book
	getErr    error
	readBook  *Book
	readErr   error
	expiresAt time.Time
	createErr error
	stats     []CategoryCount
	statsErr  error
}

func (s *stubService) GetBook(_ context.Context, _ int64) (*Book, error) {
	return s.book, s.getErr
}

func (s *stubService) ReadBook(_ context.Context, _ string, _ int64) (*Book, error) {
	return s.readBook, s.readErr
}

func (s *stubService) CreateSubscription(_ context.Context, _, _ string, _ int) (time.Time, error) {
	return s.expiresAt, s.createErr
}

func (s *stubService) Stats(_ context.Context) ([]CategoryCount, error) {
	return s.stats, s.statsErr
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestHandler(svc LibraryService, swaggerPath string) http.Handler {
	return NewHandler(svc, swaggerPath, testLogger()).Router()
}

func doRequest(h http.Handler, method, target, body, userID string) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
	}
	if userID != "" {
		r.Header.Set("X-User-ID", userID)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestHealthzHandler(t *testing.T) {
	rec := doRequest(newTestHandler(&stubService{}, ""), http.MethodGet, "/healthz", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}

func TestGetBookHandler(t *testing.T) {
	book := &Book{ID: 1, Title: "Война и мир", Author: "Лев Толстой", CategoryID: "classic", CategoryName: "Классика"}
	cases := []struct {
		name   string
		target string
		svc    *stubService
		want   int
	}{
		{"invalid id", "/api/v1/books/abc", &stubService{}, http.StatusBadRequest},
		{"not found", "/api/v1/books/99", &stubService{getErr: ErrNotFound}, http.StatusNotFound},
		{"invalid input", "/api/v1/books/0", &stubService{getErr: ErrInvalidInput}, http.StatusBadRequest},
		{"internal error", "/api/v1/books/1", &stubService{getErr: errors.New("db down")}, http.StatusInternalServerError},
		{"success", "/api/v1/books/1", &stubService{book: book}, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRequest(newTestHandler(tc.svc, ""), http.MethodGet, tc.target, "", "")
			if rec.Code != tc.want {
				t.Fatalf("want %d, got %d, body: %s", tc.want, rec.Code, rec.Body.String())
			}
			if tc.want == http.StatusOK && !strings.Contains(rec.Body.String(), "Война и мир") {
				t.Fatalf("unexpected body: %s", rec.Body.String())
			}
		})
	}
}

func TestCreateSubscriptionHandler(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		svc    *stubService
		want   int
		expInt bool
	}{
		{"bad json", "{", &stubService{}, http.StatusBadRequest, false},
		{"invalid input", `{"user_id":"","category_id":"classic","days":30}`, &stubService{createErr: ErrInvalidInput}, http.StatusBadRequest, false},
		{"internal error", `{"user_id":"42","category_id":"classic","days":30}`, &stubService{createErr: errors.New("sub down")}, http.StatusInternalServerError, false},
		{"success", `{"user_id":"42","category_id":"classic","days":30}`, &stubService{expiresAt: time.Unix(1800000000, 0)}, http.StatusCreated, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRequest(newTestHandler(tc.svc, ""), http.MethodPost, "/api/v1/subscriptions", tc.body, "")
			if rec.Code != tc.want {
				t.Fatalf("want %d, got %d, body: %s", tc.want, rec.Code, rec.Body.String())
			}
			if tc.expInt {
				var resp map[string]int64
				if err := json.NewDecoder(strings.NewReader(rec.Body.String())).Decode(&resp); err != nil {
					t.Fatal(err)
				}
				if resp["expires_at_unix"] != 1800000000 {
					t.Fatalf("unexpected expires_at_unix: %v", resp)
				}
			}
		})
	}
}

func TestReadBookHandler(t *testing.T) {
	book := &Book{ID: 1, Title: "Война и мир", CategoryID: "classic"}
	cases := []struct {
		name string
		path string
		svc  *stubService
		want int
	}{
		{"invalid id", "/api/v1/books/abc/read", &stubService{}, http.StatusBadRequest},
		{"access denied", "/api/v1/books/1/read", &stubService{readErr: ErrAccessDenied}, http.StatusForbidden},
		{"access unavailable", "/api/v1/books/1/read", &stubService{readErr: ErrAccessUnavailable}, http.StatusServiceUnavailable},
		{"not found", "/api/v1/books/1/read", &stubService{readErr: ErrNotFound}, http.StatusNotFound},
		{"invalid input", "/api/v1/books/1/read", &stubService{readErr: ErrInvalidInput}, http.StatusBadRequest},
		{"internal error", "/api/v1/books/1/read", &stubService{readErr: errors.New("boom")}, http.StatusInternalServerError},
		{"success", "/api/v1/books/1/read", &stubService{readBook: book}, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRequest(newTestHandler(tc.svc, ""), http.MethodPost, tc.path, "", "42")
			if rec.Code != tc.want {
				t.Fatalf("want %d, got %d, body: %s", tc.want, rec.Code, rec.Body.String())
			}
			if tc.want == http.StatusForbidden && !strings.Contains(rec.Body.String(), "access_denied") {
				t.Fatalf("unexpected body: %s", rec.Body.String())
			}
		})
	}
}

func TestStatsHandler(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		svc := &stubService{stats: []CategoryCount{{CategoryID: "classic", Reads: 2}}}
		rec := doRequest(newTestHandler(svc, ""), http.MethodGet, "/api/v1/stats/categories", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("want 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"category_id":"classic"`) || !strings.Contains(body, `"reads":2`) {
			t.Fatalf("unexpected body: %s", body)
		}
	})

	t.Run("error", func(t *testing.T) {
		svc := &stubService{statsErr: errors.New("stats down")}
		rec := doRequest(newTestHandler(svc, ""), http.MethodGet, "/api/v1/stats/categories", "", "")
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("want 503, got %d", rec.Code)
		}
	})
}

func TestSwaggerHandler(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "swagger.json")
	if err := os.WriteFile(path, []byte(`{"openapi":"3.0.3"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newTestHandler(&stubService{}, path)

	rec := doRequest(h, http.MethodGet, "/swagger.json", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200 for swagger.json, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "openapi") {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}

	rec = doRequest(h, http.MethodGet, "/docs", "", "")
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("want redirect for /docs, got %d", rec.Code)
	}
	rec = doRequest(h, http.MethodGet, "/docs/index.html", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200 for docs index, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "swagger") {
		t.Fatalf("unexpected docs body: %s", rec.Body.String())
	}
}
