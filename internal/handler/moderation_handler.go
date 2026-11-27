package handler

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/service"
)

type ModerationHandler struct {
	modService *service.ModerationService
	logger     *slog.Logger
}

func NewModerationHandler(modService *service.ModerationService, logger *slog.Logger) *ModerationHandler {
	return &ModerationHandler{
		modService: modService,
		logger:     logger,
	}
}

func (h *ModerationHandler) ReportPost(w http.ResponseWriter, r *http.Request) {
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

	var req model.ReportPostRequest
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeError(w, h.logger, err)
		return
	}

	reason := model.ReportReason(strings.ToUpper(strings.TrimSpace(string(req.Reason))))
	report, err := h.modService.ReportPost(r.Context(), postID, userID, reason)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusCreated, report)
}

func (h *ModerationHandler) BlockUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, model.NewUnauthorizedError("UNAUTHORIZED", "Authentication required"))
		return
	}

	targetID, err := parseUUIDParam(r, "userId")
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := h.modService.BlockUser(r.Context(), userID, targetID); err != nil {
		writeError(w, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, model.MessageResponse{Message: "User blocked"})
}
