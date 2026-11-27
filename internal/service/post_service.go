package service

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/cacapp/backend/internal/model"
	"github.com/cacapp/backend/internal/repository"
	"github.com/google/uuid"
)

const (
	MaxAnswerRunes = 280
	DefaultLimit   = 20
	MaxLimit       = 50
)

type PostService struct {
	postRepo   *repository.PostRepository
	promptRepo *repository.PromptRepository
}

func NewPostService(postRepo *repository.PostRepository, promptRepo *repository.PromptRepository) *PostService {
	return &PostService{
		postRepo:   postRepo,
		promptRepo: promptRepo,
	}
}

func (s *PostService) GetRandomPrompt(ctx context.Context, actType model.ActivityType) (*model.Prompt, error) {
	if !actType.Valid() {
		return nil, model.NewValidationError("Invalid activity type", map[string]string{
			"type": "must be POOP or SEX",
		})
	}

	prompt, err := s.promptRepo.GetRandomByType(ctx, actType)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewNotFoundError("PROMPT_NOT_FOUND", "No active prompts available for this activity type")
		}
		return nil, model.NewInternalError(err)
	}
	return prompt, nil
}

func (s *PostService) GetFeed(ctx context.Context, viewerID *uuid.UUID, cursor *uuid.UUID, limit int) (*model.PaginatedPostsResponse, error) {
	limit = clampLimit(limit)
	resp, err := s.postRepo.GetFeed(ctx, viewerID, cursor, limit)
	if err != nil {
		return nil, model.NewInternalError(err)
	}
	return resp, nil
}

func (s *PostService) CreatePost(ctx context.Context, userID uuid.UUID, req model.CreatePostRequest) (*model.CreatePostResponse, error) {
	details := make(map[string]string)

	if !req.Type.Valid() {
		details["type"] = "must be POOP or SEX"
	}

	var sanitizedAnswer *string
	if req.Answer != nil {
		cleaned := SanitizeAnswer(*req.Answer)
		if cleaned != "" {
			if utf8.RuneCountInString(cleaned) > MaxAnswerRunes {
				details["answer"] = "must be at most 280 characters"
			} else {
				sanitizedAnswer = &cleaned
			}
		}
	}

	if req.IsPublic {
		if req.PromptID == nil {
			details["prompt_id"] = "is required for public posts"
		}
		if sanitizedAnswer == nil {
			if _, hasErr := details["answer"]; !hasErr {
				details["answer"] = "is required and cannot be empty for public posts"
			}
		}
	}

	if len(details) > 0 {
		return nil, model.NewValidationError("Invalid post payload", details)
	}

	if req.PromptID != nil {
		prompt, err := s.promptRepo.GetByID(ctx, *req.PromptID)
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, model.NewValidationError("Invalid prompt_id", map[string]string{
					"prompt_id": "prompt does not exist",
				})
			}
			return nil, model.NewInternalError(err)
		}
		if !prompt.IsActive {
			return nil, model.NewValidationError("Invalid prompt_id", map[string]string{
				"prompt_id": "prompt is not active",
			})
		}
		if prompt.Type != req.Type {
			return nil, model.NewValidationError("Prompt type mismatch", map[string]string{
				"prompt_id": "prompt does not match the activity type",
			})
		}
	}

	created, err := s.postRepo.CreateAtomic(ctx, userID, req.Type, req.PromptID, sanitizedAnswer, req.IsPublic)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewNotFoundError("USER_NOT_FOUND", "User not found")
		}
		return nil, model.NewInternalError(err)
	}

	return created, nil
}

func (s *PostService) ToggleLike(ctx context.Context, postID, userID uuid.UUID) (*model.LikeResponse, error) {
	resp, err := s.postRepo.ToggleLikeAtomic(ctx, postID, userID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, model.NewNotFoundError("POST_NOT_FOUND", "Post not found")
		}
		return nil, model.NewInternalError(err)
	}
	return resp, nil
}

func (s *PostService) DeletePost(ctx context.Context, postID, actorID uuid.UUID) error {
	err := s.postRepo.SoftDelete(ctx, postID, actorID)
	if err != nil {
		var appErr *model.AppError
		if errors.As(err, &appErr) {
			return appErr
		}
		if errors.Is(err, model.ErrNotFound) {
			return model.NewNotFoundError("POST_NOT_FOUND", "Post not found")
		}
		return model.NewInternalError(err)
	}
	return nil
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return DefaultLimit
	}
	if limit > MaxLimit {
		return MaxLimit
	}
	return limit
}
