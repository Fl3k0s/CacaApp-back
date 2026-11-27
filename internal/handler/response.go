package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type errorEnvelope struct {
	Error *model.AppError `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, logger *slog.Logger, err error) {
	var appErr *model.AppError
	if errors.As(err, &appErr) {
		if appErr.Status >= http.StatusInternalServerError && logger != nil {
			logger.Error("internal server error", "error", appErr.Err, "code", appErr.Code)
		}
		writeJSON(w, appErr.Status, errorEnvelope{Error: appErr})
		return
	}

	if logger != nil {
		logger.Error("unhandled error", "error", err)
	}
	internal := model.NewInternalError(err)
	writeJSON(w, internal.Status, errorEnvelope{Error: internal})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) && allowEmpty {
			return nil
		}
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return model.NewBadRequestError("PAYLOAD_TOO_LARGE", "Request body exceeds 1MB limit")
		}
		return model.NewBadRequestError("INVALID_JSON", "Malformed JSON request body")
	}

	// Ensure there is no trailing garbage after the first JSON value.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return model.NewBadRequestError("INVALID_JSON", "Request body must contain a single JSON object")
	}
	return nil
}

func parseUUIDParam(r *http.Request, name string) (uuid.UUID, error) {
	raw := strings.TrimSpace(chi.URLParam(r, name))
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, model.NewValidationError("Invalid path parameter", map[string]string{
			name: "must be a valid UUID",
		})
	}
	return id, nil
}

func parsePagination(r *http.Request) (*uuid.UUID, int, error) {
	q := r.URL.Query()

	var cursor *uuid.UUID
	if rawCursor := strings.TrimSpace(q.Get("cursor")); rawCursor != "" {
		parsed, err := uuid.Parse(rawCursor)
		if err != nil {
			return nil, 0, model.NewValidationError("Invalid pagination cursor", map[string]string{
				"cursor": "must be a valid UUID",
			})
		}
		cursor = &parsed
	}

	limit := service.DefaultLimit
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			return nil, 0, model.NewValidationError("Invalid limit parameter", map[string]string{
				"limit": "must be a positive integer",
			})
		}
		limit = parsed
	}

	return cursor, limit, nil
}
