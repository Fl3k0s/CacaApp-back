package model

import (
	"errors"
	"net/http"
)

// AppError represents a structured domain error mapped directly to an HTTP response.
type AppError struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
	Err     error             `json:"-"`
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Err
}

func NewValidationError(message string, details map[string]string) *AppError {
	return &AppError{
		Status:  http.StatusBadRequest,
		Code:    "VALIDATION_ERROR",
		Message: message,
		Details: details,
	}
}

func NewBadRequestError(code, message string) *AppError {
	return &AppError{
		Status:  http.StatusBadRequest,
		Code:    code,
		Message: message,
	}
}

func NewUnauthorizedError(code, message string) *AppError {
	return &AppError{
		Status:  http.StatusUnauthorized,
		Code:    code,
		Message: message,
	}
}

func NewForbiddenError(code, message string) *AppError {
	return &AppError{
		Status:  http.StatusForbidden,
		Code:    code,
		Message: message,
	}
}

func NewNotFoundError(code, message string) *AppError {
	return &AppError{
		Status:  http.StatusNotFound,
		Code:    code,
		Message: message,
	}
}

func NewConflictError(code, message string) *AppError {
	return &AppError{
		Status:  http.StatusConflict,
		Code:    code,
		Message: message,
	}
}

func NewInternalError(err error) *AppError {
	return &AppError{
		Status:  http.StatusInternalServerError,
		Code:    "INTERNAL_ERROR",
		Message: "An unexpected error occurred",
		Err:     err,
	}
}

// Sentinel repository errors.
var (
	ErrNotFound         = errors.New("resource not found")
	ErrEmailTaken       = errors.New("email already registered")
	ErrUsernameTaken    = errors.New("username already taken")
	ErrAlreadyReported  = errors.New("post already reported by user")
	ErrFriendshipExists = errors.New("friendship already exists")
)
