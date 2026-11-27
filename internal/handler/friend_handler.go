package handler

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/service"
)

type FriendHandler struct {
	friendService *service.FriendService
	logger        *slog.Logger
}

func NewFriendHandler(friendService *service.FriendService, logger *slog.Logger) *FriendHandler {
	return &FriendHandler{
		friendService: friendService,
		logger:        logger,
	}
}

func (h *FriendHandler) ListFriends(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	friends, err := h.friendService.ListFriends(r.Context(), userID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": friends})
}

func (h *FriendHandler) ListPendingRequests(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	requests, err := h.friendService.ListPendingRequests(r.Context(), userID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": requests})
}

func (h *FriendHandler) CreateFriendRequest(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	var req model.CreateFriendRequestInput
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeError(w, h.logger, err)
		return
	}

	friendship, err := h.friendService.SendRequest(r.Context(), userID, req.TargetUserID)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, friendship)
}

func (h *FriendHandler) RespondFriendRequest(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	requestID, err := parseUUIDParam(r, "requestId")
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	var req model.RespondFriendRequestInput
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeError(w, h.logger, err)
		return
	}

	action := model.FriendRequestAction(strings.ToUpper(strings.TrimSpace(string(req.Action))))
	updated, err := h.friendService.RespondRequest(r.Context(), requestID, userID, action)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *FriendHandler) DeleteFriend(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	friendID, err := parseUUIDParam(r, "userId")
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := h.friendService.RemoveFriend(r.Context(), userID, friendID); err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, model.MessageResponse{Message: "Friendship removed"})
}
