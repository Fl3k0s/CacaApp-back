package handler

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cacapp/backend/internal/service"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

func TestAuthOptionalMiddleware(t *testing.T) {
	tokens := service.NewTokenManager("test-secret-32-bytes-minimum-len", 15*time.Minute, 30*24*time.Hour)
	logger := slog.Default()
	userID := uuid.New()

	validToken, err := tokens.GenerateAccessToken(userID, "tester")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	var seenID *uuid.UUID
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenID = OptionalUserIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	h := AuthOptional(tokens, logger)(next)

	// 1. Guest request (no Authorization header)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/posts/feed", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || seenID != nil {
		t.Fatalf("expected guest 200 with nil userID, got code=%d id=%v", rec.Code, seenID)
	}

	// 2. Valid Bearer token
	req = httptest.NewRequest(http.MethodGet, "/api/v1/posts/feed", nil)
	req.Header.Set("Authorization", "Bearer "+validToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || seenID == nil || *seenID != userID {
		t.Fatalf("expected authenticated 200 with userID %s, got code=%d id=%v", userID, rec.Code, seenID)
	}

	// 3. Invalid Bearer token -> 401
	req = httptest.NewRequest(http.MethodGet, "/api/v1/posts/feed", nil)
	req.Header.Set("Authorization", "Bearer invalid.jwt.token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on invalid token, got %d", rec.Code)
	}
}

func TestAuthRequiredMiddleware(t *testing.T) {
	tokens := service.NewTokenManager("test-secret-32-bytes-minimum-len", 15*time.Minute, 30*24*time.Hour)
	logger := slog.Default()
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := AuthRequired(tokens, logger)(next)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}
}

func TestRateLimiterMiddleware(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rl := NewRateLimiter(ctx, rate.Every(time.Hour), 2) // allow burst of 2
	logger := slog.Default()
	h := rl.Middleware(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 1; i <= 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "203.0.113.10:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if i <= 2 && rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i, rec.Code)
		}
		if i == 3 {
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("request %d expected 429, got %d", i, rec.Code)
			}
			if rec.Header().Get("Retry-After") == "" {
				t.Fatalf("expected Retry-After header on 429 response")
			}
		}
	}
}
