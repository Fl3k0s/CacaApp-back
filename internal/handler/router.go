package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/cacapp/backend/docs"
	"github.com/cacapp/backend/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"golang.org/x/time/rate"
)

type RouterDeps struct {
	Logger             *slog.Logger
	Tokens             *service.TokenManager
	CORSAllowedOrigins []string
	AuthHandler        *AuthHandler
	PostHandler        *PostHandler
	UserHandler        *UserHandler
	FriendHandler      *FriendHandler
	ModerationHandler  *ModerationHandler
	HealthCheck        func(ctx context.Context) error
}

func NewRouter(ctx context.Context, deps RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(RequestLogger(deps.Logger))
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   deps.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders:   []string{"X-Request-ID", "Retry-After"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Rate limiters for sensitive / write-heavy endpoints.
	registerLimiter := NewRateLimiter(ctx, rate.Every(12*time.Second), 5) // 5/min, burst 5
	loginLimiter := NewRateLimiter(ctx, rate.Every(6*time.Second), 10)     // 10/min, burst 10
	createPostLimiter := NewRateLimiter(ctx, rate.Every(3*time.Second), 10) // 20/min, burst 10

	authRequired := AuthRequired(deps.Tokens, deps.Logger)
	authOptional := AuthOptional(deps.Tokens, deps.Logger)

	// Health check & embedded OpenAPI spec
	r.Get("/health", func(w http.ResponseWriter, req *http.Request) {
		if deps.HealthCheck != nil {
			if err := deps.HealthCheck(req.Context()); err != nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{
					"status": "unhealthy",
				})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "ok",
		})
	})

	r.Get("/openapi.yaml", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(docs.OpenAPISpec)
	})

	r.Route("/api/v1", func(v1 chi.Router) {
		// A. Authentication
		v1.Route("/auth", func(ar chi.Router) {
			ar.With(registerLimiter.Middleware(deps.Logger)).Post("/register", deps.AuthHandler.Register)
			ar.With(loginLimiter.Middleware(deps.Logger)).Post("/login", deps.AuthHandler.Login)
			ar.Post("/refresh", deps.AuthHandler.Refresh)
			ar.With(authRequired).Post("/logout", deps.AuthHandler.Logout)
		})

		// B. Prompts
		v1.Route("/prompts", func(pr chi.Router) {
			pr.Use(authRequired)
			pr.Get("/random", deps.PostHandler.GetRandomPrompt)
		})

		// B & E. Posts + Moderation reports
		v1.Route("/posts", func(pr chi.Router) {
			pr.With(authOptional).Get("/feed", deps.PostHandler.GetFeed)
			pr.With(authRequired, createPostLimiter.Middleware(deps.Logger)).Post("/", deps.PostHandler.CreatePost)
			pr.With(authRequired).Post("/{postId}/like", deps.PostHandler.ToggleLike)
			pr.With(authRequired).Delete("/{postId}", deps.PostHandler.DeletePost)
			pr.With(authRequired).Post("/{postId}/report", deps.ModerationHandler.ReportPost)
		})

		// C, D & E. Users (profile, stats, posts, search, block)
		v1.Route("/users", func(ur chi.Router) {
			ur.With(authRequired).Get("/me", deps.UserHandler.GetMe)
			ur.With(authRequired).Get("/search", deps.UserHandler.SearchUsers)
			ur.With(authOptional).Get("/{userId}/profile", deps.UserHandler.GetProfile)
			ur.With(authOptional).Get("/{userId}/stats", deps.UserHandler.GetStats)
			ur.With(authOptional).Get("/{userId}/posts", deps.UserHandler.GetUserPosts)
			ur.With(authRequired).Post("/{userId}/block", deps.ModerationHandler.BlockUser)
		})

		// D. Friends
		v1.Route("/friends", func(fr chi.Router) {
			fr.Use(authRequired)
			fr.Get("/", deps.FriendHandler.ListFriends)
			fr.Get("/requests", deps.FriendHandler.ListPendingRequests)
			fr.Post("/requests", deps.FriendHandler.CreateFriendRequest)
			fr.Patch("/requests/{requestId}", deps.FriendHandler.RespondFriendRequest)
			fr.Delete("/{userId}", deps.FriendHandler.DeleteFriend)
		})
	})

	return r
}
