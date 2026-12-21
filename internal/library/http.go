package library

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger"
)

type LibraryService interface {
	GetBook(ctx context.Context, id int64) (*Book, error)
	ReadBook(ctx context.Context, userID string, bookID int64) (*Book, error)
	CreateSubscription(ctx context.Context, userID, categoryID string, days int) (time.Time, error)
	Stats(ctx context.Context) ([]CategoryCount, error)
}

type Handler struct {
	svc         LibraryService
	log         *slog.Logger
	swaggerPath string
}

func NewHandler(svc LibraryService, swaggerPath string, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{svc: svc, swaggerPath: swaggerPath, log: log}
}

func (h *Handler) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(h.logRequest)

	r.Get("/healthz", h.healthz)
	r.Get("/api/v1/books/{id}", h.getBook)
	r.Post("/api/v1/subscriptions", h.createSubscription)
	r.Post("/api/v1/books/{id}/read", h.readBook)
	r.Get("/api/v1/stats/categories", h.stats)
	r.Get("/swagger.json", h.swaggerJSON)

	docs := httpSwagger.Handler(httpSwagger.URL("/swagger.json"))
	r.Get("/docs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/", http.StatusMovedPermanently)
	})
	r.Get("/docs/*", docs)

	return r
}

func (h *Handler) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		h.log.Info("http request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(start).String())
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func (h *Handler) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) getBook(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id")
		return
	}

	book, err := h.svc.GetBook(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "not_found")
		case errors.Is(err, ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_input")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error")
		}
		return
	}
	writeJSON(w, http.StatusOK, book)
}

type createSubscriptionRequest struct {
	UserID     string `json:"user_id"`
	CategoryID string `json:"category_id"`
	Days       int    `json:"days"`
}

func (h *Handler) createSubscription(w http.ResponseWriter, r *http.Request) {
	var req createSubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return
	}

	expiresAt, err := h.svc.CreateSubscription(r.Context(), req.UserID, req.CategoryID, req.Days)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, "invalid_input")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"expires_at_unix": expiresAt.Unix()})
}

func (h *Handler) readBook(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id")
		return
	}

	book, err := h.svc.ReadBook(r.Context(), r.Header.Get("X-User-ID"), id)
	if err != nil {
		switch {
		case errors.Is(err, ErrAccessDenied):
			writeError(w, http.StatusForbidden, "access_denied")
		case errors.Is(err, ErrAccessUnavailable):
			writeError(w, http.StatusServiceUnavailable, "access_unavailable")
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "not_found")
		case errors.Is(err, ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_input")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error")
		}
		return
	}
	writeJSON(w, http.StatusOK, book)
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	counts, err := h.svc.Stats(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "stats_unavailable")
		return
	}

	type categoryCountResponse struct {
		CategoryID string `json:"category_id"`
		Reads      int64  `json:"reads"`
	}
	out := make([]categoryCountResponse, 0, len(counts))
	for _, c := range counts {
		out = append(out, categoryCountResponse{CategoryID: c.CategoryID, Reads: c.Reads})
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": out})
}

func (h *Handler) swaggerJSON(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, h.swaggerPath)
}
