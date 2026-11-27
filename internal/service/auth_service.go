package service

import (
	"context"
	"errors"
	"strings"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/repository"
	"github.com/google/uuid"
)

type AuthService struct {
	userRepo *repository.UserRepository
	authRepo *repository.AuthRepository
	hasher   *PasswordHasher
	tokens   *TokenManager
}

func NewAuthService(
	userRepo *repository.UserRepository,
	authRepo *repository.AuthRepository,
	hasher *PasswordHasher,
	tokens *TokenManager,
) *AuthService {
	return &AuthService{
		userRepo: userRepo,
		authRepo: authRepo,
		hasher:   hasher,
		tokens:   tokens,
	}
}

func (s *AuthService) Register(ctx context.Context, req model.RegisterRequest) (*model.AuthResponse, error) {
	details := make(map[string]string)

	email, ok := ValidateAndNormalizeEmail(req.Email)
	if !ok {
		details["email"] = "must be a valid email address (max 255 characters)"
	}

	username, ok := ValidateUsername(req.Username)
	if !ok {
		details["username"] = "must be 3-30 characters using letters, numbers, _, ., or -"
	}

	if !ValidatePassword(req.Password) {
		details["password"] = "must be between 8 and 128 characters"
	}

	if len(details) > 0 {
		return nil, model.NewValidationError("Invalid registration data", details)
	}

	passwordHash, err := s.hasher.Hash(req.Password)
	if err != nil {
		return nil, model.NewInternalError(err)
	}

	user, err := s.userRepo.Create(ctx, email, username, passwordHash)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrEmailTaken):
			return nil, model.NewConflictError("EMAIL_TAKEN", "An account with this email already exists")
		case errors.Is(err, model.ErrUsernameTaken):
			return nil, model.NewConflictError("USERNAME_TAKEN", "This username is already taken")
		default:
			return nil, model.NewInternalError(err)
		}
	}

	return s.issueSession(ctx, user)
}

func (s *AuthService) Login(ctx context.Context, req model.LoginRequest) (*model.AuthResponse, error) {
	email := strings.TrimSpace(strings.ToLower(req.Email))
	if email == "" || req.Password == "" {
		return nil, model.NewValidationError("Email and password are required", nil)
	}

	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewUnauthorizedError("INVALID_CREDENTIALS", "Invalid email or password")
		}
		return nil, model.NewInternalError(err)
	}

	valid, err := s.hasher.Verify(req.Password, user.PasswordHash)
	if err != nil || !valid {
		return nil, model.NewUnauthorizedError("INVALID_CREDENTIALS", "Invalid email or password")
	}

	return s.issueSession(ctx, user)
}

func (s *AuthService) Refresh(ctx context.Context, req model.RefreshRequest) (*model.RefreshResponse, error) {
	rawToken := strings.TrimSpace(req.RefreshToken)
	if rawToken == "" {
		return nil, model.NewValidationError("refresh_token is required", map[string]string{
			"refresh_token": "is required",
		})
	}

	tokenHash := HashRefreshToken(rawToken)
	stored, err := s.authRepo.GetValidRefreshToken(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewUnauthorizedError("INVALID_REFRESH_TOKEN", "Refresh token is invalid, expired, or revoked")
		}
		return nil, model.NewInternalError(err)
	}

	user, err := s.userRepo.GetByID(ctx, stored.UserID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewUnauthorizedError("INVALID_REFRESH_TOKEN", "Associated user no longer exists")
		}
		return nil, model.NewInternalError(err)
	}

	accessToken, err := s.tokens.GenerateAccessToken(user.ID, user.Username)
	if err != nil {
		return nil, model.NewInternalError(err)
	}

	return &model.RefreshResponse{
		AccessToken: accessToken,
		ExpiresIn:   int64(s.tokens.AccessTTL().Seconds()),
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, userID uuid.UUID, req model.LogoutRequest) error {
	rawToken := strings.TrimSpace(req.RefreshToken)
	if rawToken == "" {
		if err := s.authRepo.RevokeAllUserRefreshTokens(ctx, userID); err != nil {
			return model.NewInternalError(err)
		}
		return nil
	}

	tokenHash := HashRefreshToken(rawToken)
	if _, err := s.authRepo.RevokeRefreshToken(ctx, userID, tokenHash); err != nil {
		return model.NewInternalError(err)
	}
	return nil
}

func (s *AuthService) issueSession(ctx context.Context, user *model.User) (*model.AuthResponse, error) {
	accessToken, err := s.tokens.GenerateAccessToken(user.ID, user.Username)
	if err != nil {
		return nil, model.NewInternalError(err)
	}

	rawRefresh, hashRefresh, expiresAt, err := s.tokens.GenerateRefreshToken()
	if err != nil {
		return nil, model.NewInternalError(err)
	}

	if _, err := s.authRepo.CreateRefreshToken(ctx, user.ID, hashRefresh, expiresAt); err != nil {
		return nil, model.NewInternalError(err)
	}

	return &model.AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		ExpiresIn:    int64(s.tokens.AccessTTL().Seconds()),
		User:         *user,
	}, nil
}
