package handler

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/service"
)

type PostHandler struct {
	postService *service.PostService
	logger      *slog.Logger
}

func NewPostHandler(postService *service.PostService, logger *slog.Logger) *PostHandler {
	return &PostHandler{
		postService: postService,
		logger:      logger,
	}
}

func (h *PostHandler) GetRandomPrompt(w http.ResponseWriter, r *http.Request) {
	actType := model.ActivityType(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("type"))))
	prompt, err := h.postService.GetRandomPrompt(r.Context(), actType)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, prompt)
}

func (h *PostHandler) GetFeed(w http.ResponseWriter, r *http.Request) {
	cursor, limit, err := parsePagination(r)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	viewerID := OptionalUserIDFromContext(r.Context())
	resp, err := h.postService.GetFeed(r.Context(), viewerID, cursor, limit)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *PostHandler) CreatePost(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	var req model.CreatePostRequest
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeError(w, h.logger, err)
		return
	}

	req.Type = model.ActivityType(strings.ToUpper(strings.TrimSpace(string(req.Type))))
	resp, err := h.postService.CreatePost(r.Context(), userID, req)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusCreated, resp)
}

func (h *PostHandler) ToggleLike(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	postID, err := parseUUIDParam(r, "postId")
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	resp, err := h.postService.ToggleLike(r.Context(), postID, userID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *PostHandler) DeletePost(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	postID, err := parseUUIDParam(r, "postId")
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := h.postService.DeletePost(r.Context(), postID, userID); err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, model.MessageResponse{Message: "Post deleted"})
}
