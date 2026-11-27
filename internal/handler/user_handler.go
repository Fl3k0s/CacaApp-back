package handler

import (
	"log/slog"
	"net/http"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/service"
)

type UserHandler struct {
	userService *service.UserService
	logger      *slog.Logger
}

func NewUserHandler(userService *service.UserService, logger *slog.Logger) *UserHandler {
	return &UserHandler{
		userService: userService,
		logger:      logger,
	}
}

func (h *UserHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	user, err := h.userService.GetMe(r.Context(), userID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *UserHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	targetID, err := parseUUIDParam(r, "userId")
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	viewerID := OptionalUserIDFromContext(r.Context())
	profile, err := h.userService.GetProfile(r.Context(), targetID, viewerID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (h *UserHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	targetID, err := parseUUIDParam(r, "userId")
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	viewerID := OptionalUserIDFromContext(r.Context())
	stats, err := h.userService.GetStats(r.Context(), targetID, viewerID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *UserHandler) GetUserPosts(w http.ResponseWriter, r *http.Request) {
	targetID, err := parseUUIDParam(r, "userId")
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	cursor, limit, err := parsePagination(r)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	viewerID := OptionalUserIDFromContext(r.Context())
	posts, err := h.userService.GetUserPosts(r.Context(), targetID, viewerID, cursor, limit)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, posts)
}

func (h *UserHandler) SearchUsers(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	username := r.URL.Query().Get("username")
	profile, err := h.userService.SearchByUsername(r.Context(), viewerID, username)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}
